package auth

import (
	"bytes"
	"compress/flate"
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/beevik/etree"

	"github.com/rom/plenum/internal/auth/samltest"
	"github.com/rom/plenum/internal/config"
)

const (
	testSPEntity = "https://plenum.test/api/v1/auth/saml/metadata"
	testACS      = "https://plenum.test/api/v1/auth/saml/acs"
	testIdPID    = "https://idp.test/entity"
)

func testSAMLConfig(t *testing.T, idp *samltest.IdP, mod func(*config.SAML)) config.SAML {
	t.Helper()
	path := filepath.Join(t.TempDir(), "idp.xml")
	if err := os.WriteFile(path, idp.Metadata(), 0o600); err != nil {
		t.Fatal(err)
	}
	c := config.Default().Auth.SAML
	c.Enabled, c.IDPMetadataFile = true, path
	c.RoleMapping = map[string]string{"plenum-admins": RoleAdmin}
	if mod != nil {
		mod(&c)
	}
	return c
}

func newTestSP(t *testing.T, idp *samltest.IdP, mod func(*config.SAML)) *SAML {
	t.Helper()
	sp, err := NewSAML(testSAMLConfig(t, idp, mod), testSPEntity, testACS)
	if err != nil {
		t.Fatal(err)
	}
	return sp
}

func baseOpts() samltest.Options {
	return samltest.Options{RequestID: "_req1", ACS: testACS, Audience: testSPEntity, NameID: "alice@example.se",
		Attributes:    map[string][]string{"email": {"Alice@Example.se"}, "displayName": {"Alice Ek"}, "groups": {"plenum-admins"}},
		SignAssertion: true}
}

func parse(t *testing.T, sp *SAML, xml []byte) (*SAMLAssertion, error) {
	t.Helper()
	return sp.ParseResponse(context.Background(), samltest.Encode(xml), "_req1", time.Now())
}

func wantReason(t *testing.T, err error, reason string) {
	t.Helper()
	var se *SAMLError
	if !errors.As(err, &se) {
		t.Fatalf("want SAML error %q, got %v", reason, err)
	}
	if se.Reason != reason {
		t.Fatalf("want reason %q, got %q (%v)", reason, se.Reason, err)
	}
}

func TestSAML_LogicSignedVariants(t *testing.T) {
	for _, tc := range []struct {
		name         string
		ecdsa        bool
		resp, assert bool
	}{
		{"assertion", false, false, true},
		{"response", false, true, false},
		{"both", false, true, true},
		{"ecdsa", true, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			idp := samltest.New(testIdPID, tc.ecdsa)
			sp := newTestSP(t, idp, nil)
			o := baseOpts()
			o.SignResponse, o.SignAssertion = tc.resp, tc.assert
			a, err := parse(t, sp, idp.Response(o))
			if err != nil {
				t.Fatal(err)
			}
			if a.NameID != "alice@example.se" || a.Issuer != testIdPID || a.Expires.IsZero() {
				t.Fatalf("%+v", a)
			}
			id, err := sp.Identity(a)
			if err != nil {
				t.Fatal(err)
			}
			if id.Email != "alice@example.se" || id.Name != "Alice Ek" || id.Role != RoleAdmin || id.MFA {
				t.Fatalf("%+v", id)
			}
			if !strings.HasPrefix(id.Subject, "saml|"+testIdPID+"|") {
				t.Fatal(id.Subject)
			}
		})
	}
}

func TestSAML_SecurityUnsigned(t *testing.T) {
	idp := samltest.New(testIdPID, false)
	sp := newTestSP(t, idp, nil)
	o := baseOpts()
	o.SignAssertion = false
	_, err := parse(t, sp, idp.Response(o))
	wantReason(t, err, "unsigned")
}

func TestSAML_SecurityWrongCert(t *testing.T) {
	idp := samltest.New(testIdPID, false)
	sp := newTestSP(t, idp, nil)
	evil := samltest.New(testIdPID, false)
	for _, resp := range []bool{false, true} {
		o := baseOpts()
		o.SignResponse, o.SignAssertion = resp, !resp
		_, err := parse(t, sp, evil.Response(o))
		wantReason(t, err, "signature")
	}
}

func TestSAML_SecurityExpiredSigningCert(t *testing.T) {
	idp := samltest.New(testIdPID, false)
	idp.Cert = samltest.NewCert(idp.Key, "old", time.Now().Add(-48*time.Hour), time.Now().Add(-24*time.Hour))
	sp := newTestSP(t, idp, nil)
	_, err := parse(t, sp, idp.Response(baseOpts()))
	wantReason(t, err, "signature")
}

