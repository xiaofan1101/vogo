package directory

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-ldap/ldap/v3"

	"vogo/internal/library/inputerror"
)

type ldapProvider struct{ cfg Config }

func newLDAP(c Config) *ldapProvider { return &ldapProvider{cfg: c} }

func (p *ldapProvider) connect(ctx context.Context) (*ldap.Conn, error) {
	u, _ := url.Parse(p.cfg.LDAPURL)
	port := u.Port()
	if port == "" {
		port = "636"
		if u.Scheme == "ldap" {
			port = "389"
		}
	}
	address := net.JoinHostPort(u.Hostname(), port)
	allowed := false
	for _, entry := range strings.Split(os.Getenv("VOGO_IDENTITY_LDAP_ALLOWED_ADDRS"), ",") {
		if strings.EqualFold(strings.TrimSpace(entry), address) {
			allowed = true
		}
	}
	if !allowed {
		return nil, inputerror.Invalid("directory.ldap_address_not_allowed")
	}
	roots, err := x509.SystemCertPool()
	if err != nil {
		roots = x509.NewCertPool()
	}
	if p.cfg.CAPEM != "" && !roots.AppendCertsFromPEM([]byte(p.cfg.CAPEM)) {
		return nil, inputerror.Invalid("directory.ldap_ca_invalid")
	}
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12, ServerName: u.Hostname(), RootCAs: roots}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, u.Hostname())
	if err != nil || len(ips) == 0 {
		return nil, ErrUnavailable
	}
	// Pin this connection to the validated host's resolution; no referrals or URL redirects.
	raw, err := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "tcp", net.JoinHostPort(ips[0].IP.String(), port))
	if err != nil {
		return nil, ErrUnavailable
	}
	if u.Scheme == "ldaps" {
		secured := tls.Client(raw, tlsConfig)
		handshakeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		if err = secured.HandshakeContext(handshakeCtx); err != nil {
			raw.Close()
			return nil, ErrUnavailable
		}
		raw = secured
	}
	conn := ldap.NewConn(raw, u.Scheme == "ldaps")
	conn.Start()
	conn.SetTimeout(5 * time.Second)
	if u.Scheme == "ldap" {
		if err = conn.StartTLS(tlsConfig); err != nil {
			conn.Close()
			return nil, ErrUnavailable
		}
	}
	return conn, nil
}

func (p *ldapProvider) reader(ctx context.Context) (*ldap.Conn, error) {
	c, err := p.connect(ctx)
	if err != nil {
		return nil, err
	}
	if err = c.Bind(p.cfg.BindDN, p.cfg.Secret); err != nil {
		c.Close()
		return nil, ErrUnavailable
	}
	return c, nil
}

func searchLDAP(ctx context.Context, c *ldap.Conn, base, filter string, attrs []string, maximum int) ([]*ldap.Entry, error) {
	if _, err := ldap.CompileFilter(filter); err != nil {
		return nil, inputerror.Invalid("directory.ldap_filter_invalid")
	}
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	paging := ldap.NewControlPaging(200)
	var entries []*ldap.Entry
	seen := map[string]bool{}
	for {
		if ctx.Err() != nil {
			return nil, ErrUnavailable
		}
		req := ldap.NewSearchRequest(base, ldap.ScopeWholeSubtree, ldap.NeverDerefAliases, maximum+1, 10, false, filter, attrs, []ldap.Control{paging})
		result, err := c.Search(req)
		if err != nil {
			return nil, ErrIncomplete
		}
		if len(result.Referrals) > 0 {
			return nil, ErrIncomplete
		}
		entries = append(entries, result.Entries...)
		if len(entries) > maximum {
			return nil, ErrIncomplete
		}
		control := ldap.FindControl(result.Controls, ldap.ControlTypePaging)
		if control == nil {
			if len(result.Entries) >= 200 {
				return nil, ErrIncomplete
			}
			break
		}
		cookie := control.(*ldap.ControlPaging).Cookie
		if len(cookie) == 0 {
			break
		}
		key := string(cookie)
		if seen[key] {
			return nil, ErrIncomplete
		}
		seen[key] = true
		paging.SetCookie(cookie)
	}
	return entries, nil
}

