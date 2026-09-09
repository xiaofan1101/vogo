package directory

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"encoding/xml"
	"errors"
	"io"
	"math/big"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/crewjam/saml"
)

const SAMLACSPath = "/api/v1/admin/auth/identity/saml/acs"
const MaxSAMLResponse = 384 * 1024

type SAMLConfig struct {
	SSOURL       string `json:"ssoUrl"`
	ACSURL       string `json:"acsUrl"`
	IDPCert      string `json:"idpCert"`
	Certificate  string `json:"certificate"`
	NameIDFormat string `json:"nameIdFormat"`
}

// Generate the SP signing key on first save; it uses the existing encrypted Secret field.
func PrepareSAML(c *Config) error {
	if c.Kind != "saml" || c.Federation == nil {
		return nil
	}
	if c.Secret != "" {
		return nil
	}
	if c.Federation.SAML.Certificate != "" {
		return errors.New("SP 证书需要对应私钥")
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return ErrUnavailable
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return ErrUnavailable
	}
	now := time.Now()
	template := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: "Vogo SAML SP"},
		NotBefore: now.Add(-time.Minute), NotAfter: now.AddDate(3, 0, 0), KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return ErrUnavailable
	}
	c.Secret = string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}))
	c.Federation.SAML.Certificate = string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	return nil
}

func (c Config) validateSAML() error {
	f := c.Federation
	if c.IssuerURL == "" || len(c.IssuerURL) > 1024 || strings.TrimSpace(c.IssuerURL) != c.IssuerURL {
		return errors.New("请填写 IdP Entity ID")
	}
	if _, err := secureURL(f.SAML.SSOURL); err != nil {
		return errors.New("IdP SSO 地址必须使用 HTTPS")
	}
	u, err := url.Parse(f.SAML.ACSURL)
	callback, _ := url.Parse(c.RedirectURL)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != SAMLACSPath ||
		(u.Scheme != "https" && !(u.Scheme == "http" && callback.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1"))) {
		return errors.New("请填写本站的 SAML ACS 接收地址")
	}
	if !slices.Contains([]string{"", "persistent", "unspecified", "emailAddress"}, f.SAML.NameIDFormat) {
		return errors.New("不支持的 NameID 格式")
	}
	for _, field := range []string{f.Fields.Subject, f.Fields.Username, f.Fields.Name, f.Fields.Email, f.Fields.Phone, f.Fields.Groups, f.Fields.Active} {
		if len(field) > 512 {
			return errors.New("SAML 属性名称过长")
		}
	}
	if f.Fields.Active != "" && f.Fields.ActiveValue == "" {
		return errors.New("请填写启用状态对应值")
	}
	_, err = c.samlProvider()
	return err
}

func validRSACert(cert *x509.Certificate) bool {
	key, ok := cert.PublicKey.(*rsa.PublicKey)
	return ok && key.N.BitLen() >= 2048 && !time.Now().Before(cert.NotBefore) && time.Now().Before(cert.NotAfter)
}

func (c Config) samlProvider() (*saml.ServiceProvider, error) {
	f := c.Federation.SAML
	pair, err := tls.X509KeyPair([]byte(f.Certificate), []byte(c.Secret))
	if err != nil || len(pair.Certificate) == 0 {
		return nil, errors.New("SP 证书和私钥不匹配")
	}
	cert, err := x509.ParseCertificate(pair.Certificate[0])
	key, ok := pair.PrivateKey.(*rsa.PrivateKey)
	if err != nil || !ok || !validRSACert(cert) {
		return nil, errors.New("SP 需要有效的 RSA 2048 位以上证书")
	}
	if len(f.IDPCert) > 65536 {
		return nil, errors.New("IdP 证书过大")
	}
	data := []byte(strings.TrimSpace(f.IDPCert))
	descriptor := saml.IDPSSODescriptor{SSODescriptor: saml.SSODescriptor{RoleDescriptor: saml.RoleDescriptor{ProtocolSupportEnumeration: "urn:oasis:names:tc:SAML:2.0:protocol"}}}
	for count := 0; len(bytes.TrimSpace(data)) > 0; count++ {
		block, rest := pem.Decode(data)
		if block == nil || block.Type != "CERTIFICATE" || count >= 4 {
			return nil, errors.New("IdP 证书必须是 PEM 格式，最多四张")
		}
		data = rest
		idpCert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return nil, errors.New("IdP 证书无效")
		}
		if !validRSACert(idpCert) {
			continue
		}
		descriptor.KeyDescriptors = append(descriptor.KeyDescriptors, saml.KeyDescriptor{Use: "signing", KeyInfo: saml.KeyInfo{X509Data: saml.X509Data{X509Certificates: []saml.X509Certificate{{Data: base64.StdEncoding.EncodeToString(block.Bytes)}}}}})
	}
	if len(descriptor.KeyDescriptors) == 0 {
		return nil, errors.New("至少需要一张当前有效的 RSA IdP 签名证书")
	}
	descriptor.SingleSignOnServices = []saml.Endpoint{{Binding: saml.HTTPRedirectBinding, Location: f.SSOURL}}
	acs, _ := url.Parse(f.ACSURL)
	format := saml.PersistentNameIDFormat
	if f.NameIDFormat == "unspecified" {
		format = saml.UnspecifiedNameIDFormat
	}
	if f.NameIDFormat == "emailAddress" {
		format = saml.EmailAddressNameIDFormat
	}
	return &saml.ServiceProvider{EntityID: c.AppID, Key: key, Certificate: cert, AcsURL: *acs,
		IDPMetadata:       &saml.EntityDescriptor{EntityID: c.IssuerURL, IDPSSODescriptors: []saml.IDPSSODescriptor{descriptor}},
		AuthnNameIDFormat: format, SignatureMethod: "http://www.w3.org/2001/04/xmldsig-more#rsa-sha256",
		ValidateAudienceRestriction: func(a *saml.Assertion) error {
			if a.Conditions == nil || len(a.Conditions.AudienceRestrictions) == 0 {
				return ErrCredentials
			}
			for _, restriction := range a.Conditions.AudienceRestrictions {
				if restriction.Audience.Value != c.AppID {
					return ErrCredentials
				}
			}
			return nil
		}}, nil
}

