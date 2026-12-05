package system

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/security/directory"
	"vogo/internal/security/jobpayload"
	"vogo/internal/tenancy"
	"vogo/utility"
)

func (s *sIdentitySource) Preview(ctx context.Context, id int64) (int64, error) {
	if err := identityPermission(ctx, "sync"); err != nil {
		return 0, err
	}
	var runID int64
	err := tenancy.Service().WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		source, err := sourceTx(ctx, tx, id, true)
		if err != nil {
			return err
		}
		runID, err = enqueueIdentitySyncTx(ctx, tx, source, "preview")
		return err
	})
	return runID, err
}
func enqueueIdentitySyncTx(ctx context.Context, tx gdb.TX, source entity.AdminIdentitySource, mode string) (int64, error) {
	if (directory.Config{Kind: source.Kind}).LoginOnly() {
		return 0, identityError("identity.login_only_no_sync")
	}
	q := dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Where(do.AdminIdentitySyncRun{TenantId: source.TenantId, SourceId: source.Id}).WhereIn("status", []string{"queued", "running"})
	count, err := q.Count()
	if err != nil {
		return 0, err
	}
	if count > 0 {
		return 0, identityError("identity.sync_running")
	}
	id := utility.GenID()
	err = dbmodel.RequireOne(dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Data(do.AdminIdentitySyncRun{Id: id, TenantId: source.TenantId, SourceId: source.Id, SourceVersion: source.Version, Mode: mode, Status: "queued", ActorId: bizctx.UserID(ctx)}).Insert())
	return id, err
}
func identitySnapshot(ctx context.Context, row entity.AdminIdentitySyncRun) (directory.Snapshot, error) {
	var snap directory.Snapshot
	key, err := jobpayload.Key(ctx)
	if err != nil {
		return snap, err
	}
	if row.Snapshot == nil {
		return snap, directory.ErrIncomplete
	}
	raw, _, err := jobpayload.DecryptJSONObject(key, row.TenantId, row.Id, IdentitySnapshotPurpose, row.Snapshot.Map())
	if err != nil {
		return snap, err
	}
	data, err := json.Marshal(raw)
	if err == nil {
		err = json.Unmarshal(data, &snap)
	}
	if err == nil {
		err = snap.Validate()
	}
	return snap, err
}
func identityRowsTx(ctx context.Context, tx gdb.TX, source entity.AdminIdentitySource) ([]entity.AdminExternalIdentity, []entity.AdminIdentityOrgUnit, error) {
	var users []entity.AdminExternalIdentity
	var orgs []entity.AdminIdentityOrgUnit
	err := dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Where(do.AdminExternalIdentity{TenantId: source.TenantId, SourceId: source.Id}).Fields("id,source_id,external_id,user_id,username,display_name,status,source_version,employee_id").Order("id").Limit(directory.MaxObjects + 1).Scan(&users)
	if err != nil {
		return nil, nil, err
	}
	err = dao.AdminIdentityOrgUnit.Ctx(ctx).TX(tx).Where(do.AdminIdentityOrgUnit{TenantId: source.TenantId, SourceId: source.Id}).Fields("id,external_id,parent_external_id,dept_id,status").Order("id").Limit(directory.MaxObjects + 1).Scan(&orgs)
	if len(users) > directory.MaxObjects || len(orgs) > directory.MaxObjects {
		return nil, nil, directory.ErrIncomplete
	}
	return users, orgs, err
}
func buildIdentityPlan(snap directory.Snapshot, users []entity.AdminExternalIdentity, orgs []entity.AdminIdentityOrgUnit, cfg directory.Config) ([]model.IdentitySyncItem, int, int) {
	items := []model.IdentitySyncItem{}
	known := map[string]entity.AdminExternalIdentity{}
	seen := map[string]bool{}
	revoked, active := 0, 0
	for _, u := range users {
		known[u.ExternalId] = u
		if u.UserId > 0 && u.Status == "active" {
			active++
		}
	}
	for _, u := range snap.Users {
		seen[u.ID] = true
		old, exists := known[u.ID]
		action, reason := "create", ""
		if exists {
			action = "update"
		}
		if !u.Eligible(cfg) && !cfg.DataOnly() {
			action = "revoke"
			reason = "账号停用或不在准入范围"
		}
		if old.Status == "revoked" || old.Status == "conflict" {
			action = "skip"
			reason = "需要人工绑定或重新准入"
		}
		if cfg.DataOnly() {
			reason = "仅同步员工记录，后台登录及权限保持不变"
			if !u.Active {
				reason = "同步已停用或离职的员工记录，后台登录及权限保持不变"
			}
		}
		if action == "revoke" && old.UserId > 0 && old.Status == "active" {
			revoked++
		}
		items = append(items, model.IdentitySyncItem{ObjectType: "user", ExternalId: u.ID, Name: u.Name, Action: action, Reason: reason})
	}
	for _, u := range users {
		if !seen[u.ExternalId] && u.Status == "active" {
			if u.UserId > 0 {
				revoked++
			}
			items = append(items, model.IdentitySyncItem{ObjectType: "user", ExternalId: u.ExternalId, Name: u.DisplayName, Action: "revoke", Reason: "完整目录中已不存在"})
		}
	}
	knownOrg := map[string]bool{}
	for _, d := range orgs {
		knownOrg[d.ExternalId] = true
	}
	seenOrg := map[string]bool{}
	for _, d := range snap.OrderedDepartments() {
		seenOrg[d.ID] = true
		action := "create"
		if knownOrg[d.ID] {
			action = "update"
		}
		reason := ""
		if d.Disabled {
			reason = "来源部门已停用，保留结构并同步停用状态"
		}
		items = append(items, model.IdentitySyncItem{ObjectType: "department", ExternalId: d.ID, Name: d.Name, Action: action, Reason: reason})
	}
	for _, d := range orgs {
		if !seenOrg[d.ExternalId] {
			items = append(items, model.IdentitySyncItem{ObjectType: "department", ExternalId: d.ExternalId, Action: "revoke", Reason: "目录部门已移除，保留本地历史结构并停用"})
		}
	}
	return items, revoked, active
}

