package directory

import (
	"github.com/go-ldap/ldap/v3"
	"sort"
)

// OrderedDepartments gives parents before children, with stable sibling ordering.
// Call Validate first; malformed directories must never enter a synchronization transaction.
func (s Snapshot) OrderedDepartments() []Department {
	children := map[string][]Department{}
	for _, d := range s.Departments {
		children[d.ParentID] = append(children[d.ParentID], d)
	}
	out := make([]Department, 0, len(s.Departments))
	var walk func(string)
	walk = func(parent string) {
		rows := children[parent]
		sort.Slice(rows, func(i, j int) bool {
			if rows[i].Sort != rows[j].Sort {
				return rows[i].Sort < rows[j].Sort
			}
			return rows[i].ID < rows[j].ID
		})
		for _, d := range rows {
			out = append(out, d)
			walk(d.ID)
		}
	}
	walk("")
	return out
}

func (u User) InGroup(group string) bool {
	if group == "*" {
		return true
	}
	for _, g := range u.Groups {
		if u.sameGroup(g, group) {
			return true
		}
	}
	for _, d := range u.DepartmentIDs {
		if "dept:"+d == group {
			return true
		}
	}
	return false
}

func (u User) sameGroup(a, b string) bool {
	if a == b {
		return true
	}
	if u.DN != "" {
		left, e1 := ldap.ParseDN(a)
		right, e2 := ldap.ParseDN(b)
		return e1 == nil && e2 == nil && left.EqualFold(right)
	}
	return false
}

// Keep the existing primary department when possible; otherwise choose a stable ID.
func PrimaryDepartment(ids []string, existing int64, mapping map[string]int64, root int64) int64 {
	sorted := append([]string(nil), ids...)
	sort.Strings(sorted)
	for _, id := range sorted {
		if mapping[id] > 0 && mapping[id] == existing {
			return existing
		}
	}
	for _, id := range sorted {
		if mapping[id] > 0 {
			return mapping[id]
		}
	}
	return root
}
