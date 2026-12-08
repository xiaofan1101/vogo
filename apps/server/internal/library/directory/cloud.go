package directory

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
)

type cloudProvider struct {
	cfg    Config
	client *http.Client
	token  string
}

func newCloud(c Config) *cloudProvider {
	return &cloudProvider{cfg: c, client: &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

type object map[string]any

func str(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case json.Number:
		return string(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	}
	return ""
}
func integer(v any) int { n, _ := strconv.Atoi(str(v)); return n }
func obj(v any) object {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return object{}
}
func array(v any) []any { a, _ := v.([]any); return a }
func stringsOf(v any) []string {
	out := []string{}
	for _, x := range array(v) {
		if s := str(x); s != "" {
			out = append(out, s)
		}
	}
	return out
}
func truth(v any) bool { b, _ := v.(bool); return b }

func (p *cloudProvider) call(ctx context.Context, method, target, token string, input any) (object, error) {
	var body io.Reader
	if input != nil {
		data, err := json.Marshal(input)
		if err != nil {
			return nil, ErrUnavailable
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return nil, ErrUnavailable
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		if p.cfg.Kind == "dingtalk" {
			req.Header.Set("x-acs-dingtalk-access-token", token)
		} else {
			req.Header.Set("Authorization", "Bearer "+token)
		}
	}
	res, err := p.client.Do(req)
	if err != nil {
		return nil, ErrUnavailable
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, ErrUnavailable
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 4<<20+1))
	if err != nil || len(raw) > 4<<20 {
		return nil, ErrIncomplete
	}
	var result object
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if dec.Decode(&result) != nil || result == nil {
		return nil, ErrIncomplete
	}
	// Never return upstream error strings: they may contain tokens, app secrets or private profile data.
	if n, ok := result["errcode"]; ok && str(n) != "0" {
		return nil, ErrUnavailable
	}
	if n, ok := result["code"]; ok && str(n) != "0" && str(n) != "" {
		return nil, ErrUnavailable
	}
	return result, nil
}
func (p *cloudProvider) larkBase() string {
	if p.cfg.Kind == "lark" {
		return "https://open.larksuite.com/open-apis"
	}
	return "https://open.feishu.cn/open-apis"
}
func (p *cloudProvider) appToken(ctx context.Context) (string, error) {
	if p.token != "" {
		return p.token, nil
	}
	var data object
	var err error
	switch p.cfg.Kind {
	case "feishu", "lark":
		data, err = p.call(ctx, "POST", p.larkBase()+"/auth/v3/tenant_access_token/internal", "", object{"app_id": p.cfg.AppID, "app_secret": p.cfg.Secret})
		p.token = str(data["tenant_access_token"])
	case "wecom":
		data, err = p.call(ctx, "GET", "https://qyapi.weixin.qq.com/cgi-bin/gettoken?"+url.Values{"corpid": {p.cfg.CorpID}, "corpsecret": {p.cfg.Secret}}.Encode(), "", nil)
		p.token = str(data["access_token"])
	case "dingtalk":
		data, err = p.call(ctx, "POST", "https://api.dingtalk.com/v1.0/oauth2/accessToken", "", object{"appKey": p.cfg.AppID, "appSecret": p.cfg.Secret})
		p.token = str(data["accessToken"])
	}
	if err != nil || p.token == "" {
		return "", ErrUnavailable
	}
	return p.token, nil
}
func (p *cloudProvider) wecom(ctx context.Context, path string, q url.Values) (object, error) {
	token, err := p.appToken(ctx)
	if err != nil {
		return nil, err
	}
	q.Set("access_token", token)
	return p.call(ctx, "GET", "https://qyapi.weixin.qq.com/cgi-bin/"+path+"?"+q.Encode(), "", nil)
}
func (p *cloudProvider) ding(ctx context.Context, path string, input object) (object, error) {
	token, err := p.appToken(ctx)
	if err != nil {
		return nil, err
	}
	return p.call(ctx, "POST", "https://oapi.dingtalk.com/topapi/"+path+"?"+url.Values{"access_token": {token}}.Encode(), "", input)
}

func larkUser(v object) User {
	status := obj(v["status"])
	primary := ""
	for _, item := range array(v["orders"]) {
		order := obj(item)
		if truth(order["is_primary_dept"]) {
			if primary != "" && primary != str(order["department_id"]) {
				primary = "!conflicting-primary"
				break
			}
			primary = str(order["department_id"])
		}
	}
	return User{PrimaryDepartmentID: primary, ID: str(v["open_id"]), Username: str(v["user_id"]), Name: str(v["name"]), Email: str(v["enterprise_email"]), Phone: str(v["mobile"]), ProfileFields: cloudProfileFields(v, "enterprise_email"), Active: truth(status["is_activated"]) && !truth(status["is_resigned"]) && !truth(status["is_frozen"]) && !truth(status["is_exited"]), DepartmentIDs: stringsOf(v["department_ids"])}
}
func wecomUser(v object) User {
	return User{PrimaryDepartmentID: str(v["main_department"]), ID: str(v["userid"]), Username: str(v["userid"]), Name: str(v["name"]), Email: str(v["biz_mail"]), Phone: str(v["mobile"]), ProfileFields: cloudProfileFields(v, "biz_mail"), Active: integer(v["status"]) == 1, DepartmentIDs: stringsOf(v["department"])}
}
func dingUser(v object) User {
	return User{ID: str(v["userid"]), Username: str(v["userid"]), Name: str(v["name"]), Email: str(v["org_email"]), Phone: str(v["mobile"]), ProfileFields: cloudProfileFields(v, "org_email"), Active: truth(v["active"]), DepartmentIDs: stringsOf(v["dept_id_list"])}
}

func cloudProfileFields(raw object, emailKey string) map[string]bool {
	fields := map[string]bool{}
	for field, key := range map[string]string{"name": "name", "email": emailKey, "phone": "mobile"} {
		_, fields[field] = raw[key]
	}
	return fields
}
func normalizeCloudUser(u User) (User, error) {
	if u.Username == "" {
		u.Username = u.ID
	}
	if u.ID == "" || u.Name == "" {
		return User{}, ErrIncomplete
	}
	return u, u.Validate()
}

// Reject a permission-reduced payload instead of interpreting missing status as a departure.
func validCloudStatus(kind string, raw object) bool {
	switch kind {
	case "feishu", "lark":
		status := obj(raw["status"])
		for _, key := range []string{"is_activated", "is_resigned", "is_frozen"} {
			if _, ok := status[key].(bool); !ok {
				return false
			}
		}
		return true
	case "dingtalk":
		_, ok := raw["active"].(bool)
		return ok
	case "wecom":
		_, ok := raw["status"]
		return ok && str(raw["status"]) != ""
	}
	return false
}

func listPayload(raw object, key string) bool {
	_, ok := raw[key].([]any)
	return ok
}

func (p *cloudProvider) User(ctx context.Context, id string) (User, error) {
	if id == "" {
		return User{}, ErrCredentials
	}
	var data object
	var err error
	var u User
	switch p.cfg.Kind {
	case "lark", "feishu":
		token, e := p.appToken(ctx)
		if e != nil {
			return User{}, e
		}
		data, err = p.call(ctx, "GET", p.larkBase()+"/contact/v3/users/"+url.PathEscape(id)+"?user_id_type=open_id&department_id_type=open_department_id", token, nil)
		raw := obj(obj(data["data"])["user"])
		if !validCloudStatus(p.cfg.Kind, raw) && err == nil {
			return User{}, ErrIncomplete
		}
		u = larkUser(raw)
	case "wecom":
		data, err = p.wecom(ctx, "user/get", url.Values{"userid": {id}})
		if err == nil && !validCloudStatus(p.cfg.Kind, data) {
			return User{}, ErrIncomplete
		}
		u = wecomUser(data)
	case "dingtalk":
		data, err = p.ding(ctx, "v2/user/get", object{"userid": id})
		if err == nil && !validCloudStatus(p.cfg.Kind, obj(data["result"])) {
			return User{}, ErrIncomplete
		}
		u = dingUser(obj(data["result"]))
	}
	if err != nil {
		return User{}, err
	}
	return normalizeCloudUser(u)
}

func (p *cloudProvider) Authenticate(context.Context, string, string) (User, error) {
	return User{}, inputerror.Invalid("directory.password_login_unsupported")
}
func (p *cloudProvider) Exchange(ctx context.Context, code string) (User, error) {
	if code == "" {
		return User{}, ErrCredentials
	}
	var id string
	switch p.cfg.Kind {
	case "feishu", "lark":
		result, err := p.call(ctx, "POST", p.larkBase()+"/authen/v2/oauth/token", "", object{"grant_type": "authorization_code", "client_id": p.cfg.AppID, "client_secret": p.cfg.Secret, "code": code, "redirect_uri": p.cfg.RedirectURL})
		if err != nil {
			return User{}, ErrCredentials
		}
		token := str(result["access_token"])
		if token == "" {
			return User{}, ErrCredentials
		}
		info, err := p.call(ctx, "GET", p.larkBase()+"/authen/v1/user_info", token, nil)
		if err != nil {
			return User{}, ErrCredentials
		}
		id = str(obj(info["data"])["open_id"])
	case "wecom":
		info, err := p.wecom(ctx, "auth/getuserinfo", url.Values{"code": {code}})
		if err != nil {
			return User{}, ErrCredentials
		}
		id = str(info["userid"])
		if id == "" {
			id = str(info["UserId"])
		}
	case "dingtalk":
		tokenResult, err := p.call(ctx, "POST", "https://api.dingtalk.com/v1.0/oauth2/userAccessToken", "", object{"clientId": p.cfg.AppID, "clientSecret": p.cfg.Secret, "code": code, "grantType": "authorization_code"})
		if err != nil {
			return User{}, ErrCredentials
		}
		token := str(tokenResult["accessToken"])
		if token == "" {
			return User{}, ErrCredentials
		}
		info, err := p.call(ctx, "GET", "https://api.dingtalk.com/v1.0/contact/users/me", token, nil)
		if err != nil {
			return User{}, ErrCredentials
		}
		union := str(info["unionId"])
		if union == "" {
			return User{}, ErrCredentials
		}
		mapping, err := p.ding(ctx, "user/getbyunionid", object{"unionid": union})
		if err != nil {
			return User{}, ErrCredentials
		}
		id = str(obj(mapping["result"])["userid"])
	}
	// A global OAuth profile alone is never enough: re-read through the enterprise app directory.
	u, err := p.User(ctx, id)
	if err != nil || !u.Eligible(p.cfg) {
		return User{}, ErrCredentials
	}
	return u, nil
}

func (p *cloudProvider) larkList(ctx context.Context, path string, q url.Values) ([]object, error) {
	token, err := p.appToken(ctx)
	if err != nil {
		return nil, err
	}
	var items []object
	seen := map[string]bool{}
	for {
		result, err := p.call(ctx, "GET", p.larkBase()+path+"?"+q.Encode(), token, nil)
		if err != nil {
			return nil, err
		}
		data := obj(result["data"])
		if !listPayload(data, "items") {
			return nil, ErrIncomplete
		}
		for _, v := range array(data["items"]) {
			items = append(items, obj(v))
		}
		if len(items) > MaxObjects {
			return nil, ErrIncomplete
		}
		if !truth(data["has_more"]) {
			break
		}
		next := str(data["page_token"])
		if next == "" || seen[next] {
			return nil, ErrIncomplete
		}
		seen[next] = true
		q.Set("page_token", next)
	}
	return items, nil
}

func (p *cloudProvider) Snapshot(ctx context.Context) (Snapshot, error) {
	var out Snapshot
	users := map[string]User{}
	roots := p.cfg.RootIDs
	if len(roots) == 0 {
		roots = []string{"0"}
		if p.cfg.Kind == "wecom" || p.cfg.Kind == "dingtalk" {
			roots = []string{"1"}
		}
	}
	depts := map[string]Department{}
	switch p.cfg.Kind {
	case "feishu", "lark":
		for _, root := range roots {
			if root != "0" {
				token, err := p.appToken(ctx)
				if err != nil {
					return out, err
				}
				raw, err := p.call(ctx, "GET", p.larkBase()+"/contact/v3/departments/"+url.PathEscape(root)+"?department_id_type=open_department_id", token, nil)
				if err != nil {
					return out, err
				}
				d := obj(obj(raw["data"])["department"])
				depts[root] = Department{ID: root, Name: str(d["name"])}
			} else {
				// 根部门（ID 为 0）不查名称，用占位名；按默认语言写，理由同 Google 根 OU。
				depts[root] = Department{ID: root, Name: i18n.Text(i18n.Default, "directory.lark_root_dept_name", nil)}
			}
			list, err := p.larkList(ctx, "/contact/v3/departments/"+url.PathEscape(root)+"/children", url.Values{"department_id_type": {"open_department_id"}, "fetch_child": {"true"}, "page_size": {"50"}})
			if err != nil {
				return out, err
			}
			for _, d := range list {
				id := str(d["open_department_id"])
				depts[id] = Department{ID: id, ParentID: str(d["parent_department_id"]), Name: str(d["name"]), Sort: integer(d["order"])}
			}
		}
		for id := range depts {
			list, err := p.larkList(ctx, "/contact/v3/users/find_by_department", url.Values{"department_id": {id}, "department_id_type": {"open_department_id"}, "user_id_type": {"open_id"}, "page_size": {"50"}})
			if err != nil {
				return out, err
			}
			for _, v := range list {
				u, err := normalizeCloudUser(larkUser(v))
				if err != nil {
					return out, err
				}
				if !validCloudStatus(p.cfg.Kind, v) {
					return out, ErrIncomplete
				}
				users[u.ID] = u
			}
			if len(users)+len(depts) > MaxObjects {
				return out, ErrIncomplete
			}
		}
	case "wecom":
		for _, root := range roots {
			raw, err := p.wecom(ctx, "department/list", url.Values{"id": {root}})
			if err != nil {
				return out, err
			}
			if !listPayload(raw, "department") {
				return out, ErrIncomplete
			}
			for _, v := range array(raw["department"]) {
				d := obj(v)
				id := str(d["id"])
				parent := str(d["parentid"])
				if id == root {
					parent = ""
				}
				depts[id] = Department{ID: id, ParentID: parent, Name: str(d["name"]), Sort: integer(d["order"])}
			}
		}
		for id := range depts {
			raw, err := p.wecom(ctx, "user/list", url.Values{"department_id": {id}, "fetch_child": {"0"}})
			if err != nil {
				return out, err
			}
			if !listPayload(raw, "userlist") {
				return out, ErrIncomplete
			}
			for _, v := range array(raw["userlist"]) {
				if !validCloudStatus(p.cfg.Kind, obj(v)) {
					return out, ErrIncomplete
				}
				u, err := normalizeCloudUser(wecomUser(obj(v)))
				if err != nil {
					return out, err
				}
				users[u.ID] = u
			}
			if len(users)+len(depts) > MaxObjects {
				return out, ErrIncomplete
			}
		}
	case "dingtalk":
		queue := append([]string(nil), roots...)
		seen := map[string]bool{}
		for _, id := range roots {
			raw, err := p.ding(ctx, "v2/department/get", object{"dept_id": id})
			if err != nil {
				return out, err
			}
			d := obj(raw["result"])
			depts[id] = Department{ID: id, Name: str(d["name"]), Sort: integer(d["order"])}
		}
		for len(queue) > 0 {
			id := queue[0]
			queue = queue[1:]
			if seen[id] {
				continue
			}
			seen[id] = true
			list, err := p.ding(ctx, "v2/department/listsub", object{"dept_id": id})
			if err != nil {
				return out, err
			}
			if !listPayload(list, "result") {
				return out, ErrIncomplete
			}
			for _, v := range array(list["result"]) {
				d := obj(v)
				child := str(d["dept_id"])
				depts[child] = Department{ID: child, ParentID: id, Name: str(d["name"]), Sort: integer(d["order"])}
				queue = append(queue, child)
			}
			cursor := 0
			pages := map[int]bool{}
			for {
				raw, err := p.ding(ctx, "v2/user/list", object{"dept_id": id, "cursor": cursor, "size": 100})
				if err != nil {
					return out, err
				}
				r := obj(raw["result"])
				if !listPayload(r, "list") {
					return out, ErrIncomplete
				}
				for _, v := range array(r["list"]) {
					if !validCloudStatus(p.cfg.Kind, obj(v)) {
						return out, ErrIncomplete
					}
					u, err := normalizeCloudUser(dingUser(obj(v)))
					if err != nil {
						return out, err
					}
					users[u.ID] = u
				}
				if len(users)+len(depts) > MaxObjects {
					return out, ErrIncomplete
				}
				if !truth(r["has_more"]) {
					break
				}
				next := integer(r["next_cursor"])
				if next == 0 || pages[next] {
					return out, ErrIncomplete
				}
				pages[next] = true
				cursor = next
			}
		}
	}
	for _, d := range depts {
		out.Departments = append(out.Departments, d)
	}
	// Contact scopes may hide secondary departments. Never invent those departments or expand access.
	for _, u := range users {
		ids := []string{}
		for _, id := range u.DepartmentIDs {
			if _, ok := depts[id]; ok {
				ids = append(ids, id)
			} else {
				u.UnresolvedDepartmentIDs = append(u.UnresolvedDepartmentIDs, id)
			}
		}
		u.DepartmentIDs = ids
		out.Users = append(out.Users, u)
	}
	if len(out.Departments) == 0 {
		return out, ErrIncomplete
	}
	return out, out.Validate()
}

// Fixed endpoint tables above deliberately have no administrator supplied HTTP base URL.
// Tests may inject an in-memory RoundTripper; production always uses validated TLS endpoints.
var _ Provider = (*cloudProvider)(nil)
