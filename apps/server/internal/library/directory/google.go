package directory

import (
	"context"
	"encoding/json"
	"net/url"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
)

const googleDirectory = "https://admin.googleapis.com/admin/directory/v1/"
const googleTokenURL = "https://oauth2.googleapis.com/token"

func googleServiceAccount(raw string) (object, error) {
	var v object
	if json.Unmarshal([]byte(raw), &v) != nil || str(v["type"]) != "service_account" || str(v["client_email"]) == "" || str(v["token_uri"]) != googleTokenURL {
		return nil, inputerror.Invalid("directory.google_service_account_invalid")
	}
	key, err := jwt.ParseRSAPrivateKeyFromPEM([]byte(str(v["private_key"])))
	if err != nil || key.N.BitLen() < 2048 {
		return nil, inputerror.Invalid("directory.google_private_key_invalid")
	}
	return v, nil
}
func (p *enterpriseProvider) googleToken(ctx context.Context) (string, error) {
	if p.token != "" {
		return p.token, nil
	}
	account, err := googleServiceAccount(p.cfg.DirectorySecret)
	if err != nil {
		return "", err
	}
	key, err := jwt.ParseRSAPrivateKeyFromPEM([]byte(str(account["private_key"])))
	if err != nil {
		return "", ErrUnavailable
	}
	now := time.Now()
	claims := jwt.MapClaims{"iss": str(account["client_email"]), "sub": p.cfg.DirectoryUser, "aud": googleTokenURL,
		"iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(),
		"scope": "https://www.googleapis.com/auth/admin.directory.user.readonly https://www.googleapis.com/auth/admin.directory.group.readonly https://www.googleapis.com/auth/admin.directory.orgunit.readonly"}
	assertion, err := jwt.NewWithClaims(jwt.SigningMethodRS256, claims).SignedString(key)
	if err != nil {
		return "", ErrUnavailable
	}
	var v object
	_, err = p.request(ctx, "POST", googleTokenURL, nil, url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"}, "assertion": {assertion}}, &v)
	if err != nil || str(v["access_token"]) == "" {
		return "", ErrUnavailable
	}
	p.token = str(v["access_token"])
	return p.token, nil
}
func (p *enterpriseProvider) googleList(ctx context.Context, path, key string, q url.Values) ([]object, error) {
	token, err := p.googleToken(ctx)
	if err != nil {
		return nil, err
	}
	rows := []object{}
	seen := map[string]bool{}
	for {
		var v object
		if _, err = p.request(ctx, "GET", googleDirectory+path+"?"+q.Encode(), bearer(token), nil, &v); err != nil {
			return nil, err
		}
		// Google omits an empty collection, but always returns its resource kind.
		if str(v["kind"]) == "" {
			return nil, ErrIncomplete
		}
		if value, ok := v[key]; ok {
			if _, ok = value.([]any); !ok {
				return nil, ErrIncomplete
			}
		}
		for _, item := range array(v[key]) {
			rows = append(rows, obj(item))
		}
		if len(rows) > MaxObjects {
			return nil, ErrIncomplete
		}
		next := str(v["nextPageToken"])
		if next == "" {
			return rows, nil
		}
		if seen[next] || len(seen) > MaxObjects {
			return nil, ErrIncomplete
		}
		seen[next] = true
		q.Set("pageToken", next)
	}
}
func (p *enterpriseProvider) googleDepartments(ctx context.Context) ([]Department, map[string]string, error) {
	rows, err := p.googleList(ctx, "customer/"+url.PathEscape(p.cfg.CorpID)+"/orgunits", "organizationUnits", url.Values{"type": {"all"}})
	if err != nil {
		return nil, nil, err
	}
	// "/" is an implicit Workspace OU and is not included by orgunits.list.
	paths := map[string]string{"/": "root"}
	// 根 OU 没有名称，用占位名。部门名同步后是数据，按默认语言写，不随触发同步的人的语言变化，避免每次同步来回改名。
	depts := []Department{{ID: "root", Name: i18n.Text(i18n.Default, "directory.google_root_ou_name", nil)}}
	for _, v := range rows {
		path, id := str(v["orgUnitPath"]), str(v["orgUnitId"])
		if path == "" || id == "" || paths[path] != "" {
			return nil, nil, ErrIncomplete
		}
		paths[path] = id
	}
	for _, v := range rows {
		parent := paths[str(v["parentOrgUnitPath"])]
		if parent == "" {
			return nil, nil, ErrIncomplete
		}
		depts = append(depts, Department{ID: str(v["orgUnitId"]), ParentID: parent, Name: str(v["name"])})
	}
	return depts, paths, nil
}
func (p *enterpriseProvider) parseGoogleUser(v object, paths map[string]string) (User, error) {
	suspended, ok := v["suspended"].(bool)
	if !ok || str(v["customerId"]) != p.cfg.CorpID {
		return User{}, ErrIncomplete
	}
	dept := paths[str(v["orgUnitPath"])]
	if dept == "" {
		return User{}, ErrIncomplete
	}
	u := User{ID: str(v["id"]), Username: str(v["primaryEmail"]), Name: str(obj(v["name"])["fullName"]), Email: str(v["primaryEmail"]), Active: !suspended && !truth(v["archived"]),
		DepartmentIDs: []string{dept}, ProfileFields: map[string]bool{"name": true, "email": true}}
	return u, u.Validate()
}
func (p *enterpriseProvider) googleUser(ctx context.Context, id string) (User, error) {
	token, err := p.googleToken(ctx)
	if err != nil {
		return User{}, err
	}
	var v object
	if _, err = p.request(ctx, "GET", googleDirectory+"users/"+url.PathEscape(id), bearer(token), nil, &v); err != nil {
		return User{}, err
	}
	_, paths, err := p.googleDepartments(ctx)
	if err != nil {
		return User{}, err
	}
	u, err := p.parseGoogleUser(v, paths)
	if err != nil || u.ID != id {
		return User{}, ErrCredentials
	}
	groups, err := p.googleList(ctx, "groups", "groups", url.Values{"userKey": {id}, "maxResults": {"200"}})
	if err != nil {
		return User{}, err
	}
	for _, g := range groups {
		if str(g["id"]) == "" {
			return User{}, ErrIncomplete
		}
		u.Groups = append(u.Groups, str(g["id"]))
	}
	return u, nil
}
func (p *enterpriseProvider) googleSnapshot(ctx context.Context) (Snapshot, error) {
	s := Snapshot{}
	depts, paths, err := p.googleDepartments(ctx)
	if err != nil {
		return s, err
	}
	s.Departments = depts
	rows, err := p.googleList(ctx, "users", "users", url.Values{"customer": {p.cfg.CorpID}, "maxResults": {"500"}, "projection": {"basic"}})
	if err != nil {
		return s, err
	}
	index := map[string]int{}
	for _, v := range rows {
		u, e := p.parseGoogleUser(v, paths)
		if e != nil {
			return s, e
		}
		if _, ok := index[u.ID]; ok {
			return s, ErrIncomplete
		}
		index[u.ID] = len(s.Users)
		s.Users = append(s.Users, u)
	}
	groups, err := p.googleList(ctx, "groups", "groups", url.Values{"customer": {p.cfg.CorpID}, "maxResults": {"200"}})
	if err != nil {
		return s, err
	}
	for _, g := range groups {
		id := str(g["id"])
		if id == "" {
			return s, ErrIncomplete
		}
		members, e := p.googleList(ctx, "groups/"+url.PathEscape(id)+"/members", "members", url.Values{"maxResults": {"200"}})
		if e != nil {
			return s, e
		}
		for _, m := range members {
			if str(m["type"]) == "USER" {
				if i, ok := index[str(m["id"])]; ok {
					s.Users[i].Groups = append(s.Users[i].Groups, id)
				}
			}
		}
	}
	return s, nil
}
