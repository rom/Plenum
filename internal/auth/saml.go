package auth

import (
	"bytes"
	"compress/flate"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/beevik/etree"

	"github.com/rom/plenum/internal/config"
)

// SAML 2.0 namespaces, bindings and identifiers.
const (
	samlNSProtocol   = "urn:oasis:names:tc:SAML:2.0:protocol"
	samlNSAssertion  = "urn:oasis:names:tc:SAML:2.0:assertion"
	samlNSMetadata   = "urn:oasis:names:tc:SAML:2.0:metadata"
	samlNSDSig       = "http://www.w3.org/2000/09/xmldsig#"
	samlBindingPOST  = "urn:oasis:names:tc:SAML:2.0:bindings:HTTP-POST"
	samlBindingRedir = "urn:oasis:names:tc:SAML:2.0:bindings:HTTP-Redirect"
	samlRSASHA256    = "http://www.w3.org/2001/04/xmldsig-more#rsa-sha256"
)

const (
	// MaxSAMLMetadataBytes bounds IdP metadata (file or URL).
	MaxSAMLMetadataBytes = 1 << 20
	// MaxSAMLResponseBytes bounds the base64 SAMLResponse form field.
	MaxSAMLResponseBytes = 256 << 10
	samlFetchTimeout     = 10 * time.Second
	samlRetryAfter       = time.Minute
)

// ErrSAMLUnavailable means the IdP metadata could not be loaded.
var ErrSAMLUnavailable = errors.New("saml: identity provider metadata unavailable")

// IDPMetadata is what Plenum needs from the IdP's metadata.
type IDPMetadata struct {
	EntityID string
	SSOURL   string
	Certs    []*x509.Certificate
}

// SAML is a SAML 2.0 service provider.
type SAML struct {
	cfg      config.SAML
	entityID string
	acsURL   string
	spKey    *rsa.PrivateKey
	spCert   *x509.Certificate
	client   *http.Client

	mu        sync.RWMutex
	idp       *IDPMetadata
	lastTry   time.Time
	lastErr   error
	refreshed time.Time
}

