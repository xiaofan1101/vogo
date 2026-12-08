package directory

import (
	"context"
	"encoding/json"
	"strconv"
	"time"
)

const beisenBase = "https://openapi.italent.cn/"

func (p *enterpriseProvider) beisenCall(ctx context.Context, path string, input object) (object, error) {
	if p.token == "" {
		var token object
		_, err := p.request(ctx, "POST", beisenBase+"token", nil, object{"grant_type": "client_credentials", "app_key": p.cfg.AppID, "app_secret": p.cfg.Secret}, &token)
		if err != nil || str(token["access_token"]) == "" {
			return nil, ErrUnavailable
		}
		p.token = str(token["access_token"])
	}
	var v object
	_, err := p.request(ctx, "POST", beisenBase+"TenantBaseExternal/api/v5/"+path, bearer(p.token), input, &v)
	if err != nil || str(v["code"]) != "200" {
		return nil, ErrUnavailable
	}
	return v, nil
}
func (p *enterpriseProvider) beisenSnapshot(ctx context.Context) (Snapshot, error) {
	s := Snapshot{}
	root := p.cfg.RootIDs[0]
	queue := []string{root}
	visited := map[string]bool{}
	orgIDs := map[string]bool{}
	today := time.Now().In(time.FixedZone("CST", 8*3600)).Format("2006-01-02")
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if visited[id] || len(visited) >= MaxObjects {
			return s, ErrIncomplete
		}
		visited[id] = true
		v, err := p.beisenCall(ctx, "Organization/GetSubOrganizations", object{"oId": json.Number(id), "level": 1,
			"isWithSelf": id == root, "isWithDisable": true, "isWithDeleted": false, "queryDate": today})
		if err != nil {
			return s, err
		}
		if v["data"] != nil && !listPayload(v, "data") {
			return s, ErrIncomplete
		}
		for _, item := range array(v["data"]) {
			d := obj(item)
			status := str(d["status"])
			if status != "0" && status != "1" {
				return s, ErrIncomplete
			}
			external := str(d["oId"])
			parent := str(d["pOIdOrgAdmin"])
			if external == "" || orgIDs[external] {
				return s, ErrIncomplete
			}
			orgIDs[external] = true
			if external == root {
				parent = ""
			} else if parent != id {
				return s, ErrIncomplete
			}
			s.Departments = append(s.Departments, Department{ID: external, ParentID: parent, Name: str(d["name"]), Sort: integer(d["orderAdmin"]), Disabled: status == "0"})
			if external != id {
				queue = append(queue, external)
			}
		}
	}
	if !orgIDs[root] {
		return s, ErrIncomplete
	}
	scroll := ""
	total := -1
	seen := map[string]bool{}
	for page := 0; page <= MaxObjects/200+1; page++ {
		// Beisen scroll contexts expire after ten seconds; do not process another API between pages.
		bounded, cancel := context.WithTimeout(ctx, 9*time.Second)
		v, err := p.beisenCall(bounded, "Employee/GetEmployeeOfOrganization", object{"orgOId": json.Number(root),
			"includeSubOrg": true, "queryDate": today, "isWithDisable": true, "isWithDeleted": false,
			"withDisabled": false, "empStatus": nil, "isGetLatestRecord": false, "scrollId": scroll, "capacity": 200})
		cancel()
		if err != nil {
			return s, err
		}
		n, e := strconv.Atoi(str(v["total"]))
		if e != nil || n < 0 || n > MaxObjects {
			return s, ErrIncomplete
		}
		if total < 0 {
			total = n
		} else if total != n {
			return s, ErrIncomplete
		}
		if v["data"] != nil && !listPayload(v, "data") {
			return s, ErrIncomplete
		}
		for _, item := range array(v["data"]) {
			row := obj(item)
			emp, record := obj(row["employeeInfo"]), obj(row["recordInfo"])
			id, dept := str(emp["userID"]), str(record["oIdDepartment"])
			deleted, hasDeleted := emp["stdIsDeleted"].(bool)
			recordDeleted, hasRecord := record["stdIsDeleted"].(bool)
			if id == "" || seen[id] || !orgIDs[dept] || !hasDeleted || !hasRecord || str(record["userID"]) != id {
				return s, ErrIncomplete
			}
			seen[id] = true
			// withDisabled=false selects active employment; do not guess vendor-specific status codes.
			u := User{ID: id, Username: firstNonempty(str(record["jobNumber"]), id), Name: str(emp["name"]), Email: str(emp["email"]),
				Phone: str(emp["mobilePhone"]), DepartmentIDs: []string{dept}, Active: !deleted && !recordDeleted}
			s.Users = append(s.Users, u)
		}
		if len(s.Users) == total {
			return s, nil
		}
		if len(s.Users) > total || len(array(v["data"])) == 0 || truth(v["isLastData"]) {
			return s, ErrIncomplete
		}
		scroll = str(v["scrollId"])
		if scroll == "" {
			return s, ErrIncomplete
		}
		// Elasticsearch may reuse the same scroll ID. Stable employee IDs detect repeated pages.
	}
	return s, ErrIncomplete
}
