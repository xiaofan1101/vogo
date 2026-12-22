package directory

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/go-ldap/ldap/v3"
)

type mockTransport func(*http.Request) (*http.Response, error)

func (f mockTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func providerMock(t *testing.T, kind string, handler func(*http.Request) string) *cloudProvider {
	t.Helper()
	p := newCloud(Config{Kind: kind, AppID: "app", Secret: "test-secret", CorpID: "corp", RedirectURL: "https://example.com/admin/auth/identity-callback"})
	p.client.Transport = mockTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Scheme != "https" {
			t.Fatal("provider used insecure HTTP")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(handler(r))), Header: http.Header{}}, nil
	})
	return p
}

func TestCloudAuthorizationBindsStateAndApp(t *testing.T) {
	for kind, host := range map[string]string{"feishu": "accounts.feishu.cn", "lark": "accounts.larksuite.com", "dingtalk": "login.dingtalk.com", "wecom": "open.work.weixin.qq.com"} {
		c := Config{Kind: kind, AppID: "app", CorpID: "corp", AgentID: "42", RedirectURL: "https://example.com/admin/auth/identity-callback"}
		location, err := c.AuthorizationURL("state+&test")
		if err != nil {
			t.Fatal(err)
		}
		u, err := url.Parse(location)
		if err != nil || u.Host != host || u.Query().Get("state") != "state+&test" || u.Query().Get("redirect_uri") != c.RedirectURL {
			t.Fatalf("bad authorization URL for %s", kind)
		}
		if kind == "feishu" || kind == "lark" {
			if u.Query().Get("client_id") != "app" || u.Query().Get("response_type") != "code" {
				t.Fatal("OAuth v2 parameters missing")
			}
		}
	}
}

func TestCloudOAuthRechecksEnterpriseDirectory(t *testing.T) {
	for _, kind := range []string{"feishu", "lark", "wecom", "dingtalk"} {
		t.Run(kind, func(t *testing.T) {
			checked := false
			p := providerMock(t, kind, func(r *http.Request) string {
				switch r.URL.Path {
				case "/open-apis/authen/v2/oauth/token":
					var body map[string]string
					_ = json.NewDecoder(r.Body).Decode(&body)
					if body["code"] != "single-code" || body["redirect_uri"] == "" {
						t.Fatal("code/callback missing")
					}
					return `{"code":0,"access_token":"user-token"}`
				case "/open-apis/authen/v1/user_info":
					return `{"code":0,"data":{"open_id":"stable"}}`
				case "/open-apis/auth/v3/tenant_access_token/internal":
					return `{"code":0,"tenant_access_token":"app-token"}`
				case "/open-apis/contact/v3/users/stable":
					checked = true
					if r.Header.Get("Authorization") != "Bearer app-token" {
						t.Fatal("global profile used as enterprise authorization")
					}
					return `{"code":0,"data":{"user":{"open_id":"stable","user_id":"login","name":"Employee","status":{"is_activated":true,"is_resigned":false,"is_frozen":false},"department_ids":["team"]}}}`
				case "/cgi-bin/gettoken":
					return `{"errcode":0,"access_token":"app-token"}`
				case "/cgi-bin/auth/getuserinfo":
					return `{"errcode":0,"UserId":"stable"}`
				case "/cgi-bin/user/get":
					checked = true
					return `{"errcode":0,"userid":"stable","name":"Employee","status":1,"department":[1]}`
				case "/v1.0/oauth2/userAccessToken":
					return `{"accessToken":"user-token"}`
				case "/v1.0/contact/users/me":
					return `{"unionId":"union"}`
				case "/v1.0/oauth2/accessToken":
					return `{"accessToken":"app-token"}`
				case "/topapi/user/getbyunionid":
					return `{"errcode":0,"result":{"userid":"stable"}}`
				case "/topapi/v2/user/get":
					checked = true
					return `{"errcode":0,"result":{"userid":"stable","name":"Employee","active":true,"dept_id_list":[1]}}`
				default:
					t.Fatalf("unexpected provider call %s", r.URL.Path)
					return ""
				}
			})
			u, err := p.Exchange(context.Background(), "single-code")
			if err != nil || u.ID != "stable" || !u.Active || !checked {
				t.Fatalf("enterprise verification failed: %v", err)
			}
		})
	}
}

func TestCloudIncompletePaginationAndRedactedErrors(t *testing.T) {
	for _, payload := range []string{`{"data":{"items":null}}`, `{"data":{"items":[] ,"has_more":true,"page_token":"repeated"}}`, `{"data":{}}`} {
		p := providerMock(t, "lark", func(*http.Request) string { return payload })
		p.token = "app-token"
		_, err := p.larkList(context.Background(), "/contact/v3/users/find_by_department", url.Values{})
		if !errors.Is(err, ErrIncomplete) {
			t.Fatalf("incomplete pagination accepted: %v", err)
		}
	}
	p := providerMock(t, "wecom", func(*http.Request) string { return `{"errcode":401,"errmsg":"test-secret"}` })
	_, err := p.User(context.Background(), "stable")
	if err == nil || strings.Contains(err.Error(), "test-secret") {
		t.Fatal("upstream error leaked")
	}
}

