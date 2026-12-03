package auth

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/beevik/etree"
	dsig "github.com/russellhaering/goxmldsig"
	"github.com/russellhaering/goxmldsig/etreeutils"
)

const (
	samlStatusSuccess = "urn:oasis:names:tc:SAML:2.0:status:Success"
	samlCMBearer      = "urn:oasis:names:tc:SAML:2.0:cm:bearer"
	samlNameIDEmail   = "urn:oasis:names:tc:SAML:1.1:nameid-format:emailAddress"
	samlNameIDTrans   = "urn:oasis:names:tc:SAML:2.0:nameid-format:transient"
)

// Algorithms accepted in XML signatures. SHA-1 (rsa-sha1, ecdsa-sha1,
// the sha1 digest) and the "with comments" canonicalisations are refused.
var (
	samlSigMethods = map[string]bool{
		"http://www.w3.org/2001/04/xmldsig-more#rsa-sha256":   true,
		"http://www.w3.org/2001/04/xmldsig-more#rsa-sha384":   true,
		"http://www.w3.org/2001/04/xmldsig-more#rsa-sha512":   true,
		"http://www.w3.org/2001/04/xmldsig-more#ecdsa-sha256": true,
		"http://www.w3.org/2001/04/xmldsig-more#ecdsa-sha384": true,
		"http://www.w3.org/2001/04/xmldsig-more#ecdsa-sha512": true,
	}
	samlDigests = map[string]bool{
		"http://www.w3.org/2001/04/xmlenc#sha256":       true,
		"http://www.w3.org/2001/04/xmldsig-more#sha384": true,
		"http://www.w3.org/2001/04/xmlenc#sha512":       true,
	}
	samlC14N = map[string]bool{
		"http://www.w3.org/2001/10/xml-exc-c14n#":         true,
		"http://www.w3.org/TR/2001/REC-xml-c14n-20010315": true,
		"http://www.w3.org/2006/12/xml-c14n11":            true,
	}
	samlTransforms = map[string]bool{
		"http://www.w3.org/2000/09/xmldsig#enveloped-signature": true,
		"http://www.w3.org/2001/10/xml-exc-c14n#":               true,
		"http://www.w3.org/TR/2001/REC-xml-c14n-20010315":       true,
		"http://www.w3.org/2006/12/xml-c14n11":                  true,
	}
)

// SAMLAssertion is the verified content of a login response.
type SAMLAssertion struct {
	ID           string
	Issuer       string
	NameID       string
	NameIDFormat string
	AuthnContext string
	// Expires is when the assertion can no longer be used (replay cache
	// lifetime).
	Expires    time.Time
	Attributes map[string][]string
}

// SAMLError is a validation failure with a short machine reason.
type SAMLError struct {
	Reason string
	Err    error
}

func (e *SAMLError) Error() string { return "saml: " + e.Reason + ": " + e.Err.Error() }
func (e *SAMLError) Unwrap() error { return e.Err }

func samlErr(reason, format string, a ...any) error {
	return &SAMLError{Reason: reason, Err: fmt.Errorf(format, a...)}
}

// ParseResponse decodes, verifies and validates a base64 SAMLResponse
// against the request ID Plenum issued. Only the elements covered by a
// valid signature are used.
func (s *SAML) ParseResponse(ctx context.Context, encoded, requestID string, now time.Time) (*SAMLAssertion, error) {
	md, err := s.Metadata(ctx, now)
	if err != nil {
		return nil, err
	}
	if len(encoded) > MaxSAMLResponseBytes {
		return nil, samlErr("size", "response too large")
	}
	raw, err := base64.StdEncoding.DecodeString(stripSpace(encoded))
	if err != nil {
		return nil, samlErr("malformed", "bad base64")
	}
	return s.validate(md, raw, requestID, now)
}