func TestSAML_LogicCertRollover(t *testing.T) {
	idp := samltest.New(testIdPID, false)
	old := samltest.New(testIdPID, false)
	path := filepath.Join(t.TempDir(), "idp.xml")
	_ = os.WriteFile(path, idp.Metadata(old.Cert, idp.Cert), 0o600)
	c := config.Default().Auth.SAML
	c.Enabled, c.IDPMetadataFile = true, path
	sp, err := NewSAML(c, testSPEntity, testACS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parse(t, sp, idp.Response(baseOpts())); err != nil {
		t.Fatal(err)
	}
}

func TestSAML_SecuritySHA1Refused(t *testing.T) {
	idp := samltest.New(testIdPID, false)
	sp := newTestSP(t, idp, nil)
	o := baseOpts()
	o.SigMethod = samltest.RSASHA1
	_, err := parse(t, sp, idp.Response(o))
	wantReason(t, err, "algorithm")
}

func TestSAML_SecurityTamperedContent(t *testing.T) {
	idp := samltest.New(testIdPID, false)
	sp := newTestSP(t, idp, nil)
	for _, resp := range []bool{false, true} {
		o := baseOpts()
		o.SignResponse, o.SignAssertion = resp, !resp
		xml := idp.Response(o)
		xml = bytes.Replace(xml, []byte("alice@example.se</saml:NameID>"), []byte("admin@example.se</saml:NameID>"), 1)
		_, err := parse(t, sp, xml)
		wantReason(t, err, "signature")
	}
}

func docOf(t *testing.T, xml []byte) *etree.Document {
	d := etree.NewDocument()
	if err := d.ReadFromBytes(xml); err != nil {
		t.Fatal(err)
	}
	return d
}

func bytesOf(d *etree.Document) []byte { b, _ := d.WriteToBytes(); return b }

func TestSAML_SecuritySignatureWrapping(t *testing.T) {
	idp := samltest.New(testIdPID, false)
	sp := newTestSP(t, idp, nil)
	evilOpts := baseOpts()
	evilOpts.NameID = "admin@example.se"
	evilOpts.Attributes = map[string][]string{"email": {"admin@example.se"}}
	evil := idp.Assertion(evilOpts)

	t.Run("second assertion next to signed one", func(t *testing.T) {
		d := idp.ResponseDoc(baseOpts())
		d.Root().AddChild(evil.Copy())
		_, err := parse(t, sp, bytesOf(d))
		wantReason(t, err, "assertion_count")
	})
	t.Run("signed assertion hidden in extensions", func(t *testing.T) {
		d := idp.ResponseDoc(baseOpts())
		r := d.Root()
		orig := r.SelectElement("Assertion")
		r.RemoveChild(orig)
		ext := r.CreateElement("samlp:Extensions")
		ext.AddChild(orig)
		r.AddChild(evil.Copy())
		_, err := parse(t, sp, bytesOf(d))
		wantReason(t, err, "assertion_count")
	})
	t.Run("signature copied onto forged assertion with same ID", func(t *testing.T) {
		d := idp.ResponseDoc(baseOpts())
		r := d.Root()
		orig := r.SelectElement("Assertion")
		forged := evil.Copy()
		forged.RemoveAttr("ID")
		forged.CreateAttr("ID", orig.SelectAttrValue("ID", ""))
		sig := orig.SelectElement("Signature").Copy()
		forged.InsertChildAt(1, sig)
		r.RemoveChild(orig)
		r.AddChild(forged)
		_, err := parse(t, sp, bytesOf(d))
		wantReason(t, err, "signature")
	})
	t.Run("signed response wrapped in unsigned response", func(t *testing.T) {
		o := baseOpts()
		o.SignResponse, o.SignAssertion = true, false
		signed := idp.ResponseDoc(o).Root()
		outer := samltest.New(testIdPID, false).ResponseDoc(evilOpts).Root() // unsigned outer (assertion signed by another key)
		outer.RemoveChild(outer.SelectElement("Assertion"))
		outer.AddChild(evil.Copy())
		outer.CreateElement("samlp:Extensions").AddChild(signed)
		d := etree.NewDocument()
		d.SetRoot(outer)
		_, err := parse(t, sp, bytesOf(d))
		wantReason(t, err, "assertion_count")
	})
	t.Run("reference to another element", func(t *testing.T) {
		d := idp.ResponseDoc(baseOpts())
		a := d.Root().SelectElement("Assertion")
		ref := a.FindElement(".//Reference")
		ref.RemoveAttr("URI")
		ref.CreateAttr("URI", "#other")
		_, err := parse(t, sp, bytesOf(d))
		wantReason(t, err, "signature")
	})
	t.Run("duplicate ID", func(t *testing.T) {
		d := idp.ResponseDoc(baseOpts())
		a := d.Root().SelectElement("Assertion")
		d.Root().CreateElement("samlp:Extensions").CreateAttr("ID", a.SelectAttrValue("ID", ""))
		_, err := parse(t, sp, bytesOf(d))
		wantReason(t, err, "duplicate_id")
	})
	t.Run("two signatures", func(t *testing.T) {
		d := idp.ResponseDoc(baseOpts())
		a := d.Root().SelectElement("Assertion")
		a.AddChild(a.SelectElement("Signature").Copy())
		_, err := parse(t, sp, bytesOf(d))
		wantReason(t, err, "signature")
	})
	t.Run("assertion not a direct child of signed response", func(t *testing.T) {
		o := baseOpts()
		o.SignResponse, o.SignAssertion = false, true
		d := idp.ResponseDoc(o)
		r := d.Root()
		a := r.SelectElement("Assertion")
		r.RemoveChild(a)
		r.CreateElement("samlp:Extensions").AddChild(a)
		_, err := parse(t, sp, bytesOf(d))
		wantReason(t, err, "assertion_count")
	})
}

func TestSAML_SecurityCommentTruncation(t *testing.T) {
	idp := samltest.New(testIdPID, false)
	sp := newTestSP(t, idp, func(c *config.SAML) { c.EmailAttribute = "none" })
	o := baseOpts()
	o.NameID = "admin@example.se.evil.test"
	o.Attributes = nil
	d := idp.ResponseDoc(o)
	nid := d.Root().FindElement(".//NameID")
	nid.SetText("admin@example.se")
	nid.CreateComment("")
	nid.CreateText(".evil.test")
	a, err := parse(t, sp, bytesOf(d))
	if err != nil {
		t.Fatal(err)
	}
	if a.NameID != "admin@example.se.evil.test" {
		t.Fatalf("NameID truncated to %q", a.NameID)
	}
	id, err := sp.Identity(a)
	if err != nil || id.Email != "admin@example.se.evil.test" {
		t.Fatal(id, err)
	}
	// An unsigned element with mixed content is refused outright.
	if _, err := strictText(nid); err == nil {
		t.Fatal("comment accepted")
	}
}

func TestSAML_SecurityDTDAndEntities(t *testing.T) {
	idp := samltest.New(testIdPID, false)
	sp := newTestSP(t, idp, nil)
	good := string(idp.Response(baseOpts()))
	for name, x := range map[string]string{
		"doctype": `<?xml version="1.0"?><!DOCTYPE r [<!ENTITY x "alice">]>` + good,
		"entity":  strings.Replace(good, "alice@example.se<", "&x;<", 1),
		"pi":      `<?xml-stylesheet href="x"?>` + good,
		"inner":   strings.Replace(good, "<saml:Issuer>", "<?evil?><saml:Issuer>", 1),
		"xxe":     `<!DOCTYPE r SYSTEM "file:///etc/passwd">` + good,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := parse(t, sp, []byte(x))
			wantReason(t, err, "malformed")
		})
	}
}