func (p *ldapProvider) attrs() []string {
	var attrs []string
	seen := map[string]bool{}
	for _, attr := range []string{p.cfg.IDAttr, p.cfg.LoginAttr, p.cfg.NameAttr, p.cfg.EmailAttr, p.cfg.PhoneAttr, "memberOf", "userAccountControl", "accountExpires", p.cfg.DisabledAttr, p.cfg.DepartmentAttribute} {
		if attr != "" && !seen[attr] {
			attrs = append(attrs, attr)
			seen[attr] = true
		}
	}
	return attrs
}
func ldapID(e *ldap.Entry, attr string) string {
	if strings.EqualFold(attr, "objectGUID") {
		if len(e.GetRawAttributeValue(attr)) != 16 {
			return ""
		}
		return hex.EncodeToString(e.GetRawAttributeValue(attr))
	}
	return e.GetAttributeValue(attr)
}
func (p *ldapProvider) entryUser(ctx context.Context, c *ldap.Conn, e *ldap.Entry) (User, error) {
	u := User{DepartmentValues: e.GetAttributeValues(p.cfg.DepartmentAttribute), ID: ldapID(e, p.cfg.IDAttr), Username: e.GetAttributeValue(p.cfg.LoginAttr), Name: e.GetAttributeValue(p.cfg.NameAttr), Email: e.GetAttributeValue(p.cfg.EmailAttr), Phone: e.GetAttributeValue(p.cfg.PhoneAttr), DN: e.DN, Active: true, Groups: e.GetAttributeValues("memberOf")}
	u.ProfileFields = map[string]bool{}
	for field, attr := range map[string]string{"name": p.cfg.NameAttr, "email": p.cfg.EmailAttr, "phone": p.cfg.PhoneAttr} {
		for _, item := range e.Attributes {
			if attr != "" && strings.EqualFold(item.Name, attr) {
				u.ProfileFields[field] = true
			}
		}
	}
	if u.ID == "" || u.Username == "" {
		return User{}, ErrIncomplete
	}
	if p.cfg.Flavor == "ad" {
		flags, err := strconv.ParseInt(e.GetAttributeValue("userAccountControl"), 10, 64)
		if err != nil {
			return User{}, ErrIncomplete
		}
		u.Active = flags&2 == 0
		expires := e.GetAttributeValue("accountExpires")
		if expires != "" && expires != "0" && expires != "9223372036854775807" {
			v, err := strconv.ParseInt(expires, 10, 64)
			if err != nil {
				return User{}, ErrIncomplete
			}
			u.Active = u.Active && time.Now().Before(time.Unix(v/10000000-11644473600, 0))
		}
	} else {
		value := e.GetAttributeValue(p.cfg.DisabledAttr)
		// Missing/hidden status cannot establish that an account is still active.
		if value == "" {
			return User{}, ErrIncomplete
		}
		u.Active = value != p.cfg.DisabledValue
		if p.cfg.DisabledValue == "" {
			return User{}, ErrIncomplete
		}
	}
	groups, err := p.groupDNs(ctx, c, e.DN, u.Username)
	if err != nil {
		return User{}, err
	}
	u.Groups = append(u.Groups, groups...)
	return u, u.Validate()
}

// groupDNs 在组查询范围内查找以 dn 或 username 为成员的组；没有配置组查询范围时不查询。
func (p *ldapProvider) groupDNs(ctx context.Context, c *ldap.Conn, dn, username string) ([]string, error) {
	if p.cfg.GroupBase == "" {
		return nil, nil
	}
	groups, err := searchLDAP(ctx, c, p.cfg.GroupBase, "(|(member="+ldap.EscapeFilter(dn)+")(uniqueMember="+ldap.EscapeFilter(dn)+")(memberUid="+ldap.EscapeFilter(username)+"))", []string{p.cfg.IDAttr}, 2000)
	if err != nil {
		return nil, err
	}
	dns := make([]string, 0, len(groups))
	for _, g := range groups {
		dns = append(dns, g.DN)
	}
	return dns, nil
}

func (p *ldapProvider) departments(ctx context.Context, c *ldap.Conn) ([]Department, map[string]string, error) {
	mapping := map[string]string{}
	var result []Department
	if p.cfg.DeptBase == "" {
		return result, mapping, nil
	}
	entries, err := searchLDAP(ctx, c, p.cfg.DeptBase, "(objectClass=organizationalUnit)", []string{p.cfg.IDAttr, "ou", "name"}, MaxObjects)
	if err != nil {
		return nil, nil, err
	}
	for _, e := range entries {
		id := ldapID(e, p.cfg.IDAttr)
		if id == "" {
			return nil, nil, ErrIncomplete
		}
		dn, err := ldap.ParseDN(e.DN)
		if err != nil {
			return nil, nil, ErrIncomplete
		}
		mapping[strings.ToLower(dn.String())] = id
	}
	for _, e := range entries {
		dn, _ := ldap.ParseDN(e.DN)
		parent := nearestDept(dn, mapping, true)
		name := e.GetAttributeValue("ou")
		if name == "" {
			name = e.GetAttributeValue("name")
		}
		result = append(result, Department{ID: ldapID(e, p.cfg.IDAttr), ParentID: parent, Name: name})
	}
	return result, mapping, nil
}

