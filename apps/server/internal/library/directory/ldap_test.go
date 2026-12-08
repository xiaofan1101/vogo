package directory

import (
	"context"
	"crypto/tls"
	"encoding/pem"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	ber "github.com/go-asn1-ber/asn1-ber"
	"github.com/go-ldap/ldap/v3"
)

// uniformDirectoryAccount 测试目录里的一个账号：DN、稳定标识、密码和启用状态。
type uniformDirectoryAccount struct {
	uid, dn, id, password, status string
}

const (
	uniformReaderDN       = "cn=reader,dc=example"
	uniformReaderPassword = "reader-password"
	uniformGroupBase      = "ou=groups,dc=example"
	uniformStaffGroup     = "cn=staff,ou=groups,dc=example"
)

var uniformAccounts = []uniformDirectoryAccount{
	{uid: "alice", dn: "uid=alice,ou=team,dc=example", id: "stable-alice", password: "alice-pass", status: "active"},
	{uid: "bob", dn: "uid=bob,ou=team,dc=example", id: "stable-bob", password: "bob-pass", status: "disabled"},
	{uid: "carol", dn: "uid=carol,ou=other,dc=example", id: "stable-carol", password: "carol-pass", status: "active"},
}

// uniformStaffMembers staff 组的成员；carol 不在组内，按组准入时不准入。
var uniformStaffMembers = []string{"uid=alice,ou=team,dc=example", "uid=bob,ou=team,dc=example"}

// uniformOUs 部门树：alice、bob 在 team 部门，carol 在 other 部门。
var uniformOUs = map[string]string{"ou=team,dc=example": "dept-team", "ou=other,dc=example": "dept-other"}

// ldapCallRecorder 记录测试目录收到的连接、Bind 和查询（按类别），用来比较不同登录路径对目录的调用；
// dns 与 calls 一一对应，Bind 记下绑定的 DN，其他调用为空。
type ldapCallRecorder struct {
	mu    sync.Mutex
	calls []string
	dns   []string
}

func (r *ldapCallRecorder) record(call, dn string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, call)
	r.dns = append(r.dns, dn)
}

func (r *ldapCallRecorder) take() ([]string, []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	calls, dns := r.calls, r.dns
	r.calls, r.dns = nil, nil
	return calls, dns
}

// 匿名请求不能靠响应或对目录的调用（连接、Bind、查询次数）区分“用户名不存在”“密码错误”“账号停用或不准入”；
// 部门树只在密码校验通过后读取（准入规则引用部门时，校验密码前两条路径都读一次）。
func TestLDAPLoginFailurePathsMakeTheSameDirectoryCalls(t *testing.T) {
	cases := []struct {
		name           string
		allowedGroups  []string
		preBindDeptRun bool
	}{
		{name: "group admission", allowedGroups: []string{uniformStaffGroup}},
		{name: "department admission", allowedGroups: []string{"dept:dept-team"}, preBindDeptRun: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			recorder := &ldapCallRecorder{}
			p := newUniformLDAPProvider(t, recorder, tc.allowedGroups)
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()

			failures := []struct{ label, username, password string }{
				{"unknown username", "ghost", "whatever"},
				{"wrong password", "alice", "wrong-password"},
				{"disabled account with its password", "bob", "bob-pass"},
				{"account outside the admission scope with its password", "carol", "carol-pass"},
			}
			var reference []string
			var referenceErr error
			for _, attempt := range failures {
				_, err := p.Authenticate(ctx, attempt.username, attempt.password)
				calls, dns := recorder.take()
				if !errors.Is(err, ErrCredentials) {
					t.Fatalf("%s: expected the credential error, got %v", attempt.label, err)
				}
				if referenceErr != nil && err.Error() != referenceErr.Error() {
					t.Fatalf("%s: failure message %q differs from %q", attempt.label, err.Error(), referenceErr.Error())
				}
				if reference != nil && !slices.Equal(calls, reference) {
					t.Fatalf("%s: directory calls differ from the unknown-username path:\n got  %v\n want %v", attempt.label, calls, reference)
				}
				if slices.Contains(calls, "search:dept") != tc.preBindDeptRun {
					t.Fatalf("%s: department tree read before the password check = %v, want %v (calls %v)", attempt.label, !tc.preBindDeptRun, tc.preBindDeptRun, calls)
				}
				for _, account := range uniformAccounts {
					if account.uid == attempt.username && account.uid != "alice" && slices.Contains(dns, account.dn) {
						t.Fatalf("%s: the password was bound against a non-admitted account's DN %q", attempt.label, account.dn)
					}
				}
				reference, referenceErr = calls, err
			}

			u, err := p.Authenticate(ctx, "alice", "alice-pass")
			calls, dns := recorder.take()
			if err != nil || u.ID != "stable-alice" || !slices.Contains(u.DepartmentIDs, "dept-team") {
				t.Fatalf("admitted login failed: user=%+v err=%v", u, err)
			}
			userBind := slices.Index(dns, uniformAccounts[0].dn)
			if userBind < 0 {
				t.Fatalf("the admitted login never bound the user's DN: %v", calls)
			}
			deptReads := 0
			for i, call := range calls {
				if call != "search:dept" {
					continue
				}
				deptReads++
				if i < userBind && !tc.preBindDeptRun {
					t.Fatalf("the department tree was read before the password bind: %v", calls)
				}
			}
			if want := map[bool]int{false: 1, true: 2}[tc.preBindDeptRun]; deptReads != want {
				t.Fatalf("department tree read %d times on the admitted login, want %d: %v", deptReads, want, calls)
			}
		})
	}
}