func TestSAML_MalformedInput(t *testing.T) {
	idp := samltest.New(testIdPID, false)
	sp := newTestSP(t, idp, nil)
	ctx := context.Background()
	if _, err := sp.ParseResponse(ctx, "!!!", "_req1", time.Now()); err == nil {
		t.Fatal("bad base64")
	}
	if _, err := sp.ParseResponse(ctx, strings.Repeat("A", MaxSAMLResponseBytes+4), "_req1", time.Now()); err == nil {
		t.Fatal("too large")
	}
	for _, x := range []string{"", "<a/>", "<samlp:Response xmlns:samlp='urn:oasis:names:tc:SAML:2.0:protocol'/>", "<x", strings.Repeat("<a>", 100) + strings.Repeat("</a>", 100),
		`<a b="1" b="2"/>`} {
		if _, err := parse(t, sp, []byte(x)); err == nil {
			t.Fatalf("accepted %q", x)
		}
	}
}

func TestSAML_SecurityConditions(t *testing.T) {
	idp := samltest.New(testIdPID, false)
	sp := newTestSP(t, idp, func(c *config.SAML) { c.ClockSkew = 30 * time.Second })
	now := time.Now()
	cases := []struct {
		name   string
		mod    func(*samltest.Options)
		reason string
		reqID  string
	}{
		{"expired", func(o *samltest.Options) { o.NotOnOrAfter = now.Add(-time.Minute) }, "subject_confirmation", ""},
		{"not yet valid", func(o *samltest.Options) { o.NotBefore = now.Add(5 * time.Minute) }, "not_yet_valid", ""},
		{"audience", func(o *samltest.Options) { o.Audience = "https://other.test" }, "audience", ""},
		{"recipient", func(o *samltest.Options) { o.Recipient = "https://other.test/acs" }, "subject_confirmation", ""},
		{"destination", func(o *samltest.Options) { o.Destination = "https://other.test/acs" }, "destination", ""},
		{"in response to", func(o *samltest.Options) { o.RequestID = "_other" }, "in_response_to", ""},
		{"no request", func(o *samltest.Options) {}, "in_response_to", "-"},
		{"issuer", func(o *samltest.Options) { o.Issuer = "https://evil.test" }, "issuer", ""},
		{"status", func(o *samltest.Options) { o.Status = "urn:oasis:names:tc:SAML:2.0:status:Requester" }, "status", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o := baseOpts()
			o.Now = now
			tc.mod(&o)
			req := "_req1"
			if tc.reqID == "-" {
				req = ""
			}
			_, err := sp.ParseResponse(context.Background(), samltest.Encode(idp.Response(o)), req, now)
			wantReason(t, err, tc.reason)
		})
	}
	// Within the skew both edges pass.
	o := baseOpts()
	o.Now, o.NotBefore = now, now.Add(20*time.Second)
	if _, err := sp.ParseResponse(context.Background(), samltest.Encode(idp.Response(o)), "_req1", now); err != nil {
		t.Fatal(err)
	}
}

func rmEl(path string) func(*etree.Element) {
	return func(e *etree.Element) {
		for _, x := range e.FindElements(path) {
			x.Parent().RemoveChild(x)
		}
	}
}

