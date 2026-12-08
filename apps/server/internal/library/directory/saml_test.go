package directory

import (
	"bytes"
	"compress/flate"
	"crypto/tls"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"github.com/beevik/etree"
	dsig "github.com/russellhaering/goxmldsig"
	"io"
	"net/url"
	"strings"
	"testing"
	"time"
)

func samlTestConfig(t *testing.T) Config {
	t.Helper()
	c := Config{Kind: "saml", AppID: "urn:vogo:test", IssuerURL: "https://id.example/saml", RedirectURL: "https://app.example/admin/auth/identity-callback", Federation: &FederationConfig{SAML: SAMLConfig{SSOURL: "https://id.example/sso", ACSURL: "https://app.example" + SAMLACSPath}, Fields: ClaimMapping{Username: "username", Groups: "groups"}}}
	if err := PrepareSAML(&c); err != nil {
		t.Fatal(err)
	}
	c.Federation.SAML.IDPCert = c.Federation.SAML.Certificate
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	return c
}

func signedSAMLFixture(t *testing.T, c Config, state string, change func(*etree.Element), afterSign func(*etree.Element)) string {
	t.Helper()
	now := time.Now().UTC()
	before := now.Add(-time.Minute).Format(time.RFC3339Nano)
	after := now.Add(3 * time.Minute).Format(time.RFC3339Nano)
	issued := now.Format(time.RFC3339Nano)
	raw := fmt.Sprintf(`<saml:Assertion xmlns:saml="urn:oasis:names:tc:SAML:2.0:assertion" ID="_assertion" Version="2.0" IssueInstant="%s"><saml:Issuer>%s</saml:Issuer><saml:Subject><saml:NameID Format="urn:oasis:names:tc:SAML:2.0:nameid-format:persistent">subject</saml:NameID><saml:SubjectConfirmation Method="urn:oasis:names:tc:SAML:2.0:cm:bearer"><saml:SubjectConfirmationData InResponseTo="_%s" Recipient="%s" NotOnOrAfter="%s"/></saml:SubjectConfirmation></saml:Subject><saml:Conditions NotBefore="%s" NotOnOrAfter="%s"><saml:AudienceRestriction><saml:Audience>%s</saml:Audience></saml:AudienceRestriction></saml:Conditions><saml:AuthnStatement AuthnInstant="%s" SessionIndex="session" SessionNotOnOrAfter="%s"><saml:AuthnContext><saml:AuthnContextClassRef>urn:oasis:names:tc:SAML:2.0:ac:classes:PasswordProtectedTransport</saml:AuthnContextClassRef></saml:AuthnContext></saml:AuthnStatement><saml:AttributeStatement><saml:Attribute Name="username"><saml:AttributeValue>alice</saml:AttributeValue></saml:Attribute><saml:Attribute Name="groups"><saml:AttributeValue>employees</saml:AttributeValue><saml:AttributeValue>engineering</saml:AttributeValue></saml:Attribute><saml:Attribute Name="ignored"><saml:AttributeValue>one</saml:AttributeValue><saml:AttributeValue>two</saml:AttributeValue></saml:Attribute></saml:AttributeStatement></saml:Assertion>`, issued, c.IssuerURL, state, c.Federation.SAML.ACSURL, after, before, after, c.AppID, issued, after)
	doc := etree.NewDocument()
	if err := doc.ReadFromString(raw); err != nil {
		t.Fatal(err)
	}
	assertion := doc.Root()
	if change != nil {
		change(assertion)
	}
	pair, err := tls.X509KeyPair([]byte(c.Federation.SAML.Certificate), []byte(c.Secret))
	if err != nil {
		t.Fatal(err)
	}
	signer := dsig.NewDefaultSigningContext(dsig.TLSCertKeyStore(pair))
	signer.IdAttribute = "ID"
	signer.Canonicalizer = dsig.MakeC14N10ExclusiveCanonicalizerWithPrefixList("")
	signed, err := signer.SignEnveloped(assertion)
	if err != nil {
		t.Fatal(err)
	}
	if afterSign != nil {
		// Reparse the wire representation before tampering; the signing helper's
		// appended signature retains a different etree parent pointer.
		wire := etree.NewDocument()
		wire.SetRoot(signed)
		data, _ := wire.WriteToBytes()
		wire = etree.NewDocument()
		if err := wire.ReadFromBytes(data); err != nil {
			t.Fatal(err)
		}
		signed = wire.Root()
		afterSign(signed)
	}
	response := etree.NewDocument()
	if err = response.ReadFromString(fmt.Sprintf(`<samlp:Response xmlns:samlp="urn:oasis:names:tc:SAML:2.0:protocol" ID="_response" Version="2.0" IssueInstant="%s" InResponseTo="_%s" Destination="%s"><saml:Issuer xmlns:saml="urn:oasis:names:tc:SAML:2.0:assertion">%s</saml:Issuer><samlp:Status><samlp:StatusCode Value="urn:oasis:names:tc:SAML:2.0:status:Success"/></samlp:Status></samlp:Response>`, issued, state, c.Federation.SAML.ACSURL, c.IssuerURL)); err != nil {
		t.Fatal(err)
	}
	response.Root().AddChild(signed)
	data, err := response.WriteToBytes()
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(data)
}

