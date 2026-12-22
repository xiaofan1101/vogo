package directory

import (
	"context"
	"net/url"
	"strconv"
	"strings"
)

func (p *enterpriseProvider) keycloakBase() string {
	i := strings.LastIndex(p.cfg.issuer(), "/realms/")
	return p.cfg.issuer()[:i] + "/admin" + p.cfg.issuer()[i:]
}
func (p *enterpriseProvider) keycloakToken(ctx context.Context) (string, error) {
	if p.token != "" {
		return p.token, nil
	}
	var v object
	_, err := p.request(ctx, "POST", p.cfg.issuer()+"/protocol/openid-connect/token", nil,
		url.Values{"grant_type": {"client_credentials"}, "client_id": {p.cfg.DirectoryAppID}, "client_secret": {p.cfg.DirectorySecret}}, &v)
	if err != nil || str(v["access_token"]) == "" {
		return "", ErrUnavailable
	}
	p.token = str(v["access_token"])
	return p.token, nil
}
func (p *enterpriseProvider) keycloakList(ctx context.Context, path string) ([]object, error) {
	token, err := p.keycloakToken(ctx)
	if err != nil {
		return nil, err
	}
	rows := []object{}
	seen := map[string]bool{}
	for start := 0; start <= MaxObjects; start += 200 {
		q := url.Values{"first": {strconv.Itoa(start)}, "max": {"200"}, "briefRepresentation": {"false"}}
		var page []object
		if _, err = p.request(ctx, "GET", p.keycloakBase()+path+"?"+q.Encode(), bearer(token), nil, &page); err != nil {
			return nil, err
		}
		if page == nil {
			return nil, ErrIncomplete
		}
		for _, v := range page {
			id := str(v["id"])
			if id == "" || seen[id] {
				return nil, ErrIncomplete
			}
			seen[id] = true
			rows = append(rows, v)
		}
		if len(rows) > MaxObjects {
			return nil, ErrIncomplete
		}
		if len(page) < 200 {
			return rows, nil
		}
	}
	return nil, ErrIncomplete
}
func parseKeycloakUser(v object) (User, error) {
	active, ok := v["enabled"].(bool)
	if !ok {
		return User{}, ErrIncomplete
	}
	u := User{ID: str(v["id"]), Username: str(v["username"]), Name: strings.TrimSpace(str(v["firstName"]) + " " + str(v["lastName"])), Email: str(v["email"]), Active: active, ProfileFields: map[string]bool{}}
	_, u.ProfileFields["email"] = v["email"]
	_, u.ProfileFields["name"] = v["firstName"]
	if u.Name == "" {
		u.Name = u.Username
	}
	return u, u.Validate()
}
func (p *enterpriseProvider) keycloakUser(ctx context.Context, id string) (User, error) {
	token, err := p.keycloakToken(ctx)
	if err != nil {
		return User{}, err
	}
	var v object
	_, err = p.request(ctx, "GET", p.keycloakBase()+"/users/"+url.PathEscape(id), bearer(token), nil, &v)
	if err != nil {
		return User{}, err
	}
	u, err := parseKeycloakUser(v)
	if err != nil || u.ID != id {
		return User{}, ErrCredentials
	}
	groups, err := p.keycloakList(ctx, "/users/"+url.PathEscape(id)+"/groups")
	if err != nil {
		return User{}, err
	}
	for _, g := range groups {
		u.Groups = append(u.Groups, str(g["id"]))
	}
	return u, nil
}
func (p *enterpriseProvider) keycloakSnapshot(ctx context.Context) (Snapshot, error) {
	s := Snapshot{}
	users, err := p.keycloakList(ctx, "/users")
	if err != nil {
		return s, err
	}
	index := map[string]int{}
	for _, v := range users {
		u, e := parseKeycloakUser(v)
		if e != nil {
			return s, e
		}
		index[u.ID] = len(s.Users)
		s.Users = append(s.Users, u)
	}
	groups, err := p.keycloakList(ctx, "/groups")
	if err != nil {
		return s, err
	}
	seen := map[string]bool{}
	for len(groups) > 0 {
		g := groups[0]
		groups = groups[1:]
		id := str(g["id"])
		if seen[id] || len(seen) >= MaxObjects {
			return s, ErrIncomplete
		}
		seen[id] = true
		// Fetch children explicitly; current Keycloak does not embed them in /groups.
		children, e := p.keycloakList(ctx, "/groups/"+url.PathEscape(id)+"/children")
		if e != nil {
			return s, e
		}
		groups = append(groups, children...)
		members, e := p.keycloakList(ctx, "/groups/"+url.PathEscape(id)+"/members")
		if e != nil {
			return s, e
		}
		for _, m := range members {
			if i, ok := index[str(m["id"])]; ok {
				s.Users[i].Groups = append(s.Users[i].Groups, id)
			}
		}
	}
	return s, nil
}