func setAttr(path, key, val string) func(*etree.Element) {
	return func(e *etree.Element) {
		for _, x := range e.FindElements(path) {
			x.RemoveAttr(key)
			x.CreateAttr(key, val)
		}
	}
}

func TestSAML_UnexpectedSignedStructure(t *testing.T) {
	idp := samltest.New(testIdPID, false)
	sp := newTestSP(t, idp, nil)
	past := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	assertion := map[string]func(*etree.Element){
		"version":         setAttr(".", "Version", "1.1"),
		"no issuer":       rmEl("./Issuer"),
		"no subject":      rmEl("./Subject"),
		"no nameid":       rmEl("./Subject/NameID"),
		"base id":         func(a *etree.Element) { a.FindElement("./Subject").CreateElement("saml:BaseID") },
		"empty nameid":    func(a *etree.Element) { a.FindElement("./Subject/NameID").SetText("") },
		"no confirmation": rmEl("./Subject/SubjectConfirmation"),
		"holder of key":   setAttr("./Subject/SubjectConfirmation", "Method", "urn:oasis:names:tc:SAML:2.0:cm:holder-of-key"),
		"no conf data":    rmEl("./Subject/SubjectConfirmation/SubjectConfirmationData"),
		"bad conf time":   setAttr("./Subject/SubjectConfirmation/SubjectConfirmationData", "NotOnOrAfter", "yesterday"),
		"conf not before": setAttr("./Subject/SubjectConfirmation/SubjectConfirmationData", "NotBefore", time.Now().Add(time.Hour).UTC().Format(time.RFC3339)),
		"no conditions":   rmEl("./Conditions"),
		"bad not before":  setAttr("./Conditions", "NotBefore", "soon"),
		"cond expired":    setAttr("./Conditions", "NotOnOrAfter", past),
		"no audience":     rmEl("./Conditions/AudienceRestriction"),
		"second audience restriction": func(a *etree.Element) {
			a.FindElement("./Conditions").CreateElement("saml:AudienceRestriction").CreateElement("saml:Audience").SetText("other")
		},
		"no authn":      rmEl("./AuthnStatement"),
		"session ended": setAttr("./AuthnStatement", "SessionNotOnOrAfter", past),
		"no id":         setAttr(".", "ID", ""),
	}
	for name, m := range assertion {
		t.Run(name, func(t *testing.T) {
			o := baseOpts()
			o.Mutate = m
			o.SignAssertion = name != "no id"
			o.SignResponse = name == "no id"
			if _, err := parse(t, sp, idp.Response(o)); err == nil {
				t.Fatal("accepted")
			}
		})
	}
	response := map[string]func(*etree.Element){
		"version":     setAttr(".", "Version", "1.0"),
		"two issuers": func(r *etree.Element) { r.InsertChildAt(0, r.SelectElement("Issuer").Copy()) },
		"no status":   rmEl("./Status"),
		"no code":     rmEl("./Status/StatusCode"),
		"bad issuer":  func(r *etree.Element) { r.SelectElement("Issuer").SetText("x") },
	}
	for name, m := range response {
		t.Run("response "+name, func(t *testing.T) {
			o := baseOpts()
			o.MutateResponse, o.SignResponse = m, true
			if _, err := parse(t, sp, idp.Response(o)); err == nil {
				t.Fatal("accepted")
			}
		})
	}
	// Response issuer is optional.
	o := baseOpts()
	o.MutateResponse = rmEl("./Issuer")
	if _, err := parse(t, sp, idp.Response(o)); err != nil {
		t.Fatal(err)
	}
	// Signature structure and algorithms.
	sig := map[string]func(*etree.Element){
		"no signed info": rmEl("./Signature/SignedInfo"),
		"no sig value":   rmEl("./Signature/SignatureValue"),
		"no c14n":        rmEl("./Signature/SignedInfo/CanonicalizationMethod"),
		"c14n comments":  setAttr("./Signature/SignedInfo/CanonicalizationMethod", "Algorithm", "http://www.w3.org/2001/10/xml-exc-c14n#WithComments"),
		"no sig method":  rmEl("./Signature/SignedInfo/SignatureMethod"),
		"two refs": func(a *etree.Element) {
			si := a.FindElement("./Signature/SignedInfo")
			si.AddChild(si.SelectElement("Reference").Copy())
		},
		"two transforms": func(a *etree.Element) {
			r := a.FindElement("./Signature/SignedInfo/Reference")
			r.AddChild(r.SelectElement("Transforms").Copy())
		},
		"xslt transform": setAttr("./Signature/SignedInfo/Reference/Transforms/Transform", "Algorithm", "http://www.w3.org/TR/1999/REC-xslt-19991116"),
		"no digest":      rmEl("./Signature/SignedInfo/Reference/DigestMethod"),
		"sha1 digest":    setAttr("./Signature/SignedInfo/Reference/DigestMethod", "Algorithm", "http://www.w3.org/2000/09/xmldsig#sha1"),
		"bad value":      func(a *etree.Element) { a.FindElement("./Signature/SignatureValue").SetText("AAAA") },
		"no id":          setAttr(".", "ID", ""),
	}
	for name, m := range sig {
		t.Run("signature "+name, func(t *testing.T) {
			d := idp.ResponseDoc(baseOpts())
			m(d.Root().SelectElement("Assertion"))
			if _, err := parse(t, sp, bytesOf(d)); err == nil {
				t.Fatal("accepted")
			}
		})
	}
	if (&SAMLError{Reason: "x", Err: errors.New("y")}).Error() != "saml: x: y" {
		t.Fatal("error text")
	}
}

