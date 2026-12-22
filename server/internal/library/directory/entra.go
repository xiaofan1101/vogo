package directory

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"strings"
)

const graphBase = "https://graph.microsoft.com/v1.0/"
const entraUserSelect = "id,userPrincipalName,displayName,mail,mobilePhone,department,accountEnabled"

func (p *enterpriseProvider) entraToken(ctx context.Context) (string, error) {
	if p.token != "" {
		return p.token, nil
	}
	var v object
	_, err := p.request(ctx, "POST", "https://login.microsoftonline.com/"+p.cfg.CorpID+"/oauth2/v2.0/token", nil,
		url.Values{"grant_type": {"client_credentials"}, "client_id": {p.cfg.AppID}, "client_secret": {p.cfg.Secret}, "scope": {"https://graph.microsoft.com/.default"}}, &v)
	if err != nil || str(v["access_token"]) == "" {
		return "", ErrUnavailable
	}
	p.token = str(v["access_token"])
	return p.token, nil
}
func (p *enterpriseProvider) graphList(ctx context.Context, path string) ([]object, error) {
	token, err := p.entraToken(ctx)
	if err != nil {
		return nil, err
	}
	first := graphBase + path
	next := first
	seen := map[string]bool{}
	rows := []object{}
	for next != "" {
		if seen[next] || !sameCollection(first, next) {
			return nil, ErrIncomplete
		}
		seen[next] = true
		var v object
		if _, err = p.request(ctx, "GET", next, bearer(token), nil, &v); err != nil {
			return nil, err
		}
		if !listPayload(v, "value") {
			return nil, ErrIncomplete
		}
		for _, row := range array(v["value"]) {
			rows = append(rows, obj(row))
		}
		if len(rows) > MaxObjects || len(seen) > MaxObjects {
			return nil, ErrIncomplete
		}
		next = str(v["@odata.nextLink"])
	}
	return rows, nil
}
func entraDepartment(name string) string {
	h := sha256.Sum256([]byte(name))
	return "department:" + hex.EncodeToString(h[:16])
}
func parseEntraUser(v object) (User, error) {
	enabled, ok := v["accountEnabled"].(bool)
	if !ok {
		return User{}, ErrIncomplete
	}
	u := User{ID: str(v["id"]), Username: str(v["userPrincipalName"]), Name: str(v["displayName"]), Email: str(v["mail"]), Phone: str(v["mobilePhone"]), Active: enabled, ProfileFields: map[string]bool{}}
	for field, key := range map[string]string{"name": "displayName", "email": "mail", "phone": "mobilePhone"} {
		_, u.ProfileFields[field] = v[key]
	}
	if d := str(v["department"]); d != "" {
		u.DepartmentIDs = []string{entraDepartment(d)}
	}
	return u, u.Validate()
}
func (p *enterpriseProvider) entraUser(ctx context.Context, id string) (User, error) {
	token, err := p.entraToken(ctx)
	if err != nil {
		return User{}, err
	}
	var v object
	_, err = p.request(ctx, "GET", graphBase+"users/"+url.PathEscape(id)+"?$select="+entraUserSelect, bearer(token), nil, &v)
	if err != nil {
		return User{}, err
	}
	u, err := parseEntraUser(v)
	if err != nil || u.ID != id {
		return User{}, ErrCredentials
	}
	groups, err := p.graphList(ctx, "users/"+url.PathEscape(id)+"/transitiveMemberOf/microsoft.graph.group?$select=id&$top=999")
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
func (p *enterpriseProvider) entraSnapshot(ctx context.Context) (Snapshot, error) {
	s := Snapshot{}
	rows, err := p.graphList(ctx, "users?$select="+entraUserSelect+"&$top=999")
	if err != nil {
		return s, err
	}
	index := map[string]int{}
	depts := map[string]bool{}
	for _, v := range rows {
		u, e := parseEntraUser(v)
		if e != nil {
			return s, e
		}
		if _, ok := index[u.ID]; ok {
			return s, ErrIncomplete
		}
		index[u.ID] = len(s.Users)
		s.Users = append(s.Users, u)
		if d := str(v["department"]); d != "" && !depts[d] {
			depts[d] = true
			s.Departments = append(s.Departments, Department{ID: entraDepartment(d), Name: d})
		}
	}
	groups, err := p.graphList(ctx, "groups?$select=id&$top=999")
	if err != nil {
		return s, err
	}
	for _, g := range groups {
		id := str(g["id"])
		if id == "" {
			return s, ErrIncomplete
		}
		members, e := p.graphList(ctx, "groups/"+url.PathEscape(id)+"/transitiveMembers/microsoft.graph.user?$select=id&$top=999")
		if e != nil {
			return s, e
		}
		for _, m := range members {
			if i, ok := index[str(m["id"])]; ok {
				s.Users[i].Groups = append(s.Users[i].Groups, id)
			}
		}
	}
	// The Graph department string yields flat departments, never an invented hierarchy.
	return s, nil
}

func firstNonempty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