func TestDirectoryStatusMustBeReadable(t *testing.T) {
	for _, kind := range []string{"feishu", "lark", "wecom", "dingtalk"} {
		if validCloudStatus(kind, object{}) {
			t.Fatalf("%s accepted absent status", kind)
		}
	}
	p := newLDAP(Config{Flavor: "openldap", IDAttr: "entryUUID", LoginAttr: "uid", DisabledAttr: "employeeStatus", DisabledValue: "disabled"})
	e := ldap.NewEntry("uid=user,dc=example", map[string][]string{"entryUUID": {"stable"}, "uid": {"user"}})
	if _, err := p.entryUser(context.Background(), nil, e); !errors.Is(err, ErrIncomplete) {
		t.Fatal("hidden LDAP status accepted")
	}
	e.Attributes = append(e.Attributes, &ldap.EntryAttribute{Name: "employeeStatus", Values: []string{"active"}})
	if u, err := p.entryUser(context.Background(), nil, e); err != nil || !u.Active {
		t.Fatal("readable active account rejected")
	}
	if _, err := p.Authenticate(context.Background(), "user", ""); err == nil {
		t.Fatal("empty password bind accepted")
	}
}

func TestCloudOrganizationSnapshots(t *testing.T) {
	for _, kind := range []string{"feishu", "lark", "wecom", "dingtalk"} {
		t.Run(kind, func(t *testing.T) {
			p := providerMock(t, kind, func(r *http.Request) string {
				switch r.URL.Path {
				case "/open-apis/auth/v3/tenant_access_token/internal":
					return `{"code":0,"tenant_access_token":"app-token"}`
				case "/open-apis/contact/v3/departments/0/children":
					return `{"code":0,"data":{"items":[{"open_department_id":"team","parent_department_id":"0","name":"研发部"}],"has_more":false}}`
				case "/open-apis/contact/v3/users/find_by_department":
					if r.URL.Query().Get("department_id") == "0" {
						return `{"code":0,"data":{"items":[],"has_more":false}}`
					}
					return `{"code":0,"data":{"items":[{"open_id":"employee","name":"员工","department_ids":["team","invisible"],"status":{"is_activated":true,"is_resigned":false,"is_frozen":false}}],"has_more":false}}`
				case "/cgi-bin/gettoken":
					return `{"errcode":0,"access_token":"app-token"}`
				case "/cgi-bin/department/list":
					return `{"errcode":0,"department":[{"id":1,"parentid":0,"name":"总部"},{"id":2,"parentid":1,"name":"研发部"}]}`
				case "/cgi-bin/user/list":
					if r.URL.Query().Get("department_id") == "1" {
						return `{"errcode":0,"userlist":[]}`
					}
					return `{"errcode":0,"userlist":[{"userid":"employee","name":"员工","department":[2],"status":1}]}`
				case "/v1.0/oauth2/accessToken":
					return `{"accessToken":"app-token"}`
				case "/topapi/v2/department/get":
					return `{"errcode":0,"result":{"dept_id":1,"name":"总部"}}`
				case "/topapi/v2/department/listsub":
					var body map[string]any
					_ = json.NewDecoder(r.Body).Decode(&body)
					if body["dept_id"] == "1" {
						return `{"errcode":0,"result":[{"dept_id":2,"parent_id":1,"name":"研发部"}]}`
					}
					return `{"errcode":0,"result":[]}`
				case "/topapi/v2/user/list":
					var body map[string]any
					_ = json.NewDecoder(r.Body).Decode(&body)
					if body["dept_id"] == "1" {
						return `{"errcode":0,"result":{"list":[],"has_more":false}}`
					}
					return `{"errcode":0,"result":{"list":[{"userid":"employee","name":"员工","dept_id_list":[2],"active":true}],"has_more":false}}`
				default:
					t.Fatalf("unexpected directory call: %s", r.URL.Path)
					return ""
				}
			})
			snap, err := p.Snapshot(context.Background())
			if err != nil || len(snap.Departments) != 2 || len(snap.Users) != 1 || len(snap.Users[0].DepartmentIDs) != 1 {
				t.Fatalf("organization snapshot mismatch: %+v %v", snap, err)
			}
			ordered := snap.OrderedDepartments()
			if ordered[1].ParentID != ordered[0].ID {
				t.Fatal("organization hierarchy lost")
			}
		})
	}
}