// NewSAML builds a service provider. SP key material and a metadata file
// are read immediately (before the sandbox closes the file system); a
// metadata URL is fetched by Refresh.
func NewSAML(cfg config.SAML, entityID, acsURL string) (*SAML, error) {
	s := &SAML{cfg: cfg, entityID: entityID, acsURL: acsURL, client: metadataClient()}
	if cfg.SPKeyFile != "" {
		key, cert, err := loadSPKeyPair(cfg.SPCertFile, cfg.SPKeyFile)
		if err != nil {
			return nil, err
		}
		s.spKey, s.spCert = key, cert
	}
	if cfg.IDPMetadataFile != "" {
		if err := s.Refresh(context.Background(), time.Now()); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// Name is the login button label.
func (s *SAML) Name() string { return s.cfg.Name }

// EntityID is the SP entity ID.
func (s *SAML) EntityID() string { return s.entityID }

// ACSURL is the assertion consumer service URL.
func (s *SAML) ACSURL() string { return s.acsURL }

// Status describes the metadata state for the admin overview.
func (s *SAML) Status() (idpEntityID string, refreshed time.Time, lastErr string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.idp != nil {
		idpEntityID = s.idp.EntityID
	}
	if s.lastErr != nil {
		lastErr = s.lastErr.Error()
	}
	return idpEntityID, s.refreshed, lastErr
}

func metadataClient() *http.Client {
	return &http.Client{
		Timeout: samlFetchTimeout,
		Transport: &http.Transport{
			Proxy:               http.ProxyFromEnvironment,
			TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12},
			TLSHandshakeTimeout: samlFetchTimeout,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 || req.URL.Scheme != "https" {
				return errors.New("saml: metadata redirect refused")
			}
			return nil
		},
	}
}

// SetHTTPClient replaces the metadata HTTP client (tests).
func (s *SAML) SetHTTPClient(c *http.Client) { s.client = c }

func loadSPKeyPair(certFile, keyFile string) (*rsa.PrivateKey, *x509.Certificate, error) {
	cb, err := os.ReadFile(certFile) // #nosec G304 -- operator supplied path
	if err != nil {
		return nil, nil, fmt.Errorf("saml: sp_cert_file: %w", err)
	}
	kb, err := os.ReadFile(keyFile) // #nosec G304 -- operator supplied path
	if err != nil {
		return nil, nil, fmt.Errorf("saml: sp_key_file: %w", err)
	}
	return ParseSPKeyPair(cb, kb)
}

// ParseSPKeyPair parses a PEM certificate and RSA private key (PKCS#1 or
// PKCS#8) and checks that they belong together.
func ParseSPKeyPair(certPEM, keyPEM []byte) (*rsa.PrivateKey, *x509.Certificate, error) {
	cblk, _ := pem.Decode(certPEM)
	if cblk == nil || cblk.Type != "CERTIFICATE" {
		return nil, nil, errors.New("saml: sp_cert_file is not a PEM certificate")
	}
	cert, err := x509.ParseCertificate(cblk.Bytes)
	if err != nil {
		return nil, nil, fmt.Errorf("saml: sp certificate: %w", err)
	}
	kblk, _ := pem.Decode(keyPEM)
	if kblk == nil {
		return nil, nil, errors.New("saml: sp_key_file is not PEM")
	}
	var key *rsa.PrivateKey
	if k, err := x509.ParsePKCS1PrivateKey(kblk.Bytes); err == nil {
		key = k
	} else if k8, err := x509.ParsePKCS8PrivateKey(kblk.Bytes); err == nil {
		rk, ok := k8.(*rsa.PrivateKey)
		if !ok {
			return nil, nil, errors.New("saml: sp key must be RSA")
		}
		key = rk
	} else {
		return nil, nil, errors.New("saml: sp key: unsupported format")
	}
	pub, ok := cert.PublicKey.(*rsa.PublicKey)
	if !ok || !pub.Equal(&key.PublicKey) {
		return nil, nil, errors.New("saml: sp certificate does not match the key")
	}
	if key.N.BitLen() < 2048 {
		return nil, nil, errors.New("saml: sp key must be at least 2048 bits")
	}
	return key, cert, nil
}

// Refresh re-reads the IdP metadata from the file or URL. On failure the
// previous metadata stays in use.
func (s *SAML) Refresh(ctx context.Context, now time.Time) error {
	s.mu.Lock()
	s.lastTry = now
	s.mu.Unlock()
	md, err := s.loadMetadata(ctx)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastErr = err
	if err != nil {
		return err
	}
	s.idp, s.refreshed = md, now
	return nil
}

func (s *SAML) loadMetadata(ctx context.Context) (*IDPMetadata, error) {
	var raw []byte
	if s.cfg.IDPMetadataFile != "" {
		st, err := os.Stat(s.cfg.IDPMetadataFile)
		if err != nil {
			return nil, fmt.Errorf("saml: idp_metadata_file: %w", err)
		}
		if st.Size() > MaxSAMLMetadataBytes {
			return nil, errors.New("saml: idp metadata too large")
		}
		if raw, err = os.ReadFile(s.cfg.IDPMetadataFile); err != nil { // #nosec G304 -- operator supplied path
			return nil, fmt.Errorf("saml: idp_metadata_file: %w", err)
		}
	} else {
		u, err := url.Parse(s.cfg.IDPMetadataURL)
		if err != nil || u.Scheme != "https" {
			return nil, errors.New("saml: idp_metadata_url must be https")
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/samlmetadata+xml, application/xml, text/xml")
		res, err := s.client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("saml: fetch metadata: %w", err)
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("saml: fetch metadata: HTTP %d", res.StatusCode)
		}
		if raw, err = io.ReadAll(io.LimitReader(res.Body, MaxSAMLMetadataBytes+1)); err != nil {
			return nil, fmt.Errorf("saml: fetch metadata: %w", err)
		}
	}
	return ParseIDPMetadata(raw)
}

// Metadata returns the IdP metadata, loading it on first use. Failed
// loads are retried at most once a minute.
func (s *SAML) Metadata(ctx context.Context, now time.Time) (*IDPMetadata, error) {
	s.mu.RLock()
	md, last := s.idp, s.lastTry
	s.mu.RUnlock()
	if md != nil {
		return md, nil
	}
	if !last.IsZero() && now.Sub(last) < samlRetryAfter {
		return nil, ErrSAMLUnavailable
	}
	if err := s.Refresh(ctx, now); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrSAMLUnavailable, err)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.idp, nil
}

