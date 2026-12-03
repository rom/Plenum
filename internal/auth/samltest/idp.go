// Package samltest is an in-process SAML 2.0 identity provider for tests.
// It generates its keys and certificates at run time and produces signed
// (and optionally encrypted) responses that tests can tamper with.
package samltest

import (
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1" // #nosec G505 -- OAEP-MGF1P test vectors, not signatures
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"math/big"
	"time"

	"github.com/beevik/etree"
	dsig "github.com/russellhaering/goxmldsig"
)

// Namespaces and well-known values.
const (
	NSProtocol  = "urn:oasis:names:tc:SAML:2.0:protocol"
	NSAssertion = "urn:oasis:names:tc:SAML:2.0:assertion"
	NSMetadata  = "urn:oasis:names:tc:SAML:2.0:metadata"
	Success     = "urn:oasis:names:tc:SAML:2.0:status:Success"
	EmailFormat = "urn:oasis:names:tc:SAML:1.1:nameid-format:emailAddress"
	Transient   = "urn:oasis:names:tc:SAML:2.0:nameid-format:transient"
	RSASHA1     = "http://www.w3.org/2000/09/xmldsig#rsa-sha1"
	AES128GCM   = "http://www.w3.org/2009/xmlenc11#aes128-gcm"
	AES256CBC   = "http://www.w3.org/2001/04/xmlenc#aes256-cbc"
)

// IdP is a test identity provider.
type IdP struct {
	EntityID string
	SSOURL   string
	Key      crypto.Signer
	Cert     *x509.Certificate
}

// Must panics on error (test helper).
func Must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// NewCert creates a self-signed certificate for key.
func NewCert(key crypto.Signer, cn string, notBefore, notAfter time.Time) *x509.Certificate {
	tpl := &x509.Certificate{SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: cn},
		NotBefore: notBefore, NotAfter: notAfter, KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment}
	der := Must(x509.CreateCertificate(rand.Reader, tpl, tpl, key.Public(), key))
	return Must(x509.ParseCertificate(der))
}

// New creates an IdP with a fresh RSA-2048 (or P-256 when ecdsaKey) key.
func New(entityID string, ecdsaKey bool) *IdP {
	var key crypto.Signer
	if ecdsaKey {
		key = Must(ecdsa.GenerateKey(elliptic.P256(), rand.Reader))
	} else {
		key = Must(rsa.GenerateKey(rand.Reader, 2048))
	}
	now := time.Now()
	return &IdP{EntityID: entityID, SSOURL: "https://idp.test/sso",
		Key: key, Cert: NewCert(key, "test idp", now.Add(-time.Hour), now.Add(24*time.Hour))}
}

// SPKeyPair returns a fresh RSA key pair as PEM (for SP signing/decryption).
func SPKeyPair() (certPEM, keyPEM []byte, key *rsa.PrivateKey, cert *x509.Certificate) {
	key = Must(rsa.GenerateKey(rand.Reader, 2048))
	cert = NewCert(key, "test sp", time.Now().Add(-time.Hour), time.Now().Add(24*time.Hour))
	certPEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw})
	keyPEM = pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	return certPEM, keyPEM, key, cert
}

// Metadata renders IdP metadata with the given signing certificates
// (default: the IdP's own).
func (i *IdP) Metadata(certs ...*x509.Certificate) []byte {
	if len(certs) == 0 {
		certs = []*x509.Certificate{i.Cert}
	}
	doc := etree.NewDocument()
	ed := doc.CreateElement("md:EntityDescriptor")
	ed.CreateAttr("xmlns:md", NSMetadata)
	ed.CreateAttr("xmlns:ds", dsig.Namespace)
	ed.CreateAttr("entityID", i.EntityID)
	idp := ed.CreateElement("md:IDPSSODescriptor")
	idp.CreateAttr("protocolSupportEnumeration", NSProtocol)
	for _, c := range certs {
		kd := idp.CreateElement("md:KeyDescriptor")
		kd.CreateAttr("use", "signing")
		kd.CreateElement("ds:KeyInfo").CreateElement("ds:X509Data").CreateElement("ds:X509Certificate").
			SetText(base64.StdEncoding.EncodeToString(c.Raw))
	}
	post := idp.CreateElement("md:SingleSignOnService")
	post.CreateAttr("Binding", "urn:oasis:names:tc:SAML:2.0:bindings:HTTP-POST")
	post.CreateAttr("Location", i.SSOURL+"/post")
	sso := idp.CreateElement("md:SingleSignOnService")
	sso.CreateAttr("Binding", "urn:oasis:names:tc:SAML:2.0:bindings:HTTP-Redirect")
	sso.CreateAttr("Location", i.SSOURL)
	return Must(doc.WriteToBytes())
}

