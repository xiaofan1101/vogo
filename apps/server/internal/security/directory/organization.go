package directory

import (
	"errors"
	"sort"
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
		return errors.New("请选择独立组织或映射到现有组织")
	}
	if c.Mappings == nil {
		return errors.New("请提交部门对应关系列表；没有对应关系时使用空列表")
	}
	if len(c.Mappings) > MaxObjects || c.Mapped() && c.RootDeptID <= 0 {
		return errors.New("请选择目标组织根部门")
	}
	if !c.Mapped() && (c.RootDeptID != 0 || len(c.Mappings) > 0) {
		return errors.New("独立组织不能同时配置目标部门映射")
	}
	seen := map[string]bool{}
	for _, m := range c.Mappings {
		if m.ExternalID == "" || len(m.ExternalID) > 512 || m.DeptID <= 0 || seen[m.ExternalID] {
			return errors.New("部门映射不能为空或重复")
		}
		seen[m.ExternalID] = true
	}
	return nil
}

func (c Config) ValidateOrganization() error {
	if c.LoginOnly() {
		if c.Organization != nil {
			return errors.New("纯登录身份源不能配置组织同步")
		}
		return nil
	}
	if c.Organization == nil {
		return errors.New("目录身份源必须配置组织归属")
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
