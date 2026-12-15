package apisweep

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"math/big"
	"time"

	"github.com/beevik/etree"
	dsig "github.com/russellhaering/goxmldsig"
)

// 巡检自己当 SAML IdP：生成一张 RSA 证书配到 SAML 身份源上，用它的私钥签断言，ACS 就能按真实流程验签通过。
// 断言的写法与 internal/library/directory/saml_test.go 的签名夹具一致。
const (
	sysSAMLKeyBits       = 2048 // 服务端只接受 2048 位以上的 RSA 证书
	sysSAMLCertLifetime  = 24 * time.Hour
	sysSAMLAssertionLife = 3 * time.Minute
	sysSAMLIdPEntityID   = sysIdPBaseURL + "/saml"
	sysSAMLSubject       = "apisweep-saml-subject"
	sysSAMLGroup         = "apisweep-staff"
	sysSAMLUsernameAttr  = "username"
	sysSAMLNameAttr      = "displayName"
	sysSAMLGroupsAttr    = "groups"
)

// sysSAMLUsername 是 SAML 登录自动建号用的用户名（测试数据里没有这个用户名）。
const sysSAMLUsername = "apisweep_saml_user"

type sysSAMLIdP struct {
	certPEM string
	pair    tls.Certificate
}

// sysSAMLSP 是断言要对上的 SP 信息：Audience 是 SP 的 EntityID，Destination、Recipient 是 ACS 地址。
type sysSAMLSP struct {
	appID string
	acs   string
}

func sysNewSAMLIdP() (*sysSAMLIdP, error) {
	key, err := rsa.GenerateKey(rand.Reader, sysSAMLKeyBits)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	template := &x509.Certificate{SerialNumber: big.NewInt(now.UnixNano()), Subject: pkix.Name{CommonName: "apisweep IdP"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(sysSAMLCertLifetime), KeyUsage: x509.KeyUsageDigitalSignature}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, err
	}
	return &sysSAMLIdP{certPEM: string(certPEM), pair: pair}, nil
}

const sysSAMLAssertionXML = `<saml:Assertion xmlns:saml="urn:oasis:names:tc:SAML:2.0:assertion" ID="_assertion" Version="2.0" IssueInstant="%[1]s">` +
	`<saml:Issuer>%[2]s</saml:Issuer>` +
	`<saml:Subject><saml:NameID Format="urn:oasis:names:tc:SAML:2.0:nameid-format:persistent">%[3]s</saml:NameID>` +
	`<saml:SubjectConfirmation Method="urn:oasis:names:tc:SAML:2.0:cm:bearer">` +
	`<saml:SubjectConfirmationData InResponseTo="_%[4]s" Recipient="%[5]s" NotOnOrAfter="%[6]s"/></saml:SubjectConfirmation></saml:Subject>` +
	`<saml:Conditions NotBefore="%[7]s" NotOnOrAfter="%[6]s"><saml:AudienceRestriction><saml:Audience>%[8]s</saml:Audience>` +
	`</saml:AudienceRestriction></saml:Conditions>` +
	`<saml:AuthnStatement AuthnInstant="%[1]s" SessionIndex="apisweep" SessionNotOnOrAfter="%[6]s"><saml:AuthnContext>` +
	`<saml:AuthnContextClassRef>urn:oasis:names:tc:SAML:2.0:ac:classes:PasswordProtectedTransport</saml:AuthnContextClassRef>` +
	`</saml:AuthnContext></saml:AuthnStatement>` +
	`<saml:AttributeStatement>` +
	`<saml:Attribute Name="%[9]s"><saml:AttributeValue>%[10]s</saml:AttributeValue></saml:Attribute>` +
	`<saml:Attribute Name="%[11]s"><saml:AttributeValue>接口巡检</saml:AttributeValue></saml:Attribute>` +
	`<saml:Attribute Name="%[12]s"><saml:AttributeValue>%[13]s</saml:AttributeValue></saml:Attribute>` +
	`</saml:AttributeStatement></saml:Assertion>`

const sysSAMLResponseXML = `<samlp:Response xmlns:samlp="urn:oasis:names:tc:SAML:2.0:protocol" ID="_response" Version="2.0" ` +
	`IssueInstant="%s" InResponseTo="_%s" Destination="%s"><saml:Issuer xmlns:saml="urn:oasis:names:tc:SAML:2.0:assertion">%s</saml:Issuer>` +
	`<samlp:Status><samlp:StatusCode Value="urn:oasis:names:tc:SAML:2.0:status:Success"/></samlp:Status></samlp:Response>`

// signedResponse 生成回应 state 这次登录的 SAMLResponse（base64）：断言用 IdP 私钥签名，响应本身不签。
func (p *sysSAMLIdP) signedResponse(sp sysSAMLSP, state string) (string, error) {
	if p.certPEM == "" {
		return "", fmt.Errorf("apisweep: SAML IdP 证书未生成")
	}
	now := time.Now().UTC()
	issued := now.Format(time.RFC3339Nano)
	notBefore := now.Add(-time.Minute).Format(time.RFC3339Nano)
	notAfter := now.Add(sysSAMLAssertionLife).Format(time.RFC3339Nano)
	assertion := etree.NewDocument()
	if err := assertion.ReadFromString(fmt.Sprintf(sysSAMLAssertionXML, issued, sysSAMLIdPEntityID, sysSAMLSubject, state, sp.acs, notAfter,
		notBefore, sp.appID, sysSAMLUsernameAttr, sysSAMLUsername, sysSAMLNameAttr, sysSAMLGroupsAttr, sysSAMLGroup)); err != nil {
		return "", err
	}
	signer := dsig.NewDefaultSigningContext(dsig.TLSCertKeyStore(p.pair))
	signer.IdAttribute = "ID"
	signer.Canonicalizer = dsig.MakeC14N10ExclusiveCanonicalizerWithPrefixList("")
	signed, err := signer.SignEnveloped(assertion.Root())
	if err != nil {
		return "", err
	}
	response := etree.NewDocument()
	if err = response.ReadFromString(fmt.Sprintf(sysSAMLResponseXML, issued, state, sp.acs, sysSAMLIdPEntityID)); err != nil {
		return "", err
	}
	response.Root().AddChild(signed)
	data, err := response.WriteToBytes()
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(data), nil
}