// ParseIDPMetadata extracts the entity ID, HTTP-Redirect SSO endpoint and
// signing certificates of the single IdP in an EntityDescriptor or
// EntitiesDescriptor.
func ParseIDPMetadata(raw []byte) (*IDPMetadata, error) {
	if len(raw) > MaxSAMLMetadataBytes {
		return nil, errors.New("saml: idp metadata too large")
	}
	doc, err := parseXML(raw)
	if err != nil {
		return nil, fmt.Errorf("saml: metadata: %w", err)
	}
	root := doc.Root()
	var entities []*etree.Element
	switch {
	case isEl(root, samlNSMetadata, "EntityDescriptor"):
		entities = []*etree.Element{root}
	case isEl(root, samlNSMetadata, "EntitiesDescriptor"):
		entities = descendants(root, samlNSMetadata, "EntityDescriptor")
	default:
		return nil, errors.New("saml: metadata: not an EntityDescriptor")
	}
	var md *IDPMetadata
	for _, ed := range entities {
		idps := children(ed, samlNSMetadata, "IDPSSODescriptor")
		if len(idps) == 0 {
			continue
		}
		if md != nil || len(idps) > 1 {
			return nil, errors.New("saml: metadata describes more than one identity provider")
		}
		idp := idps[0]
		if !strings.Contains(attr(idp, "protocolSupportEnumeration"), samlNSProtocol) {
			return nil, errors.New("saml: metadata: IdP does not support SAML 2.0")
		}
		md = &IDPMetadata{EntityID: attr(ed, "entityID")}
		if md.EntityID == "" {
			return nil, errors.New("saml: metadata: missing entityID")
		}
		for _, sso := range children(idp, samlNSMetadata, "SingleSignOnService") {
			if attr(sso, "Binding") == samlBindingRedir && md.SSOURL == "" {
				md.SSOURL = attr(sso, "Location")
			}
		}
		u, err := url.Parse(md.SSOURL)
		if md.SSOURL == "" || err != nil || u.Host == "" || (u.Scheme != "https" && !isLoopback(u.Hostname())) {
			return nil, errors.New("saml: metadata: no https HTTP-Redirect SingleSignOnService")
		}
		for _, kd := range children(idp, samlNSMetadata, "KeyDescriptor") {
			if use := attr(kd, "use"); use != "" && use != "signing" {
				continue
			}
			for _, c := range descendants(kd, samlNSDSig, "X509Certificate") {
				der, err := base64.StdEncoding.DecodeString(stripSpace(c.Text()))
				if err != nil {
					return nil, errors.New("saml: metadata: bad certificate encoding")
				}
				cert, err := x509.ParseCertificate(der)
				if err != nil {
					return nil, fmt.Errorf("saml: metadata: certificate: %w", err)
				}
				md.Certs = append(md.Certs, cert)
			}
		}
		if len(md.Certs) == 0 {
			return nil, errors.New("saml: metadata: no signing certificate")
		}
	}
	if md == nil {
		return nil, errors.New("saml: metadata: no IDPSSODescriptor")
	}
	return md, nil
}

func isLoopback(h string) bool { return h == "localhost" || h == "127.0.0.1" || h == "::1" }

// NewSAMLRequestID returns a random request ID (an XML NCName).
func NewSAMLRequestID() string {
	var b [20]byte
	_, _ = rand.Read(b[:])
	return "_" + hex.EncodeToString(b[:])
}