func TestSAML_LogicEncrypted(t *testing.T) {
	idp := samltest.New(testIdPID, false)
	certPEM, keyPEM, _, cert := samltest.SPKeyPair()
	dir := t.TempDir()
	cp, kp := filepath.Join(dir, "c.pem"), filepath.Join(dir, "k.pem")
	_ = os.WriteFile(cp, certPEM, 0o600)
	_ = os.WriteFile(kp, keyPEM, 0o600)
	sp := newTestSP(t, idp, func(c *config.SAML) { c.SPCertFile, c.SPKeyFile = cp, kp })
	// GCM with only the inner assertion signed.
	o := baseOpts()
	o.EncryptTo = cert
	a, err := parse(t, sp, idp.Response(o))
	if err != nil || a.NameID != "alice@example.se" {
		t.Fatal(a, err)
	}
	// CBC requires a signed response.
	o.EncAlg = samltest.AES256CBC
	_, err = parse(t, sp, idp.Response(o))
	wantReason(t, err, "encrypted")
	o.SignResponse = true
	if _, err := parse(t, sp, idp.Response(o)); err != nil {
		t.Fatal(err)
	}
	// Unsigned encrypted assertion inside an unsigned response.
	o = baseOpts()
	o.EncryptTo, o.SignAssertion = cert, false
	_, err = parse(t, sp, idp.Response(o))
	wantReason(t, err, "unsigned")
	// Encrypted for somebody else.
	_, _, _, other := samltest.SPKeyPair()
	o = baseOpts()
	o.EncryptTo = other
	_, err = parse(t, sp, idp.Response(o))
	wantReason(t, err, "encrypted")
	// SP without a key.
	plain := newTestSP(t, idp, nil)
	o.EncryptTo = cert
	_, err = parse(t, plain, idp.Response(o))
	wantReason(t, err, "encrypted")
}

func TestSAML_MalformedEncrypted(t *testing.T) {
	idp := samltest.New(testIdPID, false)
	certPEM, keyPEM, _, cert := samltest.SPKeyPair()
	dir := t.TempDir()
	cp, kp := filepath.Join(dir, "c.pem"), filepath.Join(dir, "k.pem")
	_ = os.WriteFile(cp, certPEM, 0o600)
	_ = os.WriteFile(kp, keyPEM, 0o600)
	sp := newTestSP(t, idp, func(c *config.SAML) { c.SPCertFile, c.SPKeyFile = cp, kp })
	mutate := []func(ea *etree.Element){
		func(ea *etree.Element) { ea.RemoveChild(ea.SelectElement("EncryptedData")) },
		func(ea *etree.Element) {
			ed := ea.SelectElement("EncryptedData")
			ed.RemoveChild(ed.SelectElement("EncryptionMethod"))
		},
		func(ea *etree.Element) {
			em := ea.SelectElement("EncryptedData").SelectElement("EncryptionMethod")
			em.RemoveAttr("Algorithm")
			em.CreateAttr("Algorithm", "http://www.w3.org/2001/04/xmlenc#tripledes-cbc")
		},
		func(ea *etree.Element) {
			em := ea.FindElement(".//EncryptedKey/EncryptionMethod")
			em.RemoveAttr("Algorithm")
			em.CreateAttr("Algorithm", "http://www.w3.org/2001/04/xmlenc#rsa-1_5")
		},
		func(ea *etree.Element) {
			ea.FindElement(".//EncryptedKey/EncryptionMethod/DigestMethod").CreateAttr("Algorithm", "x")
		},
		func(ea *etree.Element) {
			ea.FindElement(".//EncryptedKey/EncryptionMethod").CreateElement("xenc:OAEPparams").SetText("!!")
		},
		func(ea *etree.Element) {
			ea.FindElement(".//EncryptedKey").RemoveChild(ea.FindElement(".//EncryptedKey/CipherData"))
		},
		func(ea *etree.Element) {
			ea.SelectElement("EncryptedData").FindElement("./CipherData/CipherValue").SetText("!!")
		},
		func(ea *etree.Element) {
			ea.SelectElement("EncryptedData").FindElement("./CipherData/CipherValue").SetText("AAAA")
		},
		func(ea *etree.Element) {
			ek := ea.FindElement(".//EncryptedKey").Copy()
			ek.CreateAttr("xmlns:xenc", "http://www.w3.org/2001/04/xmlenc#")
			ek.CreateAttr("xmlns:ds", "http://www.w3.org/2000/09/xmldsig#")
			ea.AddChild(ek)
		},
	}
	for i, m := range mutate {
		o := baseOpts()
		o.EncryptTo = cert
		d := idp.ResponseDoc(o)
		m(d.Root().SelectElement("EncryptedAssertion"))
		if _, err := parse(t, sp, bytesOf(d)); err == nil {
			t.Fatalf("mutation %d accepted", i)
		}
	}
}