func TestSAMLSPRequestAndMetadata(t *testing.T) {
	c := samlTestConfig(t)
	state, browser := strings.Repeat("a", 64), strings.Repeat("b", 64)
	target, err := c.samlAuthorization(state, browser)
	if err != nil {
		t.Fatal(err)
	}
	parsed, _ := url.Parse(target)
	q := parsed.Query()
	if q.Get("RelayState") != state || q.Get("Signature") == "" || !strings.HasSuffix(q.Get("SigAlg"), "rsa-sha256") {
		t.Fatal("AuthnRequest is not signed or correlated")
	}
	compressed, _ := base64.StdEncoding.DecodeString(q.Get("SAMLRequest"))
	reader := flate.NewReader(bytes.NewReader(compressed))
	defer reader.Close()
	raw, _ := io.ReadAll(reader)
	var request struct {
		ID      string `xml:"ID,attr"`
		ACS     string `xml:"AssertionConsumerServiceURL,attr"`
		Binding string `xml:"ProtocolBinding,attr"`
	}
	if xml.Unmarshal(raw, &request) != nil || request.ID != "_"+state || request.ACS != c.Federation.SAML.ACSURL || !strings.HasSuffix(request.Binding, "HTTP-POST") {
		t.Fatal("incorrect SAML request")
	}
	meta, err := SAMLMetadata(c)
	if err != nil || !strings.Contains(meta, c.AppID) || !strings.Contains(meta, c.Federation.SAML.ACSURL) || strings.Contains(meta, "PRIVATE KEY") || strings.Contains(meta, "SingleLogoutService") {
		t.Fatalf("incorrect SP metadata: %v", err)
	}
}

func TestSAMLSignedAssertionValidation(t *testing.T) {
	c := samlTestConfig(t)
	state := strings.Repeat("a", 64)
	cases := map[string]func(*etree.Element){
		"valid":    nil,
		"issuer":   func(a *etree.Element) { a.FindElement("./Issuer").SetText("other") },
		"audience": func(a *etree.Element) { a.FindElement("./Conditions/AudienceRestriction/Audience").SetText("other") },
		"missing-audience": func(a *etree.Element) {
			a.FindElement("./Conditions").RemoveChild(a.FindElement("./Conditions/AudienceRestriction"))
		},
		"request": func(a *etree.Element) {
			a.FindElement("./Subject/SubjectConfirmation/SubjectConfirmationData").CreateAttr("InResponseTo", "_other")
		},
		"recipient": func(a *etree.Element) {
			a.FindElement("./Subject/SubjectConfirmation/SubjectConfirmationData").CreateAttr("Recipient", "https://other.example/acs")
		},
		"expiry": func(a *etree.Element) {
			a.FindElement("./Conditions").CreateAttr("NotOnOrAfter", time.Now().Add(-time.Second).UTC().Format(time.RFC3339Nano))
		},
		"future": func(a *etree.Element) {
			a.FindElement("./Conditions").CreateAttr("NotBefore", time.Now().Add(time.Hour).UTC().Format(time.RFC3339Nano))
		},
		"transient": func(a *etree.Element) {
			a.FindElement("./Subject/NameID").CreateAttr("Format", "urn:oasis:names:tc:SAML:2.0:nameid-format:transient")
		},
		"qualifier":          func(a *etree.Element) { a.FindElement("./Subject/NameID").CreateAttr("SPNameQualifier", "another-sp") },
		"missing-subject":    func(a *etree.Element) { a.RemoveChild(a.FindElement("./Subject")) },
		"missing-conditions": func(a *etree.Element) { a.RemoveChild(a.FindElement("./Conditions")) },
		"missing-confirmation-data": func(a *etree.Element) {
			n := a.FindElement("./Subject/SubjectConfirmation")
			n.RemoveChild(n.FindElement("./SubjectConfirmationData"))
		},
		"missing-authn": func(a *etree.Element) { a.RemoveChild(a.FindElement("./AuthnStatement")) },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			response := signedSAMLFixture(t, c, state, change, nil)
			user, until, err := VerifySAML(c, response, state)
			if name == "valid" {
				if err != nil || user.ID != "subject" || user.Username != "alice" || !user.InGroup("employees") || !until.After(time.Now()) || user.SessionNotOnOrAfter == 0 {
					t.Fatalf("valid assertion failed: %v", err)
				}
			} else if err == nil {
				t.Fatal("invalid assertion accepted")
			}
		})
	}
	for i, change := range []func(*etree.Element){
		func(a *etree.Element) { a.FindElement("./Subject/NameID").SetText("attacker") },
		func(a *etree.Element) {
			sig := a.FindElement("./Signature")
			if sig == nil {
				t.Fatal("fixture signature not found")
			}
			a.RemoveChild(sig)
			if a.FindElement("./Signature") != nil {
				t.Fatal("fixture signature not removed")
			}
		},
		func(a *etree.Element) { a.AddChild(a.Copy()) },
	} {
		response := signedSAMLFixture(t, c, state, nil, change)
		if _, _, err := VerifySAML(c, response, state); err == nil {
			t.Fatalf("tampered/wrapped/unsigned assertion accepted: case %d", i)
		}
	}
}

func TestSAMLRejectsUnboundedAndDirectiveXML(t *testing.T) {
	for _, raw := range []string{"", `<!DOCTYPE x [<!ENTITY x SYSTEM "file:///etc/passwd">]><x/>`, strings.Repeat("a", 256*1024+1), `<Response xmlns="urn:oasis:names:tc:SAML:2.0:protocol"><Assertion xmlns="urn:oasis:names:tc:SAML:2.0:assertion" ID="x"/><Assertion xmlns="urn:oasis:names:tc:SAML:2.0:assertion" ID="x"/></Response>`} {
		if boundedSAMLXML([]byte(raw)) == nil {
			t.Fatal("malformed XML accepted")
		}
	}
}