func nearestDept(dn *ldap.DN, mapping map[string]string, skip bool) string {
	start := 0
	if skip {
		start = 1
	}
	for i := start; i < len(dn.RDNs); i++ {
		parent := (&ldap.DN{RDNs: dn.RDNs[i:]}).String()
		if id := mapping[strings.ToLower(parent)]; id != "" {
			return id
		}
	}
	return ""
}
func assignLDAPDepartment(u *User, mapping map[string]string) {
	dn, err := ldap.ParseDN(u.DN)
	if err == nil {
		if id := nearestDept(dn, mapping, true); id != "" {
			u.DepartmentIDs = []string{id}
		}
	}
}

func (p *ldapProvider) Snapshot(ctx context.Context) (Snapshot, error) {
	c, err := p.reader(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	defer c.Close()
	depts, mapping, err := p.departments(ctx, c)
	if err != nil {
		return Snapshot{}, err
	}
	filter := p.cfg.UserQuery
	if filter == "" {
		filter = "(objectClass=inetOrgPerson)"
		if p.cfg.Flavor == "ad" {
			filter = "(&(objectCategory=person)(objectClass=user))"
		}
	}
	entries, err := searchLDAP(ctx, c, p.cfg.UserBase, filter, p.attrs(), MaxObjects-len(depts))
	if err != nil {
		return Snapshot{}, err
	}
	out := Snapshot{Departments: depts}
	for _, e := range entries {
		u, err := p.entryUser(ctx, c, e)
		if err != nil {
			return Snapshot{}, err
		}
		p.assignDepartment(&u, mapping)
		out.Users = append(out.Users, u)
	}
	return out, out.Validate()
}

func (p *ldapProvider) find(ctx context.Context, filter string) (User, error) {
	c, err := p.reader(ctx)
	if err != nil {
		return User{}, err
	}
	defer c.Close()
	entries, err := searchLDAP(ctx, c, p.cfg.UserBase, filter, p.attrs(), 2)
	if err != nil {
		return User{}, err
	}
	if len(entries) != 1 {
		return User{}, ErrCredentials
	}
	u, err := p.entryUser(ctx, c, entries[0])
	if err != nil {
		return User{}, err
	}
	_, mapping, err := p.departments(ctx, c)
	if err != nil {
		return User{}, err
	}
	p.assignDepartment(&u, mapping)
	return u, nil
}
func (p *ldapProvider) User(ctx context.Context, id string) (User, error) {
	value := ldap.EscapeFilter(id)
	if strings.EqualFold(p.cfg.IDAttr, "objectGUID") {
		raw, err := hex.DecodeString(id)
		if err != nil || len(raw) != 16 {
			return User{}, ErrCredentials
		}
		value = ""
		for _, b := range raw {
			value += fmt.Sprintf("\\%02x", b)
		}
	}
	return p.find(ctx, "("+p.cfg.IDAttr+"="+value+")")
}
func (p *ldapProvider) Authenticate(ctx context.Context, username, password string) (User, error) {
	return p.AuthenticateWithGate(ctx, username, password, nil)
}

// ldapPlaceholderName 登录时用户名查不到唯一条目、或条目停用、不在准入范围时，用它拼出的占位 DN 照常做一次密码 Bind，
// 结果一律按凭据错误处理。这样“账号不存在或不准入”和“密码错误”两条失败路径对目录发起同样的连接、Bind 和查询，
// 响应和耗时都不能用来枚举目录账号；也不会对不准入的真实账号做密码 Bind（不暴露这类账号的密码对错，不累加目录侧的锁定计数）。
// 占位 DN 放在配置的用户查询范围下，目录按查找真实账号的同一路径处理；名字取真实目录不会使用的固定值，即使碰巧存在也不会登录成功。
const ldapPlaceholderName = "vogo-login-placeholder-not-an-account"

func (p *ldapProvider) placeholderDN() string {
	if p.cfg.UserBase == "" {
		return "cn=" + ldapPlaceholderName
	}
	return "cn=" + ldapPlaceholderName + "," + p.cfg.UserBase
}

// admissionUsesDepartments 准入范围含 dept: 部门规则时，判断准入需要部门归属，校验密码之前就得读部门树。
func (p *ldapProvider) admissionUsesDepartments() bool {
	return slices.ContainsFunc(p.cfg.AllowedGroups, func(group string) bool { return strings.HasPrefix(group, "dept:") })
}

// loginEntry 校验密码之前按用户名查找条目，只读判断准入需要的数据：条目属性和所属组；准入规则引用部门时再读部门树。
// 找不到唯一条目时照样用占位 DN 做同样的组查询和部门读取，两条路径对目录的调用相同。found 为 false 时返回的 User 为空。
func (p *ldapProvider) loginEntry(ctx context.Context, filter string) (User, bool, error) {
	c, err := p.reader(ctx)
	if err != nil {
		return User{}, false, err
	}
	defer c.Close()
	entries, err := searchLDAP(ctx, c, p.cfg.UserBase, filter, p.attrs(), 2)
	if err != nil {
		return User{}, false, err
	}
	found := len(entries) == 1
	var u User
	if found {
		u, err = p.entryUser(ctx, c, entries[0])
	} else {
		_, err = p.groupDNs(ctx, c, p.placeholderDN(), ldapPlaceholderName)
	}
	if err != nil {
		return User{}, false, err
	}
	if p.admissionUsesDepartments() {
		_, mapping, err := p.departments(ctx, c)
		if err != nil {
			return User{}, false, err
		}
		if found {
			p.assignDepartment(&u, mapping)
		}
	}
	return u, found, nil
}

// AuthenticateWithGate 按用户名找到唯一条目后、Bind 校验密码之前调用 gate（条目带稳定标识）；gate 返回错误时不再 Bind。
// 账号不存在、停用或不在准入范围时改用占位 DN Bind（见 ldapPlaceholderName），失败响应和对目录的调用与密码错误一致；
// 部门树等登录结果需要的数据在密码校验通过后按稳定标识重读时才读取。
func (p *ldapProvider) AuthenticateWithGate(ctx context.Context, username, password string, gate PasswordGate) (User, error) {
	if username == "" || password == "" {
		return User{}, ErrCredentials
	}
	u, found, err := p.loginEntry(ctx, strings.Replace(p.cfg.UserFilter, "{username}", ldap.EscapeFilter(username), 1))
	if err != nil {
		return User{}, err
	}
	if found && gate != nil {
		if err := gate(u); err != nil {
			return User{}, err
		}
	}
	admitted := found && u.Eligible(p.cfg)
	bindDN := p.placeholderDN()
	if admitted {
		bindDN = u.DN
	}
	c, err := p.connect(ctx)
	if err != nil {
		return User{}, err
	}
	defer c.Close()
	if err = c.Bind(bindDN, password); err != nil || !admitted {
		return User{}, ErrCredentials
	}
	// Confirm the successfully bound DN still identifies the searched object. A
	// concurrent rename followed by DN reuse must not authenticate a replacement's
	// password against the original stable ID.
	bound, err := c.Search(ldap.NewSearchRequest(u.DN, ldap.ScopeBaseObject, ldap.NeverDerefAliases, 2, 5, false, "(objectClass=*)", []string{p.cfg.IDAttr}, nil))
	if err != nil || len(bound.Entries) != 1 || ldapID(bound.Entries[0], p.cfg.IDAttr) != u.ID {
		return User{}, ErrCredentials
	}
	// Re-read current admission, account state and department placement by immutable identity.
	current, err := p.User(ctx, u.ID)
	if err != nil || !current.Eligible(p.cfg) {
		return User{}, ErrCredentials
	}
	return current, nil
}
func (p *ldapProvider) Exchange(context.Context, string) (User, error) {
	return User{}, errors.New("LDAP 使用企业账号密码登录")
}

func (p *ldapProvider) assignDepartment(u *User, mapping map[string]string) {
	if p.cfg.DepartmentAttribute == "" {
		assignLDAPDepartment(u, mapping)
		return
	}
	visible := map[string]bool{}
	for _, id := range mapping {
		visible[id] = true
	}
	AssignDepartmentAttribute(u, p.cfg, visible)
}