// AuthnRequestURL builds the HTTP-Redirect URL that starts a login.
func (s *SAML) AuthnRequestURL(ctx context.Context, id, relayState string, now time.Time) (string, error) {
	md, err := s.Metadata(ctx, now)
	if err != nil {
		return "", err
	}
	doc := etree.NewDocument()
	req := doc.CreateElement("samlp:AuthnRequest")
	req.CreateAttr("xmlns:samlp", samlNSProtocol)
	req.CreateAttr("xmlns:saml", samlNSAssertion)
	req.CreateAttr("ID", id)
	req.CreateAttr("Version", "2.0")
	req.CreateAttr("IssueInstant", now.UTC().Format("2006-01-02T15:04:05Z"))
	req.CreateAttr("Destination", md.SSOURL)
	req.CreateAttr("AssertionConsumerServiceURL", s.acsURL)
	req.CreateAttr("ProtocolBinding", samlBindingPOST)
	req.CreateElement("saml:Issuer").SetText(s.entityID)
	pol := req.CreateElement("samlp:NameIDPolicy")
	if f := config.SAMLNameIDFormats[s.cfg.NameIDFormat]; f != "" {
		pol.CreateAttr("Format", f)
	}
	pol.CreateAttr("AllowCreate", "true")
	if len(s.cfg.RequireAuthnContext) > 0 {
		rac := req.CreateElement("samlp:RequestedAuthnContext")
		rac.CreateAttr("Comparison", "exact")
		for _, c := range s.cfg.RequireAuthnContext {
			rac.CreateElement("saml:AuthnContextClassRef").SetText(c)
		}
	}
	xmlBytes, err := doc.WriteToBytes()
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	fw, _ := flate.NewWriter(&buf, flate.BestCompression)
	_, _ = fw.Write(xmlBytes)
	_ = fw.Close()
	q := "SAMLRequest=" + url.QueryEscape(base64.StdEncoding.EncodeToString(buf.Bytes()))
	if relayState != "" {
		q += "&RelayState=" + url.QueryEscape(relayState)
	}
	if s.cfg.SignRequests && s.spKey != nil {
		q += "&SigAlg=" + url.QueryEscape(samlRSASHA256)
		sum := sha256.Sum256([]byte(q))
		sig, err := rsa.SignPKCS1v15(rand.Reader, s.spKey, crypto.SHA256, sum[:])
		if err != nil {
			return "", err
		}
		q += "&Signature=" + url.QueryEscape(base64.StdEncoding.EncodeToString(sig))
	}
	sep := "?"
	if strings.Contains(md.SSOURL, "?") {
		sep = "&"
	}
	return md.SSOURL + sep + q, nil
}

// SPMetadata renders the service provider metadata document.
func (s *SAML) SPMetadata() ([]byte, error) {
	doc := etree.NewDocument()
	doc.CreateProcInst("xml", `version="1.0" encoding="UTF-8"`)
	ed := doc.CreateElement("md:EntityDescriptor")
	ed.CreateAttr("xmlns:md", samlNSMetadata)
	ed.CreateAttr("xmlns:ds", samlNSDSig)
	ed.CreateAttr("entityID", s.entityID)
	sp := ed.CreateElement("md:SPSSODescriptor")
	sp.CreateAttr("AuthnRequestsSigned", fmt.Sprint(s.cfg.SignRequests && s.spKey != nil))
	sp.CreateAttr("WantAssertionsSigned", "true")
	sp.CreateAttr("protocolSupportEnumeration", samlNSProtocol)
	if s.spCert != nil {
		b64 := base64.StdEncoding.EncodeToString(s.spCert.Raw)
		uses := []string{"encryption"}
		if s.cfg.SignRequests {
			uses = append([]string{"signing"}, uses...)
		}
		for _, use := range uses {
			kd := sp.CreateElement("md:KeyDescriptor")
			kd.CreateAttr("use", use)
			kd.CreateElement("ds:KeyInfo").CreateElement("ds:X509Data").CreateElement("ds:X509Certificate").SetText(b64)
			if use == "encryption" {
				for _, alg := range []string{xencAES256GCM, xencAES128GCM, xencAES256CBC, xencAES128CBC} {
					kd.CreateElement("md:EncryptionMethod").CreateAttr("Algorithm", alg)
				}
			}
		}
	}
	if f := config.SAMLNameIDFormats[s.cfg.NameIDFormat]; f != "" {
		sp.CreateElement("md:NameIDFormat").SetText(f)
	}
	acs := sp.CreateElement("md:AssertionConsumerService")
	acs.CreateAttr("Binding", samlBindingPOST)
	acs.CreateAttr("Location", s.acsURL)
	acs.CreateAttr("index", "0")
	acs.CreateAttr("isDefault", "true")
	doc.Indent(2)
	return doc.WriteToBytes()
}