func (s *SAML) validate(md *IDPMetadata, raw []byte, requestID string, now time.Time) (*SAMLAssertion, error) {
	doc, err := parseXML(raw)
	if err != nil {
		return nil, samlErr("malformed", "%v", err)
	}
	root := doc.Root()
	if !isEl(root, samlNSProtocol, "Response") {
		return nil, samlErr("malformed", "not a samlp:Response")
	}
	if err := uniqueIDs(root); err != nil {
		return nil, err
	}
	// Exactly one assertion anywhere in the document: a second (wrapped)
	// one is never silently ignored.
	nPlain := len(descendants(root, samlNSAssertion, "Assertion"))
	nEnc := len(descendants(root, samlNSAssertion, "EncryptedAssertion"))
	if nPlain+nEnc != 1 {
		return nil, samlErr("assertion_count", "expected exactly one assertion, found %d", nPlain+nEnc)
	}
	resp, respSigned := root, false
	if len(children(root, samlNSDSig, "Signature")) > 0 {
		if resp, err = verifyElement(root, md.Certs, now); err != nil {
			return nil, err
		}
		respSigned = true
	}
	if err := s.checkResponse(resp, md, requestID); err != nil {
		return nil, err
	}
	plain := children(resp, samlNSAssertion, "Assertion")
	enc := children(resp, samlNSAssertion, "EncryptedAssertion")
	if len(plain)+len(enc) != 1 {
		return nil, samlErr("assertion_count", "the assertion must be a direct child of the response")
	}
	var a *etree.Element
	if len(enc) == 1 {
		if a, err = s.decryptAssertion(enc[0], respSigned); err != nil {
			return nil, err
		}
	} else {
		a = plain[0]
	}
	switch n := len(children(a, samlNSDSig, "Signature")); {
	case n > 0:
		if a, err = verifyElement(a, md.Certs, now); err != nil {
			return nil, err
		}
	case !respSigned:
		return nil, samlErr("unsigned", "neither the response nor the assertion is signed")
	}
	return s.checkAssertion(a, md, requestID, now)
}

func uniqueIDs(root *etree.Element) error {
	seen := map[string]bool{}
	var walk func(*etree.Element) error
	walk = func(e *etree.Element) error {
		if id := attr(e, "ID"); id != "" {
			if seen[id] {
				return samlErr("duplicate_id", "duplicate ID %q", id)
			}
			seen[id] = true
		}
		for _, c := range e.ChildElements() {
			if err := walk(c); err != nil {
				return err
			}
		}
		return nil
	}
	return walk(root)
}

func (s *SAML) checkResponse(resp *etree.Element, md *IDPMetadata, requestID string) error {
	if attr(resp, "Version") != "2.0" {
		return samlErr("malformed", "unsupported SAML version")
	}
	if attr(resp, "Destination") != s.acsURL {
		return samlErr("destination", "destination %q does not match", attr(resp, "Destination"))
	}
	if requestID == "" || attr(resp, "InResponseTo") != requestID {
		return samlErr("in_response_to", "InResponseTo does not match the login request")
	}
	iss := children(resp, samlNSAssertion, "Issuer")
	if len(iss) > 1 {
		return samlErr("issuer", "several issuers")
	}
	if len(iss) == 1 {
		if v, err := strictText(iss[0]); err != nil || v != md.EntityID {
			return samlErr("issuer", "unexpected response issuer")
		}
	}
	st := children(resp, samlNSProtocol, "Status")
	if len(st) != 1 {
		return samlErr("status", "missing status")
	}
	code := children(st[0], samlNSProtocol, "StatusCode")
	if len(code) != 1 || attr(code[0], "Value") != samlStatusSuccess {
		v := ""
		if len(code) == 1 {
			v = attr(code[0], "Value")
		}
		return samlErr("status", "IdP returned status %q", v)
	}
	return nil
}

// verifyElement checks the single enveloped signature of el and returns
// the element rebuilt from the signed bytes. The caller must use only
// the returned element.
func verifyElement(el *etree.Element, certs []*x509.Certificate, now time.Time) (*etree.Element, error) {
	sigs := children(el, samlNSDSig, "Signature")
	if len(sigs) != 1 {
		return nil, samlErr("signature", "expected one signature on %s", el.Tag)
	}
	id := attr(el, "ID")
	if id == "" {
		return nil, samlErr("signature", "signed element has no ID")
	}
	if err := checkSignedInfo(sigs[0], id); err != nil {
		return nil, err
	}
	top := el
	for top.Parent() != nil {
		top = top.Parent()
	}
	refs := 0
	for _, sig := range append(descendants(top, samlNSDSig, "Signature"), selfIf(top, samlNSDSig, "Signature")...) {
		for _, si := range children(sig, samlNSDSig, "SignedInfo") {
			for _, r := range children(si, samlNSDSig, "Reference") {
				if attr(r, "URI") == "#"+id {
					refs++
				}
			}
		}
	}
	if refs != 1 {
		return nil, samlErr("signature", "element is referenced by %d signatures", refs)
	}
	nsctx, err := etreeutils.NSBuildParentContext(el)
	if err != nil {
		return nil, samlErr("signature", "%v", err)
	}
	detached, err := etreeutils.NSDetatch(nsctx, el)
	if err != nil {
		return nil, samlErr("signature", "%v", err)
	}
	var lastErr error = errors.New("no certificate")
	for _, c := range certs {
		vc := dsig.NewDefaultValidationContext(&dsig.MemoryX509CertificateStore{Roots: []*x509.Certificate{c}})
		vc.Clock = dsig.NewFakeClockAt(now)
		out, err := vc.Validate(detached)
		if err != nil {
			lastErr = err
			continue
		}
		if out.Tag != el.Tag || attr(out, "ID") != id || out.NamespaceURI() != el.NamespaceURI() {
			return nil, samlErr("signature", "signed content does not match the element")
		}
		if len(children(out, samlNSDSig, "Signature")) != 0 {
			return nil, samlErr("signature", "signature not enveloped")
		}
		return out, nil
	}
	return nil, samlErr("signature", "%v", lastErr)
}

