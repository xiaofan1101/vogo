package directory

import (
	"sort"

	"vogo/internal/library/inputerror"
)

// Local department IDs are tenant-bound by the service before saving and applying.
type OrganizationMapping struct {
	ExternalID string `json:"externalId"`
	DeptID     int64  `json:"deptId,string"`
}
type OrganizationConfig struct {
	Mode       string                `json:"mode"`
	RootDeptID int64                 `json:"rootDeptId,string"`
	Mappings   []OrganizationMapping `json:"mappings"`
}

func (c OrganizationConfig) Mapped() bool { return c.Mode == "mapped" }
func (c OrganizationConfig) Validate() error {
	if c.Mode != "independent" && c.Mode != "mapped" {
		return inputerror.Invalid("directory.org_mode_required")
	}
	if c.Mappings == nil {
		return inputerror.Invalid("directory.org_mappings_required")
	}
	if len(c.Mappings) > MaxObjects || c.Mapped() && c.RootDeptID <= 0 {
		return inputerror.Invalid("directory.org_root_required")
	}
	if !c.Mapped() && (c.RootDeptID != 0 || len(c.Mappings) > 0) {
		return inputerror.Invalid("directory.org_independent_mappings_forbidden")
	}
	seen := map[string]bool{}
	for _, m := range c.Mappings {
		if m.ExternalID == "" || len(m.ExternalID) > 512 || m.DeptID <= 0 || seen[m.ExternalID] {
			return inputerror.Invalid("directory.org_mapping_invalid")
		}
		seen[m.ExternalID] = true
	}
	return nil
}

func (c Config) ValidateOrganization() error {
	if c.LoginOnly() {
		if c.Organization != nil {
			return inputerror.Invalid("directory.org_login_only_forbidden")
		}
		return nil
	}
	if c.Organization == nil {
		return inputerror.Invalid("directory.org_required")
	}
	return c.Organization.Validate()
}

// EmployeePrimary describes organizational evidence, never an authorization grant.
func EmployeePrimary(u User, manual int64, mapping map[string]int64) (int64, string) {
	ids := map[int64]bool{}
	for _, id := range u.DepartmentIDs {
		if mapping[id] > 0 {
			ids[mapping[id]] = true
		}
	}
	if manual > 0 {
		if ids[manual] {
			return manual, "manual"
		}
		return 0, "pending"
	}
	if u.PrimaryDepartmentID != "" {
		if id := mapping[u.PrimaryDepartmentID]; id > 0 && ids[id] {
			return id, "upstream"
		}
		return 0, "pending"
	}
	if len(u.UnresolvedDepartmentIDs) == 0 && len(u.DepartmentIDs) > 0 {
		for _, id := range u.DepartmentIDs {
			if mapping[id] == 0 {
				return 0, "pending"
			}
		}
		if len(ids) == 1 {
			for id := range ids {
				return id, "single"
			}
		}
	}
	return 0, "pending"
}

// Attribute values only resolve through explicit stable-ID mappings, not names.
func AssignDepartmentAttribute(u *User, cfg Config, visible map[string]bool) {
	resolved, unresolved := map[string]bool{}, map[string]bool{}
	for _, value := range u.DepartmentValues {
		id := cfg.DepartmentValues[value]
		if id != "" && visible[id] {
			resolved[id] = true
		} else {
			unresolved["ldap:"+cfg.DepartmentAttribute+":"+value] = true
		}
	}
	u.DepartmentIDs = nil
	u.UnresolvedDepartmentIDs = nil
	for id := range resolved {
		u.DepartmentIDs = append(u.DepartmentIDs, id)
	}
	for id := range unresolved {
		u.UnresolvedDepartmentIDs = append(u.UnresolvedDepartmentIDs, id)
	}
	sort.Strings(u.DepartmentIDs)
	sort.Strings(u.UnresolvedDepartmentIDs)
}