// ---- XML helpers ----

const (
	maxXMLDepth    = 48
	maxXMLElements = 20000
)

var errXMLDTD = errors.New("DTDs, entities and processing instructions are not allowed")

// parseXML parses untrusted XML strictly: no DTD or entity declarations,
// no processing instructions other than the XML declaration, no duplicate
// attributes, bounded depth and size.
func parseXML(raw []byte) (*etree.Document, error) {
	low := bytes.ToLower(raw)
	if bytes.Contains(low, []byte("<!doctype")) || bytes.Contains(low, []byte("<!entity")) {
		return nil, errXMLDTD
	}
	doc := etree.NewDocument()
	doc.ReadSettings = etree.ReadSettings{PreserveDuplicateAttrs: true, ValidateInput: true}
	if err := doc.ReadFromBytes(raw); err != nil {
		return nil, fmt.Errorf("malformed XML: %w", err)
	}
	for _, t := range doc.Child {
		switch x := t.(type) {
		case *etree.Directive:
			return nil, errXMLDTD
		case *etree.ProcInst:
			if x.Target != "xml" {
				return nil, errXMLDTD
			}
		}
	}
	if doc.Root() == nil {
		return nil, errors.New("empty XML document")
	}
	n := 0
	if err := checkTree(doc.Root(), 1, &n); err != nil {
		return nil, err
	}
	return doc, nil
}

func checkTree(el *etree.Element, depth int, n *int) error {
	*n++
	if depth > maxXMLDepth || *n > maxXMLElements {
		return errors.New("XML too deep or too large")
	}
	seen := map[string]bool{}
	for _, a := range el.Attr {
		if a.Space == "xmlns" || (a.Space == "" && a.Key == "xmlns") {
			continue
		}
		if seen[a.Key] {
			return errors.New("duplicate attribute")
		}
		seen[a.Key] = true
	}
	for _, t := range el.Child {
		switch x := t.(type) {
		case *etree.Element:
			if err := checkTree(x, depth+1, n); err != nil {
				return err
			}
		case *etree.Directive, *etree.ProcInst:
			return errXMLDTD
		}
	}
	return nil
}

func isEl(el *etree.Element, ns, tag string) bool {
	return el != nil && el.Tag == tag && el.NamespaceURI() == ns
}

func children(el *etree.Element, ns, tag string) []*etree.Element {
	var out []*etree.Element
	for _, c := range el.ChildElements() {
		if isEl(c, ns, tag) {
			out = append(out, c)
		}
	}
	return out
}

func descendants(el *etree.Element, ns, tag string) []*etree.Element {
	var out []*etree.Element
	var walk func(*etree.Element)
	walk = func(e *etree.Element) {
		for _, c := range e.ChildElements() {
			if isEl(c, ns, tag) {
				out = append(out, c)
			}
			walk(c)
		}
	}
	walk(el)
	return out
}

// attr returns an unprefixed attribute value.
func attr(el *etree.Element, key string) string {
	for _, a := range el.Attr {
		if a.Space == "" && a.Key == key {
			return a.Value
		}
	}
	return ""
}

func stripSpace(s string) string {
	return strings.Map(func(r rune) rune {
		if r == ' ' || r == '\n' || r == '\r' || r == '\t' {
			return -1
		}
		return r
	}, s)
}