func selfIf(el *etree.Element, ns, tag string) []*etree.Element {
	if isEl(el, ns, tag) {
		return []*etree.Element{el}
	}
	return nil
}

func checkSignedInfo(sig *etree.Element, id string) error {
	one := func(parent *etree.Element, tag string) (*etree.Element, error) {
		c := children(parent, samlNSDSig, tag)
		if len(c) != 1 {
			return nil, samlErr("signature", "expected one %s", tag)
		}
		return c[0], nil
	}
	si, err := one(sig, "SignedInfo")
	if err != nil {
		return err
	}
	if _, err := one(sig, "SignatureValue"); err != nil {
		return err
	}
	cm, err := one(si, "CanonicalizationMethod")
	if err != nil {
		return err
	}
	if !samlC14N[attr(cm, "Algorithm")] {
		return samlErr("algorithm", "canonicalization %q not allowed", attr(cm, "Algorithm"))
	}
	sm, err := one(si, "SignatureMethod")
	if err != nil {
		return err
	}
	if !samlSigMethods[attr(sm, "Algorithm")] {
		return samlErr("algorithm", "signature method %q not allowed", attr(sm, "Algorithm"))
	}
	ref, err := one(si, "Reference")
	if err != nil {
		return err
	}
	if attr(ref, "URI") != "#"+id {
		return samlErr("signature", "reference does not point at the signed element")
	}
	trs := children(ref, samlNSDSig, "Transforms")
	if len(trs) > 1 {
		return samlErr("signature", "several Transforms")
	}
	for _, t := range trs {
		for _, tr := range t.ChildElements() {
			if !isEl(tr, samlNSDSig, "Transform") || !samlTransforms[attr(tr, "Algorithm")] {
				return samlErr("algorithm", "transform %q not allowed", attr(tr, "Algorithm"))
			}
		}
	}
	dm, err := one(ref, "DigestMethod")
	if err != nil {
		return err
	}
	if !samlDigests[attr(dm, "Algorithm")] {
		return samlErr("algorithm", "digest %q not allowed", attr(dm, "Algorithm"))
	}
	return nil
}

// strictText returns the text of an element that must contain only
// character data: comments or child elements (NameID truncation tricks)
// are refused.
func strictText(el *etree.Element) (string, error) {
	var b strings.Builder
	for _, t := range el.Child {
		cd, ok := t.(*etree.CharData)
		if !ok {
			return "", samlErr("malformed", "unexpected content in %s", el.Tag)
		}
		b.WriteString(cd.Data)
	}
	return strings.TrimSpace(b.String()), nil
}

func parseSAMLTime(v string) (time.Time, error) {
	if v == "" {
		return time.Time{}, errors.New("missing time")
	}
	return time.Parse(time.RFC3339Nano, v)
}

