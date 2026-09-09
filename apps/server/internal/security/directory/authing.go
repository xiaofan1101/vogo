package directory

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
)

const authingAPI = "https://api.authing.cn/api/v3/"

func (p *enterpriseProvider) authingCall(ctx context.Context, path string, q url.Values) (object, error) {
	if p.token == "" {
		var v object
		_, err := p.request(ctx, "POST", authingAPI+"get-management-token", nil, object{"accessKeyId": p.cfg.CorpID, "accessKeySecret": p.cfg.DirectorySecret}, &v)
		if err != nil || integer(v["statusCode"]) != 200 {
			return nil, ErrUnavailable
		}
		p.token = str(obj(v["data"])["access_token"])
		if p.token == "" {
			return nil, ErrUnavailable
		}
	}
	var v object
	_, err := p.request(ctx, "GET", authingAPI+path+"?"+q.Encode(), http.Header{"Authorization": {p.token}, "X-Authing-Userpool-Id": {p.cfg.CorpID}}, nil, &v)
	if err != nil || integer(v["statusCode"]) != 200 {
		return nil, ErrUnavailable
	}
	data, ok := v["data"].(map[string]any)
	if !ok {
		return nil, ErrIncomplete
	}
	return data, nil
}
func (p *enterpriseProvider) authingList(ctx context.Context, path string, q url.Values, paginated bool) ([]object, error) {
	rows := []object{}
	total := -1
	for page := 1; page <= MaxObjects/50+1; page++ {
		if paginated {
			q.Set("page", strconv.Itoa(page))
			q.Set("limit", "50")
		}
		v, err := p.authingCall(ctx, path, q)
		if err != nil {
			return nil, err
		}
		n, err := strconv.Atoi(str(v["totalCount"]))
		if err != nil || n < 0 || n > MaxObjects || !listPayload(v, "list") {
			return nil, ErrIncomplete
		}
		if total < 0 {
			total = n
		} else if total != n {
			return nil, ErrIncomplete
		}
		for _, row := range array(v["list"]) {
			rows = append(rows, obj(row))
		}
		if len(rows) == total {
			return rows, nil
		}
		if !paginated || len(rows) > total || len(array(v["list"])) == 0 {
			return nil, ErrIncomplete
		}
	}
	return nil, ErrIncomplete
}
func parseAuthingUser(v object) (User, error) {
	if str(v["status"]) == "" || !listPayload(v, "departmentIds") {
		return User{}, ErrIncomplete
	}
	u := User{ID: str(v["userId"]), Username: firstNonempty(str(v["username"]), str(v["email"]), str(v["userId"])),
		Name: firstNonempty(str(v["name"]), str(v["nickname"]), str(v["username"]), str(v["userId"])), Email: str(v["email"]), Phone: str(v["phone"]),
		Active: str(v["status"]) == "Activated", DepartmentIDs: stringsOf(v["departmentIds"]), ProfileFields: map[string]bool{}}
	for field, key := range map[string]string{"name": "name", "email": "email", "phone": "phone"} {
		_, u.ProfileFields[field] = v[key]
	}
	return u, u.Validate()
}
func (p *enterpriseProvider) authingUser(ctx context.Context, id string) (User, error) {
	v, err := p.authingCall(ctx, "get-user", url.Values{"userId": {id}, "userIdType": {"user_id"}, "withDepartmentIds": {"true"}})
	if err != nil {
		return User{}, err
	}
	u, err := parseAuthingUser(v)
	if err != nil || u.ID != id {
		return User{}, ErrCredentials
	}
	groups, err := p.authingList(ctx, "get-user-groups", url.Values{"userId": {id}, "userIdType": {"user_id"}}, false)
	if err != nil {
		return User{}, err
	}
	for _, g := range groups {
		if str(g["code"]) == "" {
			return User{}, ErrIncomplete
		}
		u.Groups = append(u.Groups, str(g["code"]))
	}
	return u, nil
}
func (p *enterpriseProvider) authingSnapshot(ctx context.Context) (Snapshot, error) {
	s := Snapshot{}
	orgs, err := p.authingList(ctx, "list-organizations", url.Values{}, true)
	if err != nil {
		return s, err
	}
	type entry struct{ id, code string }
	queue := []entry{}
	seen := map[string]bool{}
	for _, org := range orgs {
		id, code := str(org["departmentId"]), str(org["organizationCode"])
		if id == "" || code == "" || seen[id] {
			return s, ErrIncomplete
		}
		seen[id] = true
		s.Departments = append(s.Departments, Department{ID: id, Name: str(org["organizationName"])})
		queue = append(queue, entry{id, code})
	}
	for len(queue) > 0 {
		e := queue[0]
		queue = queue[1:]
		children, err := p.authingList(ctx, "list-children-departments", url.Values{"organizationCode": {e.code}, "departmentId": {e.id}, "departmentIdType": {"department_id"}}, false)
		if err != nil {
			return s, err
		}
		for _, v := range children {
			id := str(v["departmentId"])
			if id == "" || seen[id] || len(seen) >= MaxObjects {
				return s, ErrIncomplete
			}
			seen[id] = true
			if str(v["parentDepartmentId"]) != e.id {
				return s, ErrIncomplete
			}
			s.Departments = append(s.Departments, Department{ID: id, ParentID: e.id, Name: str(v["name"])})
			queue = append(queue, entry{id, e.code})
		}
	}
	rows, err := p.authingList(ctx, "list-users", url.Values{"withDepartmentIds": {"true"}}, true)
	if err != nil {
		return s, err
	}
	index := map[string]int{}
	for _, v := range rows {
		u, e := parseAuthingUser(v)
		if e != nil {
			return s, e
		}
		if _, ok := index[u.ID]; ok {
			return s, ErrIncomplete
		}
		index[u.ID] = len(s.Users)
		s.Users = append(s.Users, u)
	}
	groups, err := p.authingList(ctx, "list-groups", url.Values{}, true)
	if err != nil {
		return s, err
	}
	for _, g := range groups {
		code := str(g["code"])
		if code == "" {
			return s, ErrIncomplete
		}
		members, e := p.authingList(ctx, "list-group-members", url.Values{"code": {code}}, true)
		if e != nil {
			return s, e
		}
		for _, m := range members {
			if i, ok := index[str(m["userId"])]; ok {
				s.Users[i].Groups = append(s.Users[i].Groups, code)
			}
		}
	}
	return s, nil
}
