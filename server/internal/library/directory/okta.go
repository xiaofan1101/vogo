package directory

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

var nextLink = regexp.MustCompile("<([^>]+)>;\\s*rel=\"next\"")

func (p *enterpriseProvider) oktaList(ctx context.Context, path string) ([]object, error) {
	first := p.cfg.issuer() + "/api/v1/" + path
	next := first
	rows := []object{}
	seen := map[string]bool{}
	for next != "" {
		if seen[next] || !sameCollection(first, next) {
			return nil, ErrIncomplete
		}
		seen[next] = true
		var page []object
		h, err := p.request(ctx, "GET", next, http.Header{"Authorization": {"SSWS " + p.cfg.DirectorySecret}}, nil, &page)
		if err != nil || page == nil {
			return nil, ErrIncomplete
		}
		rows = append(rows, page...)
		if len(rows) > MaxObjects || len(seen) > MaxObjects {
			return nil, ErrIncomplete
		}
		next = ""
		for _, value := range h.Values("Link") {
			matches := nextLink.FindAllStringSubmatch(value, -1)
			for _, match := range matches {
				if next != "" {
					return nil, ErrIncomplete
				}
				next = match[1]
			}
		}
	}
	return rows, nil
}
func parseOktaUser(v object) (User, error) {
	profile := obj(v["profile"])
	status := str(v["status"])
	if status == "" {
		return User{}, ErrIncomplete
	}
	u := User{ID: str(v["id"]), Username: str(profile["login"]), Name: strings.TrimSpace(str(profile["firstName"]) + " " + str(profile["lastName"])),
		Email: str(profile["email"]), Phone: str(profile["mobilePhone"]), Active: status == "ACTIVE", ProfileFields: map[string]bool{}}
	_, u.ProfileFields["email"] = profile["email"]
	_, u.ProfileFields["phone"] = profile["mobilePhone"]
	_, u.ProfileFields["name"] = profile["firstName"]
	if u.Name == "" {
		u.Name = u.Username
	}
	return u, u.Validate()
}
func (p *enterpriseProvider) oktaUser(ctx context.Context, id string) (User, error) {
	var v object
	_, err := p.request(ctx, "GET", p.cfg.issuer()+"/api/v1/users/"+url.PathEscape(id), http.Header{"Authorization": {"SSWS " + p.cfg.DirectorySecret}}, nil, &v)
	if err != nil {
		return User{}, err
	}
	u, err := parseOktaUser(v)
	if err != nil || u.ID != id {
		return User{}, ErrCredentials
	}
	groups, err := p.oktaList(ctx, "users/"+url.PathEscape(id)+"/groups?limit=200")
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
func (p *enterpriseProvider) oktaSnapshot(ctx context.Context) (Snapshot, error) {
	s := Snapshot{}
	rows, err := p.oktaList(ctx, "users?limit=200")
	if err != nil {
		return s, err
	}
	index := map[string]int{}
	for _, v := range rows {
		u, e := parseOktaUser(v)
		if e != nil {
			return s, e
		}
		if _, ok := index[u.ID]; ok {
			return s, ErrIncomplete
		}
		index[u.ID] = len(s.Users)
		s.Users = append(s.Users, u)
	}
	groups, err := p.oktaList(ctx, "groups?limit=200")
	if err != nil {
		return s, err
	}
	for _, g := range groups {
		id := str(g["id"])
		if id == "" {
			return s, ErrIncomplete
		}
		members, e := p.oktaList(ctx, "groups/"+url.PathEscape(id)+"/users?limit=200")
		if e != nil {
			return s, e
		}
		for _, m := range members {
			if i, ok := index[str(m["id"])]; ok {
				s.Users[i].Groups = append(s.Users[i].Groups, id)
			}
		}
	}
	// Okta groups have no department parent relation; retain them as authorization groups.
	return s, nil
}