func (c Config) samlAuthorization(state, browser string) (string, error) {
	if v, _ := FlowSecrets(state, browser); v == "" {
		return "", ErrCredentials
	}
	sp, err := c.samlProvider()
	if err != nil {
		return "", err
	}
	req, err := sp.MakeAuthenticationRequest(c.Federation.SAML.SSOURL, saml.HTTPRedirectBinding, saml.HTTPPostBinding)
	if err != nil {
		return "", ErrUnavailable
	}
	req.ID = "_" + state
	target, err := req.Redirect(state, sp)
	if err != nil {
		return "", ErrUnavailable
	}
	return target.String(), nil
}

func SAMLMetadata(c Config) (string, error) {
	if c.Kind != "saml" || c.Validate() != nil {
		return "", ErrCredentials
	}
	sp, err := c.samlProvider()
	if err != nil {
		return "", err
	}
	m := sp.Metadata()
	// No SLO endpoint is advertised until cross-application logout is implemented.
	for i := range m.SPSSODescriptors {
		m.SPSSODescriptors[i].SingleLogoutServices = nil
	}
	data, err := xml.MarshalIndent(m, "", "  ")
	return xml.Header + string(data), err
}

// Bound XML parsing before the library's round-trip and signature validation.
func boundedSAMLXML(raw []byte) error {
	if len(raw) == 0 || len(raw) > 256*1024 {
		return ErrCredentials
	}
	dec := xml.NewDecoder(bytes.NewReader(raw))
	depth, tokens, assertions := 0, 0, 0
	ids := map[string]bool{}
	for {
		token, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return ErrCredentials
		}
		tokens++
		if tokens > 20000 {
			return ErrCredentials
		}
		switch el := token.(type) {
		case xml.Directive:
			return ErrCredentials
		case xml.StartElement:
			depth++
			if depth > 64 {
				return ErrCredentials
			}
			if depth == 1 && (el.Name.Local != "Response" || el.Name.Space != "urn:oasis:names:tc:SAML:2.0:protocol") {
				return ErrCredentials
			}
			if el.Name.Space == "urn:oasis:names:tc:SAML:2.0:assertion" && (el.Name.Local == "Assertion" || el.Name.Local == "EncryptedAssertion") {
				assertions++
			}
			for _, attr := range el.Attr {
				if attr.Name.Local == "ID" {
					if attr.Value == "" || ids[attr.Value] {
						return ErrCredentials
					}
					ids[attr.Value] = true
				}
				if el.Name.Space == "http://www.w3.org/2000/09/xmldsig#" && attr.Name.Local == "Algorithm" &&
					(el.Name.Local == "SignatureMethod" || el.Name.Local == "DigestMethod") && !strongSAMLAlgorithm(attr.Value) {
					return ErrCredentials
				}
			}
		case xml.EndElement:
			depth--
		}
	}
	if depth != 0 || assertions != 1 {
		return ErrCredentials
	}
	return nil
}

func strongSAMLAlgorithm(alg string) bool {
	return slices.Contains([]string{"http://www.w3.org/2001/04/xmldsig-more#rsa-sha256", "http://www.w3.org/2001/04/xmldsig-more#rsa-sha384", "http://www.w3.org/2001/04/xmldsig-more#rsa-sha512",
		"http://www.w3.org/2001/04/xmlenc#sha256", "http://www.w3.org/2001/04/xmldsig-more#sha384", "http://www.w3.org/2001/04/xmlenc#sha512"}, alg)
}