func newUniformLDAPProvider(t *testing.T, recorder *ldapCallRecorder, allowedGroups []string) *ldapProvider {
	t.Helper()
	certificate := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: certificate.TLS.Certificates, MinVersion: tls.VersionTLS12})
	if err != nil {
		t.Fatal(err)
	}
	ca := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificate.Certificate().Raw}))
	certificate.Close()
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			recorder.record("connect", "")
			go serveUniformDirectory(conn, recorder)
		}
	}()
	t.Setenv("VOGO_IDENTITY_LDAP_ALLOWED_ADDRS", listener.Addr().String())
	cfg := Config{Kind: "ldap", LDAPURL: "ldaps://" + listener.Addr().String(), Flavor: "openldap", CAPEM: ca, BindDN: uniformReaderDN, Secret: uniformReaderPassword,
		UserBase: "dc=example", UserFilter: "(uid={username})", DeptBase: "dc=example", GroupBase: uniformGroupBase, IDAttr: "entryUUID", LoginAttr: "uid", NameAttr: "cn",
		DisabledAttr: "employeeStatus", DisabledValue: "disabled", AllowedGroups: allowedGroups}
	cfg.Organization = &OrganizationConfig{Mode: "independent", Mappings: []OrganizationMapping{}}
	return newLDAP(cfg)
}

// serveUniformDirectory 一个只读的 LDAP 协议测试目录：校验 Bind 密码，按查询范围和过滤器返回账号、组和部门条目。
func serveUniformDirectory(conn net.Conn, recorder *ldapCallRecorder) {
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
		entry := func(dn string, attrs map[string]string) {
			list := ber.NewSequence("")
			for key, value := range attrs {
				a := ber.NewSequence("")
				a.AppendChild(ldapString(key))
				set := ber.Encode(ber.ClassUniversal, ber.TypeConstructed, ber.TagSet, nil, "")
				set.AppendChild(ldapString(value))
				a.AppendChild(set)
				list.AppendChild(a)
			}
			respond(4, ldapString(dn), list)
		}
		switch request.Tag {
		case 0: // BindRequest
			if len(request.Children) < 3 {
				return
			}
			dn, password := request.Children[1].Data.String(), request.Children[2].Data.String()
			recorder.record("bind", dn)
			code := int64(49)
			if dn == uniformReaderDN && password == uniformReaderPassword {
				code = 0
			}
			for _, account := range uniformAccounts {
				if dn == account.dn && password == account.password {
					code = 0
				}
			}
			result(1, code)
		case 3: // SearchRequest
			if len(request.Children) < 7 {
				return
			}
			base := request.Children[0].Data.String()
			filter, err := ldap.DecompileFilter(request.Children[6])
			if err != nil {
				return
			}
			switch {
			case request.Children[1].Value == int64(0):
				recorder.record("search:base", "")
				for _, account := range uniformAccounts {
					if account.dn == base {
						entry(account.dn, map[string]string{"entryUUID": account.id})
					}
				}
			case base == uniformGroupBase:
				recorder.record("search:group", "")
				for _, member := range uniformStaffMembers {
					if strings.Contains(filter, "(member="+member+")") {
						entry(uniformStaffGroup, map[string]string{"entryUUID": "group-staff"})
					}
				}
			case filter == "(objectClass=organizationalUnit)":
				recorder.record("search:dept", "")
				for dn, ou := range uniformOUs {
					entry(dn, map[string]string{"entryUUID": ou, "ou": ou})
				}
			default:
				recorder.record("search:user", "")
				for _, account := range uniformAccounts {
					if filter == "(uid="+account.uid+")" || filter == "(entryUUID="+account.id+")" {
						entry(account.dn, map[string]string{"entryUUID": account.id, "uid": account.uid, "cn": account.uid, "employeeStatus": account.status})
					}
				}
			}
			result(5, 0)
		default:
			return
		}
	}
}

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
