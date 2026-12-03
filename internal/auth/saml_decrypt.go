package auth

import (
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rsa"
	_ "crypto/sha1" // OAEP digests (key transport only, never signatures)
	_ "crypto/sha256"
	_ "crypto/sha512"
	"encoding/base64"

	"github.com/beevik/etree"
)

// XML Encryption identifiers.
const (
	xencNS        = "http://www.w3.org/2001/04/xmlenc#"
	xenc11NS      = "http://www.w3.org/2009/xmlenc11#"
	xencAES128CBC = xencNS + "aes128-cbc"
	xencAES256CBC = xencNS + "aes256-cbc"
	xencAES128GCM = xenc11NS + "aes128-gcm"
	xencAES256GCM = xenc11NS + "aes256-gcm"
	xencRSAOAEP   = xencNS + "rsa-oaep-mgf1p"
	xenc11RSAOAEP = xenc11NS + "rsa-oaep"
)

var xencDigests = map[string]crypto.Hash{
	"":                                       crypto.SHA1, // OAEP default
	"http://www.w3.org/2000/09/xmldsig#sha1": crypto.SHA1,
	"http://www.w3.org/2001/04/xmlenc#sha256": crypto.SHA256,
	"http://www.w3.org/2001/04/xmlenc#sha512": crypto.SHA512,
}

var xencMGFs = map[string]crypto.Hash{
	"":                      crypto.SHA1,
	xenc11NS + "mgf1sha1":   crypto.SHA1,
	xenc11NS + "mgf1sha256": crypto.SHA256,
	xenc11NS + "mgf1sha512": crypto.SHA512,
}

func encErr(format string, a ...any) error { return samlErr("encrypted", format, a...) }

// decryptAssertion decrypts an EncryptedAssertion with the SP key. Key
// transport must be RSA-OAEP (RSA PKCS#1 v1.5 is refused); content
// encryption AES-GCM, or AES-CBC only when the enclosing response carried
// a verified signature (CBC without integrity allows padding oracles).
func (s *SAML) decryptAssertion(ea *etree.Element, outerSigned bool) (*etree.Element, error) {
	if s.spKey == nil {
		return nil, encErr("encrypted assertion received but no sp_key_file is configured")
	}
	eds := children(ea, xencNS, "EncryptedData")
	if len(eds) != 1 {
		return nil, encErr("expected one EncryptedData")
	}
	ed := eds[0]
	ems := children(ed, xencNS, "EncryptionMethod")
	if len(ems) != 1 {
		return nil, encErr("missing EncryptionMethod")
	}
	var keyLen int
	gcm := false
	switch attr(ems[0], "Algorithm") {
	case xencAES128GCM:
		keyLen, gcm = 16, true
	case xencAES256GCM:
		keyLen, gcm = 32, true
	case xencAES128CBC:
		keyLen = 16
	case xencAES256CBC:
		keyLen = 32
	default:
		return nil, encErr("content encryption %q not supported", attr(ems[0], "Algorithm"))
	}
	if !gcm && !outerSigned {
		return nil, encErr("AES-CBC encrypted assertions are only accepted inside a signed response")
	}
	var eks []*etree.Element
	for _, ki := range children(ed, samlNSDSig, "KeyInfo") {
		eks = append(eks, children(ki, xencNS, "EncryptedKey")...)
	}
	eks = append(eks, children(ea, xencNS, "EncryptedKey")...)
	if len(eks) != 1 {
		return nil, encErr("expected one EncryptedKey")
	}
	key, err := s.decryptKey(eks[0])
	if err != nil || len(key) != keyLen {
		return nil, encErr("cannot decrypt the content key")
	}
	ct, err := cipherValue(ed)
	if err != nil {
		return nil, err
	}
	block, _ := aes.NewCipher(key)
	var plain []byte
	if gcm {
		aead, _ := cipher.NewGCM(block)
		if len(ct) < aead.NonceSize()+aead.Overhead() {
			return nil, encErr("ciphertext too short")
		}
		if plain, err = aead.Open(nil, ct[:aead.NonceSize()], ct[aead.NonceSize():], nil); err != nil {
			return nil, encErr("cannot decrypt the assertion")
		}
	} else {
		bs := block.BlockSize()
		if len(ct) < 2*bs || len(ct)%bs != 0 {
			return nil, encErr("cannot decrypt the assertion")
		}
		plain = make([]byte, len(ct)-bs)
		cipher.NewCBCDecrypter(block, ct[:bs]).CryptBlocks(plain, ct[bs:])
		pad := int(plain[len(plain)-1])
		if pad < 1 || pad > bs {
			return nil, encErr("cannot decrypt the assertion")
		}
		plain = plain[:len(plain)-pad]
	}
	doc, err := parseXML(plain)
	if err != nil {
		return nil, encErr("decrypted assertion: %v", err)
	}
	a := doc.Root()
	if !isEl(a, samlNSAssertion, "Assertion") {
		return nil, encErr("decrypted content is not an assertion")
	}
	if err := uniqueIDs(a); err != nil {
		return nil, err
	}
	return a, nil
}

func (s *SAML) decryptKey(ek *etree.Element) ([]byte, error) {
	ems := children(ek, xencNS, "EncryptionMethod")
	if len(ems) != 1 {
		return nil, encErr("missing key EncryptionMethod")
	}
	em := ems[0]
	alg := attr(em, "Algorithm")
	if alg != xencRSAOAEP && alg != xenc11RSAOAEP {
		return nil, encErr("key transport %q not supported", alg)
	}
	digest := ""
	for _, d := range children(em, samlNSDSig, "DigestMethod") {
		digest = attr(d, "Algorithm")
	}
	mgf := ""
	if alg == xenc11RSAOAEP {
		for _, m := range children(em, xenc11NS, "MGF") {
			mgf = attr(m, "Algorithm")
		}
	}
	h, ok := xencDigests[digest]
	mh, ok2 := xencMGFs[mgf]
	if !ok || !ok2 {
		return nil, encErr("unsupported OAEP parameters")
	}
	var label []byte
	for _, p := range children(em, xencNS, "OAEPparams") {
		l, err := base64.StdEncoding.DecodeString(stripSpace(p.Text()))
		if err != nil {
			return nil, encErr("bad OAEPparams")
		}
		label = l
	}
	ct, err := cipherValue(ek)
	if err != nil {
		return nil, err
	}
	return s.spKey.Decrypt(nil, ct, &rsa.OAEPOptions{Hash: h, MGFHash: mh, Label: label})
}

func cipherValue(el *etree.Element) ([]byte, error) {
	cds := children(el, xencNS, "CipherData")
	if len(cds) != 1 {
		return nil, encErr("missing CipherData")
	}
	cvs := children(cds[0], xencNS, "CipherValue")
	if len(cvs) != 1 {
		return nil, encErr("missing CipherValue")
	}
	b, err := base64.StdEncoding.DecodeString(stripSpace(cvs[0].Text()))
	if err != nil {
		return nil, encErr("bad CipherValue")
	}
	return b, nil
}