func VerifySAML(c Config, response, state string) (user User, validUntil time.Time, err error) {
	// The upstream parser assumes several optional XML nodes exist. Malformed signed
	// input must fail closed instead of escaping the authentication boundary as a panic.
	defer func() {
		if recover() != nil {
			user, validUntil, err = User{}, time.Time{}, ErrCredentials
		}
	}()
	if c.Kind != "saml" || c.Federation == nil || len(response) > MaxSAMLResponse || len(state) != 64 {
		return user, validUntil, ErrCredentials
	}
	raw, err := base64.StdEncoding.DecodeString(response)
	if err != nil || boundedSAMLXML(raw) != nil {
		return user, validUntil, ErrCredentials
	}
	var envelope struct {
		Version      string    `xml:"Version,attr"`
		Destination  string    `xml:"Destination,attr"`
		IssueInstant time.Time `xml:"IssueInstant,attr"`
	}
	if xml.Unmarshal(raw, &envelope) != nil || envelope.Version != "2.0" || envelope.Destination != c.Federation.SAML.ACSURL || envelope.IssueInstant.After(time.Now().Add(30*time.Second)) {
		return user, validUntil, ErrCredentials
	}
	sp, err := c.samlProvider()
	if err != nil {
		return user, validUntil, ErrCredentials
	}
	a, err := sp.ParseXMLResponse(raw, []string{"_" + state}, sp.AcsURL)
	if err != nil || a == nil || a.Subject == nil || a.Conditions == nil || a.Version != "2.0" || a.ID == "" ||
		len(a.Subject.SubjectConfirmations) == 0 || len(a.AuthnStatements) == 0 {
		return user, validUntil, ErrCredentials
	}
	if a.Signature != nil {
		// Encrypted assertions only become visible after decryption and validation.
		for _, el := range a.Signature.FindElements(".//*") {
			if (el.Tag == "SignatureMethod" || el.Tag == "DigestMethod") && !strongSAMLAlgorithm(el.SelectAttrValue("Algorithm", "")) {
				return user, validUntil, ErrCredentials
			}
		}
	}
	now := time.Now()
	if a.IssueInstant.After(now.Add(30*time.Second)) || !a.Conditions.NotOnOrAfter.After(now) ||
		a.Conditions.NotBefore.After(now.Add(30*time.Second)) {
		return user, validUntil, ErrCredentials
	}
	validUntil = a.Conditions.NotOnOrAfter
	for _, conf := range a.Subject.SubjectConfirmations {
		d := conf.SubjectConfirmationData
		if conf.Method != "urn:oasis:names:tc:SAML:2.0:cm:bearer" || d == nil ||
			d.InResponseTo != "_"+state || d.Recipient != sp.AcsURL.String() || !d.NotOnOrAfter.After(now) {
			return user, validUntil, ErrCredentials
		}
		if d.NotOnOrAfter.Before(validUntil) {
			validUntil = d.NotOnOrAfter
		}
	}
	claims := object{}
	fields := c.Federation.Fields
	wanted := []string{fields.Subject, fields.Username, fields.Name, fields.Email, fields.Phone, fields.Groups, fields.Active}
	for _, statement := range a.AttributeStatements {
		for _, attr := range statement.Attributes {
			if attr.Name == "" || !slices.Contains(wanted, attr.Name) {
				continue
			}
			if _, exists := claims[attr.Name]; exists {
				return user, validUntil, ErrCredentials
			}
			values := []any{}
			for _, value := range attr.Values {
				values = append(values, value.Value)
			}
			if attr.Name == c.Federation.Fields.Groups {
				claims[attr.Name] = values
			} else if len(values) == 1 {
				claims[attr.Name] = values[0]
			} else {
				return user, validUntil, ErrCredentials
			}
		}
	}
	subject := ""
	if c.Federation.Fields.Subject == "" {
		if a.Subject.NameID == nil || a.Subject.NameID.Format == string(saml.TransientNameIDFormat) {
			return user, validUntil, ErrCredentials
		}
		if a.Subject.NameID.NameQualifier != "" && a.Subject.NameID.NameQualifier != c.IssuerURL ||
			a.Subject.NameID.SPNameQualifier != "" && a.Subject.NameID.SPNameQualifier != c.AppID {
			return user, validUntil, ErrCredentials
		}
		subject = a.Subject.NameID.Value
	}
	user, err = mappedUser(c, claims, subject, func(m object, key string) (any, bool) { v, ok := m[key]; return v, ok })
	if err != nil {
		return User{}, validUntil, ErrCredentials
	}
	for _, statement := range a.AuthnStatements {
		if !statement.SessionNotOnOrAfter.IsZero() {
			if !statement.SessionNotOnOrAfter.After(now) {
				return User{}, validUntil, ErrCredentials
			}
			if user.SessionNotOnOrAfter == 0 || statement.SessionNotOnOrAfter.Unix() < user.SessionNotOnOrAfter {
				user.SessionNotOnOrAfter = statement.SessionNotOnOrAfter.Unix()
			}
		}
	}
	return user, validUntil, nil
}
