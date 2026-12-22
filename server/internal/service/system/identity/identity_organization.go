package identity

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/directory"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemaccess "vogo/internal/service/system/access"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
)

func requireOrganizationManager(ctx context.Context, tx gdb.TX) error {
	if err := identityPermission(ctx, "mapping"); err != nil {
		return err
	}
	scope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
	if err != nil {
		return err
	}
	if scope.Scope != systemaccess.DataScopeAll {
		return inputerror.Invalid("identity.org_mapping_requires_full_scope")
	}
	return nil
}

// Target rows are locked in ID order. Both tenant ownership and ancestry are checked
// on save and again inside the apply transaction; configuration alone is not proof.
func validateOrganizationTx(ctx context.Context, tx gdb.TX, sourceID int64, cfg directory.Config) error {
	if err := cfg.ValidateOrganization(); err != nil {
		return err
	}
	if cfg.LoginOnly() {
		return nil
	}
	if !cfg.Organization.Mapped() {
		return nil
	}
	ids := []int64{cfg.Organization.RootDeptID}
	for _, m := range cfg.Organization.Mappings {
		ids = append(ids, m.DeptID)
	}
	var rows []entity.AdminDept
	if err := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{TenantId: bizctx.TenantID(ctx)}).WhereIn("id", batchids.UniqueInt64s(ids)).Order("id").LockUpdate().Scan(&rows); err != nil {
		return err
	}
	byID := map[int64]entity.AdminDept{}
	for _, d := range rows {
		byID[d.Id] = d
	}
	root, ok := byID[cfg.Organization.RootDeptID]
	if !ok || root.Status != 1 {
		return inputerror.Invalid("identity.target_root_unavailable")
	}
	if root.IdentitySourceId == sourceID {
		return inputerror.Invalid("identity.secondary_maps_to_self")
	}
	prefix := fmt.Sprintf("%s%d/", root.TreePath, root.Id)
	for _, id := range ids {
		d, ok := byID[id]
		if !ok || d.Status != 1 || d.IdentitySourceId != root.IdentitySourceId || (id != root.Id && !strings.HasPrefix(d.TreePath, prefix)) {
			return inputerror.Invalid("identity.mapped_dept_outside_target")
		}
	}
	return nil
}

func applyMappedOrganizationTx(ctx context.Context, tx gdb.TX, source *entity.AdminIdentitySource, cfg directory.Config, snap directory.Snapshot, existing []entity.AdminIdentityOrgUnit) (map[string]int64, error) {
	if err := validateOrganizationTx(ctx, tx, source.Id, cfg); err != nil {
		return nil, err
	}
	// A source cannot abandon a tree still referenced by other source mappings.
	if source.RootDeptId > 0 && source.RootDeptId != cfg.Organization.RootDeptID {
		n, err := dao.AdminIdentityOrgUnit.Ctx(ctx).TX(tx).As("o").InnerJoin("admin_dept d", "d.tenant_id=o.tenant_id AND d.id=o.dept_id").Where("o.tenant_id", source.TenantId).Where("d.identity_source_id", source.Id).WhereNot("o.source_id", source.Id).Count()
		if err != nil {
			return nil, err
		}
		if n > 0 {
			return nil, inputerror.Invalid("identity.org_still_mapped")
		}
	}
	configured := map[string]int64{}
	for _, m := range cfg.Organization.Mappings {
		configured[m.ExternalID] = m.DeptID
	}
	known := map[string]entity.AdminIdentityOrgUnit{}
	for _, d := range existing {
		known[d.ExternalId] = d
	}
	ids := map[string]int64{}
	seen := map[string]bool{}
	for _, d := range snap.OrderedDepartments() {
		seen[d.ID] = true
		target := configured[d.ID]
		status := "active"
		if target == 0 {
			status = "unresolved"
		} else if d.Disabled {
			status = "disabled"
		} else {
			ids[d.ID] = target
		}
		old := known[d.ID]
		values := do.AdminIdentityOrgUnit{DeptId: target, ParentExternalId: d.ParentID, ExternalName: d.Name, Status: status}
		var err error
		if old.Id > 0 {
			err = pgmodel.RequireOne(dao.AdminIdentityOrgUnit.Ctx(ctx).TX(tx).Where(do.AdminIdentityOrgUnit{TenantId: source.TenantId, Id: old.Id, SourceId: source.Id}).Data(values).Update())
		} else {
			values.Id = snowflake.GenID()
			values.TenantId = source.TenantId
			values.SourceId = source.Id
			values.ExternalId = d.ID
			err = pgmodel.RequireOne(dao.AdminIdentityOrgUnit.Ctx(ctx).TX(tx).Data(values).Insert())
		}
		if err != nil {
			return nil, err
		}
	}
	for _, old := range existing {
		if !seen[old.ExternalId] {
			if err := pgmodel.RequireOne(dao.AdminIdentityOrgUnit.Ctx(ctx).TX(tx).Where(do.AdminIdentityOrgUnit{TenantId: source.TenantId, Id: old.Id}).Data(do.AdminIdentityOrgUnit{Status: "missing"}).Update()); err != nil {
				return nil, err
			}
		}
	}
	source.RootDeptId = cfg.Organization.RootDeptID
	return ids, pgmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Where(do.AdminIdentitySource{TenantId: source.TenantId, Id: source.Id}).Data(do.AdminIdentitySource{RootDeptId: source.RootDeptId}).Update())
}

// annotateOrganizationPlan 补充组织同步的说明：映射模式下部门项的处理方式，人员项的员工任职说明（接在已有说明之后）。
func annotateOrganizationPlan(snap directory.Snapshot, cfg directory.Config, items []identityPlanItem) {
	users := map[string]directory.User{}
	for _, u := range snap.Users {
		users[u.ID] = u
	}
	mapped := map[string]int64{}
	for _, m := range cfg.Organization.Mappings {
		mapped[m.ExternalID] = m.DeptID
	}
	for i := range items {
		item := &items[i]
		if item.ObjectType == "department" && cfg.Organization.Mapped() {
			if item.Action == "revoke" {
				item.Reasons = identityReasons("identity.reason_mapped_dept_removed")
			} else if mapped[item.ExternalId] == 0 {
				item.Action = "conflict"
				item.Reasons = identityReasons("identity.reason_dept_unmapped")
			} else {
				item.Action = "update"
				item.Reasons = identityReasons("identity.reason_dept_mapped", i18n.Params{"deptId": strconv.FormatInt(mapped[item.ExternalId], 10)})
			}
		}
		if item.ObjectType == "user" {
			u, ok := users[item.ExternalId]
			if !ok {
				continue
			}
			reasons := append([]i18n.Message{}, item.Reasons...)
			reasons = append(reasons, i18n.M("identity.reason_employee_saved"))
			if len(u.UnresolvedDepartmentIDs) > 0 {
				reasons = append(reasons, i18n.M("identity.reason_unresolved_depts"))
			}
			if len(u.DepartmentIDs) > 1 && u.PrimaryDepartmentID == "" {
				reasons = append(reasons, i18n.M("identity.reason_primary_dept_pending"))
			}
			item.Reasons = reasons
		}
	}
}

func sameOrganizationConfig(a, b *directory.OrganizationConfig) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.Mode != b.Mode || a.RootDeptID != b.RootDeptID || len(a.Mappings) != len(b.Mappings) {
		return false
	}
	mapped := map[string]int64{}
	for _, m := range a.Mappings {
		mapped[m.ExternalID] = m.DeptID
	}
	for _, m := range b.Mappings {
		if mapped[m.ExternalID] != m.DeptID {
			return false
		}
	}
	return true
}