func (s *SAML) checkAssertion(a *etree.Element, md *IDPMetadata, requestID string, now time.Time) (*SAMLAssertion, error) {
	if !isEl(a, samlNSAssertion, "Assertion") || attr(a, "Version") != "2.0" || attr(a, "ID") == "" {
		return nil, samlErr("malformed", "invalid assertion")
	}
	skew := s.cfg.ClockSkew
	out := &SAMLAssertion{ID: attr(a, "ID"), Attributes: map[string][]string{}}
	iss := children(a, samlNSAssertion, "Issuer")
	if len(iss) != 1 {
		return nil, samlErr("issuer", "assertion needs one issuer")
	}
	v, err := strictText(iss[0])
	if err != nil || v != md.EntityID {
		return nil, samlErr("issuer", "unexpected assertion issuer")
	}
	out.Issuer = v
	subj := children(a, samlNSAssertion, "Subject")
	if len(subj) != 1 {
		return nil, samlErr("subject", "assertion needs one subject")
	}
	nids := children(subj[0], samlNSAssertion, "NameID")
	if len(nids) != 1 || len(subj[0].ChildElements()) != len(nids)+len(children(subj[0], samlNSAssertion, "SubjectConfirmation")) {
		return nil, samlErr("subject", "subject needs exactly one plain NameID")
	}
	if out.NameID, err = strictText(nids[0]); err != nil || out.NameID == "" || len(out.NameID) > 512 {
		return nil, samlErr("subject", "invalid NameID")
	}
	out.NameIDFormat = attr(nids[0], "Format")
	confirmed := false
	for _, sc := range children(subj[0], samlNSAssertion, "SubjectConfirmation") {
		if attr(sc, "Method") != samlCMBearer {
			continue
		}
		data := children(sc, samlNSAssertion, "SubjectConfirmationData")
		if len(data) != 1 {
			continue
		}
		d := data[0]
		if attr(d, "Recipient") != s.acsURL || attr(d, "InResponseTo") != requestID {
			continue
		}
		noa, err := parseSAMLTime(attr(d, "NotOnOrAfter"))
		if err != nil || !now.Before(noa.Add(skew)) {
			continue
		}
		if nb := attr(d, "NotBefore"); nb != "" {
			t, err := parseSAMLTime(nb)
			if err != nil || now.Add(skew).Before(t) {
				continue
			}
		}
		confirmed = true
		if noa.After(out.Expires) {
			out.Expires = noa
		}
	}
	if !confirmed {
		return nil, samlErr("subject_confirmation", "no valid bearer confirmation (recipient, InResponseTo or time)")
	}
	conds := children(a, samlNSAssertion, "Conditions")
	if len(conds) != 1 {
		return nil, samlErr("conditions", "assertion needs one Conditions element")
	}
	c := conds[0]
	if nb := attr(c, "NotBefore"); nb != "" {
		t, err := parseSAMLTime(nb)
		if err != nil || now.Add(skew).Before(t) {
			return nil, samlErr("not_yet_valid", "assertion is not yet valid")
		}
	}
	if na := attr(c, "NotOnOrAfter"); na != "" {
		t, err := parseSAMLTime(na)
		if err != nil || !now.Before(t.Add(skew)) {
			return nil, samlErr("expired", "assertion has expired")
		}
		if t.After(out.Expires) {
			out.Expires = t
		}
	}
	ars := children(c, samlNSAssertion, "AudienceRestriction")
	if len(ars) == 0 {
		return nil, samlErr("audience", "no audience restriction")
	}
	for _, ar := range ars {
		ok := false
		for _, au := range children(ar, samlNSAssertion, "Audience") {
			if t, err := strictText(au); err == nil && t == s.entityID {
				ok = true
			}
		}
		if !ok {
			return nil, samlErr("audience", "assertion is not meant for this service")
		}
	}
	stmts := children(a, samlNSAssertion, "AuthnStatement")
	if len(stmts) == 0 {
		return nil, samlErr("authn_statement", "no AuthnStatement")
	}
	if sn := attr(stmts[0], "SessionNotOnOrAfter"); sn != "" {
		t, err := parseSAMLTime(sn)
		if err != nil || !now.Before(t.Add(skew)) {
			return nil, samlErr("expired", "IdP session has ended")
		}
	}
	for _, ac := range children(stmts[0], samlNSAssertion, "AuthnContext") {
		for _, ref := range children(ac, samlNSAssertion, "AuthnContextClassRef") {
			out.AuthnContext, _ = strictText(ref)
		}
	}
	if len(s.cfg.RequireAuthnContext) > 0 && !containsStr(s.cfg.RequireAuthnContext, out.AuthnContext) {
		return nil, samlErr("authn_context", "authentication context %q is not allowed", out.AuthnContext)
	}
	for _, as := range children(a, samlNSAssertion, "AttributeStatement") {
		for _, at := range children(as, samlNSAssertion, "Attribute") {
			var vals []string
			for _, av := range children(at, samlNSAssertion, "AttributeValue") {
				if t, err := strictText(av); err == nil && t != "" {
					vals = append(vals, t)
				}
			}
			for _, k := range []string{attr(at, "Name"), attr(at, "FriendlyName")} {
				if k != "" {
					k = strings.ToLower(k)
					out.Attributes[k] = append(out.Attributes[k], vals...)
				}
			}
		}
	}
	return out, nil
}