func TestSAML_LogicIdentity(t *testing.T) {
	idp := samltest.New(testIdPID, false)
	sp := newTestSP(t, idp, func(c *config.SAML) {
		c.AllowedDomains = []string{"example.se"}
		c.MFAAuthnContexts = []string{"urn:mfa"}
		c.RoleMapping = map[string]string{"g-admin": RoleAdmin, "g-analyst": RoleAnalyst}
	})
	a := &SAMLAssertion{Issuer: testIdPID, NameID: "x", AuthnContext: "urn:mfa", Attributes: map[string][]string{
		"http://schemas.xmlsoap.org/ws/2005/05/identity/claims/emailaddress": {"bo@example.se"},
		"givenname": {"Bo"}, "surname": {"Ek"},
		"http://schemas.microsoft.com/ws/2008/06/identity/claims/groups": {"g-analyst", "g-admin"},
	}}
	id, err := sp.Identity(a)
	if err != nil || id.Email != "bo@example.se" || id.Name != "Bo Ek" || id.Role != RoleAdmin || !id.MFA {
		t.Fatal(id, err)
	}
	// Transient NameIDs key the account by e-mail.
	a.NameIDFormat = samltest.Transient
	id, _ = sp.Identity(a)
	if id.Subject != "saml|"+testIdPID+"|email:bo@example.se" {
		t.Fatal(id.Subject)
	}
	// Long subjects are hashed to fit the column.
	a.NameIDFormat, a.NameID = "", strings.Repeat("n", 400)
	if id, _ = sp.Identity(a); !strings.HasPrefix(id.Subject, "saml|sha256:") {
		t.Fatal(id.Subject)
	}
	// Domain allow-list.
	a.Attributes["email"] = []string{"eve@evil.test"}
	delete(a.Attributes, "http://schemas.xmlsoap.org/ws/2005/05/identity/claims/emailaddress")
	if _, err := sp.Identity(a); err == nil {
		t.Fatal("foreign domain accepted")
	}
	// No e-mail at all.
	if _, err := sp.Identity(&SAMLAssertion{NameID: "opaque", Attributes: map[string][]string{}}); err == nil {
		t.Fatal("no e-mail accepted")
	}
	// E-mail NameID is used when there is no attribute.
	id, err = sp.Identity(&SAMLAssertion{NameID: "Cy@Example.se", NameIDFormat: samltest.EmailFormat, Attributes: map[string][]string{}})
	if err != nil || id.Email != "cy@example.se" || id.Role != RoleAdmin && id.Role != "presenter" {
		t.Fatal(id, err)
	}
	// No role.
	sp2 := newTestSP(t, idp, func(c *config.SAML) { c.DefaultRole = "" })
	if _, err := sp2.Identity(&SAMLAssertion{NameID: "a@b.se", Attributes: map[string][]string{}}); err == nil {
		t.Fatal("no role accepted")
	}
}

