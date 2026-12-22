// Package ldapfixture 为目录登录和同步测试提供真正的本地 LDAPS 监听、Bind 和 Search。
package ldapfixture

import (
	"crypto/tls"
	"encoding/pem"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	ber "github.com/go-asn1-ber/asn1-ber"
)

const Group = "cn=employees,dc=example"

type Server struct {
	Address  string
	CA       string
	Replaced atomic.Bool
}

func Start(t testing.TB) *Server {
	t.Helper()
	certificate := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: certificate.TLS.Certificates, MinVersion: tls.VersionTLS12})
	if err != nil {
		t.Fatal(err)
	}
	ca := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificate.Certificate().Raw}))
	certificate.Close()
	t.Cleanup(func() { listener.Close() })
	srv := &Server{Address: listener.Addr().String(), CA: ca}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go serveLDAPFixture(conn, &srv.Replaced)
		}
	}()
	return srv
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
			for key, value := range map[string]string{"entryUUID": stable, "uid": "alice", "cn": "Alice", "employeeStatus": "active", "memberOf": Group} {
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