// Options describe one response.
type Options struct {
	RequestID    string
	ACS          string // destination and recipient
	Audience     string
	Destination  string // overrides ACS for the response Destination
	Recipient    string // overrides ACS for the confirmation Recipient
	NameID       string
	NameIDFormat string
	Attributes   map[string][]string
	AuthnContext string
	Now          time.Time
	// Validity window relative to Now (defaults -1m / +5m).
	NotBefore    time.Time
	NotOnOrAfter time.Time
	AssertionID  string
	ResponseID   string
	Status       string
	Issuer       string
	// Signing.
	SignResponse  bool
	SignAssertion bool
	SigMethod     string // e.g. RSASHA1; default by key type with SHA-256
	// Encryption of the assertion to this certificate.
	EncryptTo *x509.Certificate
	EncAlg    string
	// Mutate and MutateResponse edit the assertion and the response just
	// before they are signed (the signatures stay valid).
	Mutate         func(a *etree.Element)
	MutateResponse func(r *etree.Element)
}

func (o *Options) defaults(i *IdP) {
	if o.Now.IsZero() {
		o.Now = time.Now()
	}
	if o.NotBefore.IsZero() {
		o.NotBefore = o.Now.Add(-time.Minute)
	}
	if o.NotOnOrAfter.IsZero() {
		o.NotOnOrAfter = o.Now.Add(5 * time.Minute)
	}
	if o.AssertionID == "" {
		o.AssertionID = "_a" + randHex()
	}
	if o.ResponseID == "" {
		o.ResponseID = "_r" + randHex()
	}
	if o.Status == "" {
		o.Status = Success
	}
	if o.Issuer == "" {
		o.Issuer = i.EntityID
	}
	if o.Destination == "" {
		o.Destination = o.ACS
	}
	if o.Recipient == "" {
		o.Recipient = o.ACS
	}
	if o.NameIDFormat == "" {
		o.NameIDFormat = EmailFormat
	}
}

func randHex() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	const hx = "0123456789abcdef"
	out := make([]byte, 24)
	for i, c := range b {
		out[2*i], out[2*i+1] = hx[c>>4], hx[c&15]
	}
	return string(out)
}