func containsStr(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// Well-known attribute names (lower-cased), tried in order when the
// configuration does not name one.
var (
	samlEmailAttrs = []string{"email", "mail", "emailaddress",
		"http://schemas.xmlsoap.org/ws/2005/05/identity/claims/emailaddress", "urn:oid:0.9.2342.19200300.100.1.3"}
	samlNameAttrs = []string{"displayname", "name", "cn",
		"http://schemas.microsoft.com/identity/claims/displayname", "urn:oid:2.16.840.1.113730.3.1.241", "urn:oid:2.5.4.3"}
	samlGivenAttrs = []string{"givenname", "firstname", "given_name",
		"http://schemas.xmlsoap.org/ws/2005/05/identity/claims/givenname", "urn:oid:2.5.4.42"}
	samlSurnameAttrs = []string{"surname", "sn", "lastname", "family_name",
		"http://schemas.xmlsoap.org/ws/2005/05/identity/claims/surname", "urn:oid:2.5.4.4"}
	samlGroupAttrs = []string{"groups", "group", "memberof", "role", "roles",
		"http://schemas.microsoft.com/ws/2008/06/identity/claims/groups",
		"http://schemas.microsoft.com/ws/2008/06/identity/claims/role", "urn:oid:1.3.6.1.4.1.5923.1.5.1.1"}
)

func (a *SAMLAssertion) first(configured string, defaults []string) string {
	if configured != "" {
		defaults = []string{configured}
	}
	for _, k := range defaults {
		if v := a.Attributes[strings.ToLower(k)]; len(v) > 0 {
			return v[0]
		}
	}
	return ""
}

func (a *SAMLAssertion) all(configured string, defaults []string) []string {
	if configured != "" {
		defaults = []string{configured}
	}
	var out []string
	for _, k := range defaults {
		out = append(out, a.Attributes[strings.ToLower(k)]...)
	}
	return out
}

// Identity maps a verified assertion to an Identity, applying the domain,
// role and MFA policy (the same rules as OIDC).
func (s *SAML) Identity(a *SAMLAssertion) (*Identity, error) {
	email := strings.ToLower(strings.TrimSpace(a.first(s.cfg.EmailAttribute, samlEmailAttrs)))
	if email == "" && (a.NameIDFormat == samlNameIDEmail || s.cfg.EmailAttribute == "") && strings.Contains(a.NameID, "@") {
		email = strings.ToLower(a.NameID)
	}
	at := strings.LastIndexByte(email, '@')
	if at <= 0 || at == len(email)-1 || len(email) > 320 || strings.ContainsAny(email, " <>\"(),;:\\\r\n\t") {
		return nil, errors.New("saml: identity provider did not send a usable e-mail address")
	}
	if len(s.cfg.AllowedDomains) > 0 && !containsFold(s.cfg.AllowedDomains, email[at+1:]) {
		return nil, fmt.Errorf("saml: domain %q is not allowed", email[at+1:])
	}
	name := a.first(s.cfg.NameAttribute, samlNameAttrs)
	if name == "" {
		name = strings.TrimSpace(a.first("", samlGivenAttrs) + " " + a.first("", samlSurnameAttrs))
	}
	subject := a.NameID
	if a.NameIDFormat == samlNameIDTrans {
		subject = "email:" + email
	}
	key := "saml|" + a.Issuer + "|" + subject
	if len(key) > 300 {
		sum := sha256.Sum256([]byte(a.Issuer + "|" + subject))
		key = "saml|sha256:" + hex.EncodeToString(sum[:])
	}
	id := &Identity{Subject: key, Email: email, Name: name, Role: s.cfg.DefaultRole}
	rank := map[string]int{RoleAnalyst: 1, RolePresenter: 2, RoleAdmin: 3}
	best := 0
	for _, g := range a.all(s.cfg.GroupsAttribute, samlGroupAttrs) {
		if r, ok := s.cfg.RoleMapping[g]; ok && rank[r] > best {
			best, id.Role = rank[r], r
		}
	}
	if id.Role == "" {
		return nil, errors.New("saml: user has no role mapping and no default role is configured")
	}
	id.MFA = a.AuthnContext != "" && containsStr(s.cfg.MFAAuthnContexts, a.AuthnContext)
	return id, nil
}

func containsFold(list []string, v string) bool {
	for _, x := range list {
		if strings.EqualFold(x, v) {
			return true
		}
	}
	return false
}