func TestSAML_NegativeAuthnContext(t *testing.T) {
	idp := samltest.New(testIdPID, false)
	sp := newTestSP(t, idp, func(c *config.SAML) { c.RequireAuthnContext = []string{"urn:strong"} })
	_, err := parse(t, sp, idp.Response(baseOpts()))
	wantReason(t, err, "authn_context")
	o := baseOpts()
	o.AuthnContext = "urn:strong"
	if _, err := parse(t, sp, idp.Response(o)); err != nil {
		t.Fatal(err)
	}
	// The request asks for it.
	u, err := sp.AuthnRequestURL(context.Background(), "_id", "rs", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(inflate(t, u), "urn:strong") {
		t.Fatal("RequestedAuthnContext missing")
	}
}

func inflate(t *testing.T, u string) string {
	t.Helper()
	pu, _ := url.Parse(u)
	raw, err := base64.StdEncoding.DecodeString(pu.Query().Get("SAMLRequest"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(flate.NewReader(bytes.NewReader(raw)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSAML_LogicAuthnRequest(t *testing.T) {
	idp := samltest.New(testIdPID, false)
	idp.SSOURL = "https://idp.test/sso?tenant=1"
	certPEM, keyPEM, key, _ := samltest.SPKeyPair()
	dir := t.TempDir()
	cp, kp := filepath.Join(dir, "c.pem"), filepath.Join(dir, "k.pem")
	_ = os.WriteFile(cp, certPEM, 0o600)
	_ = os.WriteFile(kp, keyPEM, 0o600)
	sp := newTestSP(t, idp, func(c *config.SAML) {
		c.SPCertFile, c.SPKeyFile, c.SignRequests, c.NameIDFormat = cp, kp, true, "persistent"
	})
	id := NewSAMLRequestID()
	if len(id) != 41 || id[0] != '_' {
		t.Fatal(id)
	}
	u, err := sp.AuthnRequestURL(context.Background(), id, "relay", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(u, "https://idp.test/sso?tenant=1&SAMLRequest=") {
		t.Fatal(u)
	}
	x := inflate(t, u)
	for _, want := range []string{`ID="` + id + `"`, testACS, testSPEntity, "nameid-format:persistent", "HTTP-POST"} {
		if !strings.Contains(x, want) {
			t.Fatalf("%s missing in %s", want, x)
		}
	}
	// Redirect-binding signature over the exact query string.
	q := u[strings.Index(u, "SAMLRequest="):]
	signed, sigPart, _ := strings.Cut(q, "&Signature=")
	sig, _ := base64.StdEncoding.DecodeString(mustUnescape(t, sigPart))
	sum := sha256.Sum256([]byte(signed))
	if err := rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, sum[:], sig); err != nil {
		t.Fatal(err)
	}
	md, err := sp.SPMetadata()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{testSPEntity, testACS, `AuthnRequestsSigned="true"`, `use="encryption"`, `use="signing"`, "aes128-gcm"} {
		if !bytes.Contains(md, []byte(want)) {
			t.Fatalf("%s missing in metadata", want)
		}
	}
	if sp.Name() == "" || sp.EntityID() != testSPEntity || sp.ACSURL() != testACS {
		t.Fatal("accessors")
	}
	if e, ref, le := sp.Status(); e != testIdPID || ref.IsZero() || le != "" {
		t.Fatal(e, ref, le)
	}
}

func mustUnescape(t *testing.T, s string) string {
	v, err := url.QueryUnescape(s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestSAML_MalformedSPKeys(t *testing.T) {
	certPEM, keyPEM, key, _ := samltest.SPKeyPair()
	otherCert, _, _, _ := samltest.SPKeyPair()
	if _, _, err := ParseSPKeyPair(certPEM, keyPEM); err != nil {
		t.Fatal(err)
	}
	p8, _ := x509MarshalPKCS8(key)
	if _, _, err := ParseSPKeyPair(certPEM, p8); err != nil {
		t.Fatal(err)
	}
	for name, kc := range map[string][2][]byte{
		"no cert":  {[]byte("x"), keyPEM},
		"bad cert": {[]byte("-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----\n"), keyPEM},
		"no key":   {certPEM, []byte("x")},
		"bad key":  {certPEM, []byte("-----BEGIN PRIVATE KEY-----\nAAAA\n-----END PRIVATE KEY-----\n")},
		"mismatch": {otherCert, keyPEM},
	} {
		if _, _, err := ParseSPKeyPair(kc[0], kc[1]); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
	c := config.Default().Auth.SAML
	c.SPCertFile, c.SPKeyFile = "/nonexistent/c", "/nonexistent/k"
	if _, err := NewSAML(c, testSPEntity, testACS); err == nil {
		t.Fatal("missing files accepted")
	}
	dir := t.TempDir()
	cp := filepath.Join(dir, "c.pem")
	_ = os.WriteFile(cp, certPEM, 0o600)
	c.SPCertFile = cp
	if _, err := NewSAML(c, testSPEntity, testACS); err == nil {
		t.Fatal("missing key accepted")
	}
}

func TestSAML_MalformedMetadata(t *testing.T) {
	idp := samltest.New(testIdPID, false)
	good := string(idp.Metadata())
	if md, err := ParseIDPMetadata([]byte(good)); err != nil || md.SSOURL != idp.SSOURL || len(md.Certs) != 1 {
		t.Fatal(md, err)
	}
	wrapped := `<md:EntitiesDescriptor xmlns:md="urn:oasis:names:tc:SAML:2.0:metadata"><md:EntityDescriptor entityID="sp"><md:SPSSODescriptor/></md:EntityDescriptor>` +
		strings.TrimPrefix(good, "") + `</md:EntitiesDescriptor>`
	if md, err := ParseIDPMetadata([]byte(wrapped)); err != nil || md.EntityID != testIdPID {
		t.Fatal(md, err)
	}
	bad := map[string]string{
		"not xml":      "<",
		"wrong root":   "<a/>",
		"dtd":          "<!DOCTYPE x>" + good,
		"two idps":     `<md:EntitiesDescriptor xmlns:md="urn:oasis:names:tc:SAML:2.0:metadata">` + good + good + `</md:EntitiesDescriptor>`,
		"no idp":       `<md:EntityDescriptor xmlns:md="urn:oasis:names:tc:SAML:2.0:metadata" entityID="x"/>`,
		"no entity id": strings.Replace(good, `entityID="`+testIdPID+`"`, "", 1),
		"no saml2":     strings.Replace(good, `protocolSupportEnumeration="urn:oasis:names:tc:SAML:2.0:protocol"`, `protocolSupportEnumeration="x"`, 1),
		"http sso":     strings.Replace(good, `Location="https://idp.test/sso"`, `Location="http://idp.test/sso"`, 1),
		"no redirect":  strings.Replace(good, "bindings:HTTP-Redirect", "bindings:SOAP", 1),
		"bad cert b64": strings.Replace(good, "<ds:X509Certificate>", "<ds:X509Certificate>!!", 1),
		"bad cert der": strings.Replace(good, "<ds:X509Certificate>", "<ds:X509Certificate>AAAA", 1),
		"no cert":      strings.Replace(good, `use="signing"`, `use="encryption"`, 1),
		"too large":    good + strings.Repeat(" ", MaxSAMLMetadataBytes),
	}
	for name, x := range bad {
		if _, err := ParseIDPMetadata([]byte(x)); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
	// Loopback http is fine for development IdPs.
	if _, err := ParseIDPMetadata([]byte(strings.Replace(good, `Location="https://idp.test/sso"`, `Location="http://localhost:8081/sso"`, 1))); err != nil {
		t.Fatal(err)
	}
}

func TestSAML_ResilienceMetadataURL(t *testing.T) {
	idp := samltest.New(testIdPID, false)
	var body []byte
	status := 200
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write(body)
	}))
	defer ts.Close()
	c := config.Default().Auth.SAML
	c.Enabled, c.IDPMetadataURL = true, ts.URL+"/md"
	sp, err := NewSAML(c, testSPEntity, testACS)
	if err != nil {
		t.Fatal(err)
	}
	sp.SetHTTPClient(ts.Client())
	now := time.Now()
	ctx := context.Background()
	// Down at startup: unavailable, and not retried within a minute.
	status = 500
	if _, err := sp.Metadata(ctx, now); !errors.Is(err, ErrSAMLUnavailable) {
		t.Fatal(err)
	}
	status, body = 200, idp.Metadata()
	if _, err := sp.Metadata(ctx, now.Add(10*time.Second)); !errors.Is(err, ErrSAMLUnavailable) {
		t.Fatal("retried too early", err)
	}
	if md, err := sp.Metadata(ctx, now.Add(2*time.Minute)); err != nil || md.EntityID != testIdPID {
		t.Fatal(md, err)
	}
	// A failing refresh keeps the last good metadata.
	body = append(idp.Metadata(), bytes.Repeat([]byte(" "), MaxSAMLMetadataBytes)...)
	if err := sp.Refresh(ctx, now); err == nil {
		t.Fatal("oversized metadata accepted")
	}
	if md, err := sp.Metadata(ctx, now); err != nil || md.EntityID != testIdPID {
		t.Fatal(md, err)
	}
	if _, _, le := sp.Status(); le == "" {
		t.Fatal("last error not reported")
	}
	// Plain http and redirects to http are refused.
	sp.cfg.IDPMetadataURL = "http://idp.test/md"
	if err := sp.Refresh(ctx, now); err == nil {
		t.Fatal("http accepted")
	}
	redir := httptest.NewTLSServer(http.RedirectHandler("http://idp.test/md", http.StatusFound))
	defer redir.Close()
	cl := metadataClient()
	cl.Transport = redir.Client().Transport
	sp.SetHTTPClient(cl)
	sp.cfg.IDPMetadataURL = redir.URL
	if err := sp.Refresh(ctx, now); err == nil {
		t.Fatal("redirect to http accepted")
	}
	sp.SetHTTPClient(ts.Client())
	sp.cfg.IDPMetadataURL = "https://127.0.0.1:1/md"
	if err := sp.Refresh(ctx, now); err == nil {
		t.Fatal("unreachable accepted")
	}
	// Missing and oversized files.
	f := config.Default().Auth.SAML
	f.IDPMetadataFile = "/nonexistent.xml"
	if _, err := NewSAML(f, testSPEntity, testACS); err == nil {
		t.Fatal("missing file accepted")
	}
	big := filepath.Join(t.TempDir(), "big.xml")
	_ = os.WriteFile(big, bytes.Repeat([]byte(" "), MaxSAMLMetadataBytes+1), 0o600)
	f.IDPMetadataFile = big
	if _, err := NewSAML(f, testSPEntity, testACS); err == nil {
		t.Fatal("big file accepted")
	}
	// AuthnRequestURL and ParseResponse report unavailability.
	down := &SAML{cfg: c, client: ts.Client(), lastTry: now}
	if _, err := down.AuthnRequestURL(ctx, "_x", "", now); !errors.Is(err, ErrSAMLUnavailable) {
		t.Fatal(err)
	}
	if _, err := down.ParseResponse(ctx, "", "_x", now); !errors.Is(err, ErrSAMLUnavailable) {
		t.Fatal(err)
	}
}

func x509MarshalPKCS8(key *rsa.PrivateKey) ([]byte, error) {
	der, err := x509.MarshalPKCS8PrivateKey(key)
	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), err
}

func FuzzSAMLResponse(f *testing.F) {
	idp := samltest.New(testIdPID, false)
	md, _ := ParseIDPMetadata(idp.Metadata())
	c := config.Default().Auth.SAML
	sp := &SAML{cfg: c, entityID: testSPEntity, acsURL: testACS}
	o := baseOpts()
	f.Add(idp.Response(o))
	o.SignResponse = true
	f.Add(idp.Response(o))
	f.Add([]byte("<samlp:Response xmlns:samlp='urn:oasis:names:tc:SAML:2.0:protocol'><x/></samlp:Response>"))
	f.Add([]byte("<!DOCTYPE a><a/>"))
	now := time.Now()
	f.Fuzz(func(t *testing.T, raw []byte) {
		a, err := sp.validate(md, raw, "_req1", now)
		if err == nil && a.NameID == "" {
			t.Fatal("accepted an assertion without NameID")
		}
	})
}
