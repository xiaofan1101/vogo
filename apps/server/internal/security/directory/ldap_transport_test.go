package directory

import (
	"context"
	"crypto/tls"
	"encoding/pem"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	ber "github.com/go-asn1-ber/asn1-ber"
)

// Exercise real TLS and LDAP Bind/Search messages against an isolated protocol fixture.
// This is not a claim of acceptance against a customer's AD/OpenLDAP configuration.
func TestLDAPSLoginTrustPasswordAndStableIdentity(t *testing.T) {
	certificate := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: certificate.TLS.Certificates, MinVersion: tls.VersionTLS12})
	if err != nil {
		t.Fatal(err)
	}
	ca := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificate.Certificate().Raw}))
	certificate.Close()
	t.Cleanup(func() { listener.Close() })
	var replaced atomic.Bool
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go serveLDAPFixture(conn, &replaced)
		}
	}()
	t.Setenv("VOGO_IDENTITY_LDAP_ALLOWED_ADDRS", listener.Addr().String())
	cfg := Config{Kind: "ldap", LDAPURL: "ldaps://" + listener.Addr().String(), Flavor: "openldap", CAPEM: ca, BindDN: "cn=reader,dc=example", Secret: "reader-password", UserBase: "dc=example", UserFilter: "(uid={username})", IDAttr: "entryUUID", LoginAttr: "uid", NameAttr: "cn", DisabledAttr: "employeeStatus", DisabledValue: "disabled"}
	cfg.Organization = &OrganizationConfig{Mode: "independent", Mappings: []OrganizationMapping{}}
	p := newLDAP(cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	u, err := p.Authenticate(ctx, "alice", "correct-password")
	if err != nil || u.ID != "stable-id" {
		t.Fatalf("TLS directory login failed: %v", err)
	}
	if _, err = p.Authenticate(ctx, "alice", "wrong-password"); err == nil {
		t.Fatal("invalid user password accepted")
	}
	// 调用方在校验密码之前拿到条目的稳定标识；被拦下时即使密码正确也不登录。
	blocked := errors.New("blocked before bind")
	seen := ""
	if _, err = AuthenticatePassword(ctx, p, "alice", "correct-password", func(entry User) error {
		seen = entry.ID
		return blocked
	}); !errors.Is(err, blocked) || seen != "stable-id" {
		t.Fatalf("the password gate must see the stable identity and stop the login before bind, got err=%v id=%q", err, seen)
	}
	if u, err = AuthenticatePassword(ctx, p, "alice", "correct-password", func(User) error { return nil }); err != nil || u.ID != "stable-id" {
		t.Fatalf("a passing gate must not change the login result, got %v", err)
	}
	replaced.Store(true)
	if _, err = p.Authenticate(ctx, "alice", "correct-password"); err == nil {
		t.Fatal("DN reuse authenticated the previous stable identity")
	}
	p.cfg.CAPEM = ""
	if _, err = p.Authenticate(ctx, "alice", "correct-password"); err == nil {
		t.Fatal("untrusted TLS certificate accepted")
	}
	p.cfg.CAPEM = ca
	t.Setenv("VOGO_IDENTITY_LDAP_ALLOWED_ADDRS", "")
	if _, err = p.Authenticate(ctx, "alice", "correct-password"); err == nil {
		t.Fatal("deployment address allowlist bypassed")
	}
}

func serveLDAPFixture(conn net.Conn, replaced *atomic.Bool) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
	for {
		packet, err := ber.ReadPacket(conn)
		if err != nil || len(packet.Children) < 2 {
			return
		}
		id := packet.Children[0].Value.(int64)
		request := packet.Children[1]
		respond := func(tag ber.Tag, children ...*ber.Packet) {
			message := ber.NewSequence("")
			message.AppendChild(ber.NewInteger(ber.ClassUniversal, ber.TypePrimitive, ber.TagInteger, id, ""))
			op := ber.Encode(ber.ClassApplication, ber.TypeConstructed, tag, nil, "")
			for _, child := range children {
				op.AppendChild(child)
			}
			message.AppendChild(op)
			_, _ = conn.Write(message.Bytes())
		}
		result := func(tag ber.Tag, code int64) {
			respond(tag, ber.NewInteger(ber.ClassUniversal, ber.TypePrimitive, ber.TagEnumerated, code, ""), ldapString(""), ldapString(""))
		}
		switch request.Tag {
		case 0: // BindRequest
			if len(request.Children) < 3 {
				return
			}
			dn := request.Children[1].Data.String()
			password := request.Children[2].Data.String()
			if dn == "cn=reader,dc=example" && password == "reader-password" || dn == "uid=alice,dc=example" && password == "correct-password" {
				result(1, 0)
			} else {
				result(1, 49)
			}
		case 3: // SearchRequest
			stable := "stable-id"
			if len(request.Children) > 1 && request.Children[1].Value == int64(0) && replaced.Load() {
				stable = "replacement-id"
			}
			attrs := ber.NewSequence("")
			for key, value := range map[string]string{"entryUUID": stable, "uid": "alice", "cn": "Alice", "employeeStatus": "active"} {
				a := ber.NewSequence("")
				a.AppendChild(ldapString(key))
				set := ber.Encode(ber.ClassUniversal, ber.TypeConstructed, ber.TagSet, nil, "")
				set.AppendChild(ldapString(value))
				a.AppendChild(set)
				attrs.AppendChild(a)
			}
			respond(4, ldapString("uid=alice,dc=example"), attrs)
			result(5, 0)
		default:
			return
		}
	}
}
func ldapString(value string) *ber.Packet {
	return ber.NewString(ber.ClassUniversal, ber.TypePrimitive, ber.TagOctetString, value, "")
}