func annotateIdentityPlanTx(ctx context.Context, tx gdb.TX, snap directory.Snapshot, known []entity.AdminExternalIdentity, create bool, mappings []model.IdentityMapping, items []model.IdentitySyncItem) error {
	bound := map[string]bool{}
	for _, u := range known {
		bound[u.ExternalId] = u.UserId > 0
	}
	names := []string{}
	byID := map[string]string{}
	matched := map[string]bool{}
	for _, u := range snap.Users {
		for _, m := range mappings {
			if u.InGroup(m.ExternalGroup) {
				matched[u.ID] = true
			}
		}
		if !bound[u.ID] {
			names = append(names, u.Username)
			byID[u.ID] = u.Username
		}
	}
	if len(names) == 0 {
		return nil
	}
	rows, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: bizctx.TenantID(ctx)}).WhereIn("username", names).Fields("username").Array()
	if err != nil {
		return err
	}
	taken := map[string]bool{}
	for _, r := range rows {
		taken[r.String()] = true
	}
	for i := range items {
		item := &items[i]
		if item.ObjectType != "user" || bound[item.ExternalId] || item.Action == "skip" || item.Action == "revoke" {
			continue
		}
		if !create {
			item.Reason = "仅保存目录身份，需人工绑定后台账号"
		} else if !matched[item.ExternalId] {
			item.Reason = "未匹配角色映射，仅保存目录身份，不创建后台账号"
		} else if taken[byID[item.ExternalId]] {
			item.Action = "conflict"
			item.Reason = "本地用户名冲突，不会自动接管，请人工绑定"
		}
	}
	return nil
}
func (s *sIdentitySource) Apply(ctx context.Context, runID int64) error {
	if err := identityPermission(ctx, "sync"); err != nil {
		return err
	}
	if err := identityPermission(ctx, "mapping"); err != nil {
		return err
	}
	return tenancy.Service().WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error { return applyIdentityRunTx(ctx, tx, runID, false) })
}
func applyIdentityRunTx(ctx context.Context, tx gdb.TX, runID int64, scheduled bool) error {
	if err := LockEmployeeDirectoryTx(ctx, tx); err != nil {
		return err
	}
	tenant := bizctx.TenantID(ctx)
	var run entity.AdminIdentitySyncRun
	if err := dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Where(do.AdminIdentitySyncRun{TenantId: tenant, Id: runID, Status: "ready"}).Fields("id,tenant_id,source_id,source_version,snapshot,created_at").LockUpdate().Scan(&run); err != nil {
		return err
	}
	if run.Id == 0 {
		return identityError("identity.preview_not_found")
	}
	source, err := sourceTx(ctx, tx, run.SourceId, true)
	if err != nil {
		return err
	}
	if source.Status != 1 || source.Version != run.SourceVersion {
		return identityError("identity.preview_requires_enabled")
	}
	if scheduled {
		count, err := dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Where(do.AdminIdentitySyncRun{TenantId: tenant, SourceId: source.Id, SourceVersion: source.Version, Status: "applied"}).Count()
		if err != nil {
			return err
		}
		if count == 0 {
			return identityError("identity.preview_confirm_required")
		}
	}
	if run.CreatedAt == nil || time.Since(run.CreatedAt.Time) > 10*time.Minute {
		return identityError("identity.preview_expired")
	}
	// 之后生成的预览已经应用时，这份预览读到的是更早的目录，应用会覆盖较新的结果。
	newer, err := dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Where(do.AdminIdentitySyncRun{TenantId: tenant, SourceId: source.Id, Status: "applied"}).
		WhereGT("created_at", run.CreatedAt).Count()
	if err != nil {
		return err
	}
	if newer > 0 {
		return identityError("identity.preview_superseded")
	}
	cfg, err := sourceConfig(ctx, source)
	if err != nil {
		return err
	}
	snap, err := identitySnapshot(ctx, run)
	if err != nil {
		return err
	}
	users, orgs, err := identityRowsTx(ctx, tx, source)
	if err != nil {
		return err
	}
	_, revoked, active := buildIdentityPlan(snap, users, orgs, cfg)
	if scheduled && (len(snap.Users) == 0 || active > 0 && revoked*100 > active*source.MaxRevokePercent) {
		return identityError("identity.revoke_threshold_exceeded")
	}
	var orgMap map[string]int64
	if cfg.Organization.Mapped() {
		orgMap, err = applyMappedOrganizationTx(ctx, tx, &source, cfg, snap, orgs)
	} else {
		orgMap, err = applyIdentityDepartmentsTx(ctx, tx, &source, snap, orgs)
	}
	if err != nil {
		return err
	}
	mappings, err := sourceMappingsTx(ctx, tx, source.Id)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	sort.Slice(snap.Users, func(i, j int) bool { return snap.Users[i].ID < snap.Users[j].ID })
	for _, u := range snap.Users {
		seen[u.ID] = true
		if _, err = applyIdentityUserTx(ctx, tx, source, cfg, u, orgMap, mappings, source.AutoCreate); err != nil {
			return err
		}
	}
	for _, old := range users {
		if !seen[old.ExternalId] {
			if err = markEmployeeMissingTx(ctx, tx, old); err != nil {
				return err
			}
			if old.Status == "revoked" {
				continue
			}
			if err = revokeIdentityTx(ctx, tx, tenant, old, "missing", "完整目录中已不存在"); err != nil {
				return err
			}
		}
	}
	if err = dbmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Where(do.AdminIdentitySource{TenantId: tenant, Id: source.Id}).Data(do.AdminIdentitySource{LastSyncAt: gtime.Now(), LastError: ""}).Update()); err != nil {
		return err
	}
	return dbmodel.RequireOne(dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Where(do.AdminIdentitySyncRun{TenantId: tenant, Id: runID, Status: "ready"}).Data(do.AdminIdentitySyncRun{Status: "applied", Snapshot: gjson.New(map[string]any{}), FinishedAt: gtime.Now()}).Update())
}
func applyIdentityDepartmentsTx(ctx context.Context, tx gdb.TX, source *entity.AdminIdentitySource, snap directory.Snapshot, existing []entity.AdminIdentityOrgUnit) (map[string]int64, error) {
	tenant := source.TenantId
	actor := bizctx.UserID(ctx)
	if source.RootDeptId > 0 {
		owner, e := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{TenantId: tenant, Id: source.RootDeptId}).Fields("identity_source_id").Value()
		if e != nil {
			return nil, e
		}
		if owner.Int64() != source.Id {
			source.RootDeptId = 0
		}
	}
	if source.RootDeptId == 0 {
		source.RootDeptId = utility.GenID()
		if err := dbmodel.RequireOne(dao.AdminDept.Ctx(ctx).TX(tx).Data(do.AdminDept{Id: source.RootDeptId, TenantId: tenant, Name: source.Name, Pid: 0, Level: 1, TreePath: "0/", Status: 1, IdentitySourceId: source.Id, CreatedBy: actor}).Insert()); err != nil {
			return nil, err
		}
		if err := dbmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Where(do.AdminIdentitySource{TenantId: tenant, Id: source.Id}).Data(do.AdminIdentitySource{RootDeptId: source.RootDeptId}).Update()); err != nil {
			return nil, err
		}
	}
	rootCount, err := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{TenantId: tenant, Id: source.RootDeptId, IdentitySourceId: source.Id}).Count()
	if err != nil {
		return nil, err
	}
	if rootCount != 1 {
		return nil, identityError("identity.root_dept_deleted")
	}
	if err := dbmodel.RequireOne(dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{TenantId: tenant, Id: source.RootDeptId, IdentitySourceId: source.Id}).Data(do.AdminDept{Name: source.Name, UpdatedBy: actor}).Update()); err != nil {
		return nil, err
	}
	known := map[string]entity.AdminIdentityOrgUnit{}
	ids := map[string]int64{}
	paths := map[string]string{"": fmt.Sprintf("0/%d/", source.RootDeptId)}
	levels := map[string]int{"": 2}
	seen := map[string]bool{}
	for _, d := range existing {
		known[d.ExternalId] = d
	}
	for _, d := range snap.OrderedDepartments() {
		old, exists := known[d.ID]
		id := old.DeptId
		if exists {
			owner, e := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{TenantId: tenant, Id: id}).Fields("identity_source_id").Value()
			if e != nil {
				return nil, e
			}
			if id == 0 || owner.Int64() != source.Id {
				id = utility.GenID()
			}
		}
		if !exists {
			id = utility.GenID()
		}
		parent := source.RootDeptId
		if d.ParentID != "" {
			parent = ids[d.ParentID]
		}
		values := do.AdminDept{Pid: parent, Name: d.Name, Level: levels[d.ParentID], TreePath: paths[d.ParentID], Sort: d.Sort, Status: 1, UpdatedBy: actor}
		orgStatus := "active"
		if d.Disabled {
			values.Status = 2
			orgStatus = "disabled"
		}
		if exists && id == old.DeptId {
			err = dbmodel.RequireOne(dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{TenantId: tenant, Id: id, IdentitySourceId: source.Id}).Data(values).Update())
		} else {
			values.Id = id
			values.TenantId = tenant
			values.IdentitySourceId = source.Id
			values.CreatedBy = actor
			err = dbmodel.RequireOne(dao.AdminDept.Ctx(ctx).TX(tx).Data(values).Insert())
		}
		if err != nil {
			return nil, err
		}
		if exists {
			err = dbmodel.RequireOne(dao.AdminIdentityOrgUnit.Ctx(ctx).TX(tx).Where(do.AdminIdentityOrgUnit{TenantId: tenant, Id: old.Id, SourceId: source.Id}).Data(do.AdminIdentityOrgUnit{ParentExternalId: d.ParentID, ExternalName: d.Name, DeptId: id, Status: orgStatus}).Update())
		} else {
			err = dbmodel.RequireOne(dao.AdminIdentityOrgUnit.Ctx(ctx).TX(tx).Data(do.AdminIdentityOrgUnit{Id: utility.GenID(), TenantId: tenant, SourceId: source.Id, ExternalId: d.ID, ParentExternalId: d.ParentID, ExternalName: d.Name, DeptId: id, Status: orgStatus}).Insert())
		}
		if err != nil {
			return nil, err
		}
		ids[d.ID] = id
		seen[d.ID] = true
		paths[d.ID] = fmt.Sprintf("%s%d/", paths[d.ParentID], id)
		levels[d.ID] = levels[d.ParentID] + 1
	}
	for _, d := range existing {
		if !seen[d.ExternalId] {
			if _, err = dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{TenantId: tenant, Id: d.DeptId, IdentitySourceId: source.Id}).Data(do.AdminDept{Status: 2}).Update(); err != nil {
				return nil, err
			}
			if _, err = dao.AdminIdentityOrgUnit.Ctx(ctx).TX(tx).Where(do.AdminIdentityOrgUnit{TenantId: tenant, Id: d.Id, SourceId: source.Id}).Data(do.AdminIdentityOrgUnit{Status: "missing"}).Update(); err != nil {
				return nil, err
			}
		}
	}
	if err = EnsureDeptCapacityTx(ctx, tx, tenant); err != nil {
		return nil, err
	}
	return ids, nil
}
func revokeIdentityTx(ctx context.Context, tx gdb.TX, tenant string, row entity.AdminExternalIdentity, status, reason string) error {
	if err := dbmodel.RequireOne(dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Where(do.AdminExternalIdentity{TenantId: tenant, Id: row.Id, SourceId: row.SourceId}).Data(do.AdminExternalIdentity{Status: status, Reason: reason, ValidUntil: gtime.Now()}).Update()); err != nil {
		return err
	}
	if _, err := dao.AdminIdentityRoleGrant.Ctx(ctx).TX(tx).Where(do.AdminIdentityRoleGrant{TenantId: tenant, IdentityId: row.Id}).Delete(); err != nil {
		return err
	}
	if row.UserId > 0 {
		return BumpAdminSessionVersionTx(ctx, tx, tenant, row.UserId)
	}
	return nil
}
func applyIdentityUserTx(ctx context.Context, tx gdb.TX, source entity.AdminIdentitySource, cfg directory.Config, u directory.User, orgMap map[string]int64, mappings []model.IdentityMapping, create bool) (int64, error) {
	if err := u.Validate(); err != nil {
		return 0, err
	}
	if err := LockEmployeeDirectoryTx(ctx, tx); err != nil {
		return 0, err
	}
	validUntil := time.Now().Add(time.Duration(source.StaleSeconds) * time.Second)
	if u.SessionNotOnOrAfter > 0 {
		deadline := time.Unix(u.SessionNotOnOrAfter, 0)
		if !deadline.After(time.Now()) {
			return 0, directory.ErrCredentials
		}
		if deadline.Before(validUntil) {
			validUntil = deadline
		}
	}
	tenant := source.TenantId
	var old entity.AdminExternalIdentity
	err := identityOptional(dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Where(do.AdminExternalIdentity{TenantId: tenant, SourceId: source.Id, ExternalId: u.ID}).Fields("id,source_id,user_id,status,username,employee_id").LockUpdate().Scan(&old))
	if err != nil {
		return 0, err
	}
	if !(directory.Config{Kind: source.Kind}).LoginOnly() {
		if err = persistDirectoryEmployeeTx(ctx, tx, source, &old, u, orgMap); err != nil {
			return 0, err
		}
		if (directory.Config{Kind: source.Kind}).DataOnly() {
			return 0, nil
		}
	}
	if old.Status == "revoked" || old.Status == "conflict" {
		return 0, nil
	}
	if old.Id == 0 {
		old.Id = utility.GenID()
		old.SourceId = source.Id
		old.Status = "active"
		if err = dbmodel.RequireOne(dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Data(do.AdminExternalIdentity{Id: old.Id, TenantId: tenant, SourceId: source.Id, ExternalId: u.ID, Username: u.Username, DisplayName: u.Name, Status: "active"}).Insert()); err != nil {
			return 0, err
		}
	}
	if !u.Eligible(cfg) {
		return 0, revokeIdentityTx(ctx, tx, tenant, old, "disabled", "账号停用或不在准入范围")
	}
	var account entity.AdminUser
	var previousRoles []int64
	var nextRoles []int64
	for _, m := range mappings {
		if u.InGroup(m.ExternalGroup) {
			nextRoles = append(nextRoles, m.RoleId)
		}
	}
	if old.UserId > 0 {
		if err = identityOptional(dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: old.UserId}).Fields("id,username,identity_source_id,dept_id").LockUpdate().Scan(&account)); err != nil {
			return 0, err
		}
		if account.Id == 0 || account.IdentitySourceId != source.Id {
			return 0, revokeIdentityTx(ctx, tx, tenant, old, "revoked", "本地账号已删除或已解除绑定")
		}
		grants, err := dao.AdminIdentityRoleGrant.Ctx(ctx).TX(tx).Where(do.AdminIdentityRoleGrant{TenantId: tenant, IdentityId: old.Id}).Fields("role_id").Array()
		if err != nil {
			return 0, err
		}
		for _, r := range grants {
			previousRoles = append(previousRoles, r.Int64())
		}
	}
	if old.EmployeeId > 0 && old.UserId == 0 {
		count, e := dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, Id: old.EmployeeId, MergedIntoId: 0}).WhereNotNull("user_id").Count()
		if e != nil {
			return 0, e
		}
		if count > 0 {
			create = false
		}
	}
	newAccount := false
	if old.UserId == 0 && create && len(nextRoles) > 0 {
		count, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Username: u.Username}).Count()
		if err != nil {
			return 0, err
		}
		if count > 0 {
			return 0, revokeIdentityTx(ctx, tx, tenant, old, "conflict", "本地用户名冲突，请人工绑定或更名")
		}
		if err := EnsureUserQuotaAvailableTx(ctx, tx, tenant, 1); err != nil {
			return 0, err
		}
		account.Id = utility.GenID()
		account.Username = u.Username
		account.IdentitySourceId = source.Id
		if err = dbmodel.RequireOne(dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{Id: account.Id, TenantId: tenant, Username: u.Username, RealName: u.Name, Email: u.Email, Phone: u.Phone, IdentitySourceId: source.Id, LocalLoginEnabled: false, Status: 1, CreatedBy: bizctx.UserID(ctx)}).Insert()); err != nil {
			return 0, err
		}
		if err = bindEmployeeAccountTx(ctx, tx, old.EmployeeId, account.Id, true); err != nil {
			return 0, err
		}
		old.UserId = account.Id
		newAccount = true
	}
	if old.UserId > 0 {
		// Existing authorization departments are managed explicitly; multi-membership never expands scope.
		dept := account.DeptId
		if newAccount {
			value, e := dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, Id: old.EmployeeId, MergedIntoId: 0}).Fields("primary_dept_id").Value()
			if e != nil {
				return 0, e
			}
			dept = value.Int64()
		}
		if cfg.LoginOnly() {
			dept = account.DeptId
		}
		profile := do.AdminUser{DeptId: dept, UpdatedBy: bizctx.UserID(ctx)}
		if u.ProfileFields == nil || u.ProfileFields["name"] {
			profile.RealName = u.Name
		}
		if u.ProfileFields == nil || u.ProfileFields["email"] {
			profile.Email = u.Email
		}
		if u.ProfileFields == nil || u.ProfileFields["phone"] {
			profile.Phone = u.Phone
		}
		if err = dbmodel.RequireOne(dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: old.UserId, IdentitySourceId: source.Id}).Data(profile).Update()); err != nil {
			return 0, err
		}
		if dept != account.DeptId || !sameInt64Set(previousRoles, nextRoles) {
			if err = BumpAdminSessionVersionTx(ctx, tx, tenant, old.UserId); err != nil {
				return 0, err
			}
		}
	}
	// Only a verified login or live directory read extends validity. Revoked bindings are never resurrected here.
	values := do.AdminExternalIdentity{Username: u.Username, DisplayName: u.Name, Status: "active", Reason: "", SourceVersion: source.Version, VerifiedAt: gtime.Now(), ValidUntil: gtime.New(validUntil)}
	if old.UserId > 0 {
		values.UserId = old.UserId
	}
	if err = dbmodel.RequireOne(dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Where(do.AdminExternalIdentity{TenantId: tenant, Id: old.Id, SourceId: source.Id}).Data(values).Update()); err != nil {
		return 0, err
	}
	if _, err = dao.AdminIdentityRoleGrant.Ctx(ctx).TX(tx).Where(do.AdminIdentityRoleGrant{TenantId: tenant, IdentityId: old.Id}).Delete(); err != nil {
		return 0, err
	}
	if old.UserId > 0 {
		for _, m := range mappings {
			if u.InGroup(m.ExternalGroup) {
				if err = dbmodel.RequireOne(dao.AdminIdentityRoleGrant.Ctx(ctx).TX(tx).Data(do.AdminIdentityRoleGrant{Id: utility.GenID(), TenantId: tenant, SourceId: source.Id, IdentityId: old.Id, MappingId: m.ID, UserId: old.UserId, RoleId: m.RoleId}).Insert()); err != nil {
					return 0, err
				}
			}
		}
	}
	return old.UserId, nil
}