func ts(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

// Assertion builds an (unsigned) assertion element with its own namespace
// declarations.
func (i *IdP) Assertion(o Options) *etree.Element {
	o.defaults(i)
	a := etree.NewElement("saml:Assertion")
	a.CreateAttr("xmlns:saml", NSAssertion)
	a.CreateAttr("ID", o.AssertionID)
	a.CreateAttr("Version", "2.0")
	a.CreateAttr("IssueInstant", ts(o.Now))
	a.CreateElement("saml:Issuer").SetText(o.Issuer)
	subj := a.CreateElement("saml:Subject")
	nid := subj.CreateElement("saml:NameID")
	nid.CreateAttr("Format", o.NameIDFormat)
	nid.SetText(o.NameID)
	sc := subj.CreateElement("saml:SubjectConfirmation")
	sc.CreateAttr("Method", "urn:oasis:names:tc:SAML:2.0:cm:bearer")
	scd := sc.CreateElement("saml:SubjectConfirmationData")
	scd.CreateAttr("InResponseTo", o.RequestID)
	scd.CreateAttr("NotOnOrAfter", ts(o.NotOnOrAfter))
	scd.CreateAttr("Recipient", o.Recipient)
	c := a.CreateElement("saml:Conditions")
	c.CreateAttr("NotBefore", ts(o.NotBefore))
	c.CreateAttr("NotOnOrAfter", ts(o.NotOnOrAfter))
	c.CreateElement("saml:AudienceRestriction").CreateElement("saml:Audience").SetText(o.Audience)
	as := a.CreateElement("saml:AuthnStatement")
	as.CreateAttr("AuthnInstant", ts(o.Now))
	as.CreateAttr("SessionIndex", "_s1")
	ctx := o.AuthnContext
	if ctx == "" {
		ctx = "urn:oasis:names:tc:SAML:2.0:ac:classes:PasswordProtectedTransport"
	}
	as.CreateElement("saml:AuthnContext").CreateElement("saml:AuthnContextClassRef").SetText(ctx)
	if len(o.Attributes) > 0 {
		st := a.CreateElement("saml:AttributeStatement")
		for k, vs := range o.Attributes {
			at := st.CreateElement("saml:Attribute")
			at.CreateAttr("Name", k)
			for _, v := range vs {
				at.CreateElement("saml:AttributeValue").SetText(v)
			}
		}
	}
	return a
}

// Sign returns a copy of el with an enveloped signature placed after the
// Issuer element, as the SAML schema requires.
func (i *IdP) Sign(el *etree.Element, sigMethod string) *etree.Element {
	ctx := Must(dsig.NewSigningContext(i.Key, [][]byte{i.Cert.Raw}))
	ctx.Canonicalizer = dsig.MakeC14N10ExclusiveCanonicalizerWithPrefixList("")
	if sigMethod != "" {
		if err := ctx.SetSignatureMethod(sigMethod); err != nil {
			panic(err)
		}
	}
	sig := Must(ctx.ConstructSignature(el, true))
	out := el.Copy()
	pos := 0
	for idx, ch := range out.Child {
		if e, ok := ch.(*etree.Element); ok && e.Tag == "Issuer" {
			pos = idx + 1
		}
	}
	out.InsertChildAt(pos, sig)
	return out
}

// ResponseDoc builds the full response document.
func (i *IdP) ResponseDoc(o Options) *etree.Document {
	o.defaults(i)
	a := i.Assertion(o)
	if o.Mutate != nil {
		o.Mutate(a)
	}
	if o.SignAssertion {
		a = i.Sign(a, o.SigMethod)
	}
	doc := etree.NewDocument()
	r := doc.CreateElement("samlp:Response")
	r.CreateAttr("xmlns:samlp", NSProtocol)
	r.CreateAttr("xmlns:saml", NSAssertion)
	r.CreateAttr("ID", o.ResponseID)
	r.CreateAttr("Version", "2.0")
	r.CreateAttr("IssueInstant", ts(o.Now))
	r.CreateAttr("Destination", o.Destination)
	r.CreateAttr("InResponseTo", o.RequestID)
	r.CreateElement("saml:Issuer").SetText(o.Issuer)
	r.CreateElement("samlp:Status").CreateElement("samlp:StatusCode").CreateAttr("Value", o.Status)
	if o.EncryptTo != nil {
		r.AddChild(Encrypt(a, o.EncryptTo, o.EncAlg))
	} else {
		r.AddChild(a)
	}
	if o.MutateResponse != nil {
		o.MutateResponse(r)
	}
	if o.SignResponse {
		signed := i.Sign(r, o.SigMethod)
		doc.SetRoot(signed)
	}
	return doc
}

// Response returns the response XML.
func (i *IdP) Response(o Options) []byte {
	return Must(i.ResponseDoc(o).WriteToBytes())
}

// Encode base64-encodes a response for the HTTP-POST binding.
func Encode(b []byte) string { return base64.StdEncoding.EncodeToString(b) }

// Encrypt wraps an assertion in an EncryptedAssertion for cert
// (RSA-OAEP-MGF1P key transport; alg AES128GCM default, or AES256CBC).
func Encrypt(a *etree.Element, cert *x509.Certificate, alg string) *etree.Element {
	if alg == "" {
		alg = AES128GCM
	}
	doc := etree.NewDocument()
	doc.SetRoot(a.Copy())
	plain := Must(doc.WriteToBytes())
	var key, ct []byte
	if alg == AES256CBC {
		key = make([]byte, 32)
		_, _ = rand.Read(key)
		block := Must(aes.NewCipher(key))
		pad := 16 - len(plain)%16
		for n := 0; n < pad; n++ {
			plain = append(plain, byte(pad))
		}
		iv := make([]byte, 16)
		_, _ = rand.Read(iv)
		out := make([]byte, len(plain))
		cipher.NewCBCEncrypter(block, iv).CryptBlocks(out, plain)
		ct = append(iv, out...)
	} else {
		key = make([]byte, 16)
		_, _ = rand.Read(key)
		aead := Must(cipher.NewGCM(Must(aes.NewCipher(key))))
		nonce := make([]byte, aead.NonceSize())
		_, _ = rand.Read(nonce)
		ct = append(nonce, aead.Seal(nil, nonce, plain, nil)...)
	}
	ek := Must(rsa.EncryptOAEP(sha1.New(), rand.Reader, cert.PublicKey.(*rsa.PublicKey), key, nil))
	ea := etree.NewElement("saml:EncryptedAssertion")
	ea.CreateAttr("xmlns:saml", NSAssertion)
	ed := ea.CreateElement("xenc:EncryptedData")
	ed.CreateAttr("xmlns:xenc", "http://www.w3.org/2001/04/xmlenc#")
	ed.CreateAttr("xmlns:ds", dsig.Namespace)
	ed.CreateAttr("Type", "http://www.w3.org/2001/04/xmlenc#Element")
	ed.CreateElement("xenc:EncryptionMethod").CreateAttr("Algorithm", alg)
	ekEl := ed.CreateElement("ds:KeyInfo").CreateElement("xenc:EncryptedKey")
	em := ekEl.CreateElement("xenc:EncryptionMethod")
	em.CreateAttr("Algorithm", "http://www.w3.org/2001/04/xmlenc#rsa-oaep-mgf1p")
	em.CreateElement("ds:DigestMethod").CreateAttr("Algorithm", "http://www.w3.org/2000/09/xmldsig#sha1")
	ekEl.CreateElement("xenc:CipherData").CreateElement("xenc:CipherValue").SetText(base64.StdEncoding.EncodeToString(ek))
	ed.CreateElement("xenc:CipherData").CreateElement("xenc:CipherValue").SetText(base64.StdEncoding.EncodeToString(ct))
	return ea
}
