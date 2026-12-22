package flowcenter

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/util/gconv"
	"github.com/lib/pq"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	fm "vogo/internal/model/flowcenter"
	notificationservice "vogo/internal/service/notification"
	notificationinbox "vogo/internal/service/notification/inbox"
	systemaccess "vogo/internal/service/system/access"
	systemconfig "vogo/internal/service/system/config"
	"vogo/utility/snowflake"
	"vogo/utility/viewtime"
)

type Service struct{}

func New() *Service { return &Service{} }

// 流程表上的唯一约束名（见 manifest/sql/shared.sql）。
const (
	flowDefinitionCodeConstraint    = "flow_definition_tenant_id_code_key"
	flowInstanceBusinessActiveIndex = "flow_instance_business_active_idx"
)

// uniqueConstraint 返回唯一约束冲突的约束名；不是唯一冲突时返回空串。
// 先查后写挡不住并发的两次提交，后到的一次撞上约束时要换成用户看得懂的提示，不能抛出数据库原始报错。
func uniqueConstraint(err error) string {
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == "23505" {
		return pqErr.Constraint
	}
	return ""
}

func optional(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	return err
}
func one(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return conflict()
	}
	return nil
}
func require(ctx context.Context, codes ...string) error {
	if bizctx.TenantID(ctx) == "" || bizctx.UserID(ctx) <= 0 {
		return forbidden()
	}
	ok, err := systemaccess.HasAnyAccessCode(ctx, bizctx.UserID(ctx), codes)
	if err != nil {
		return err
	}
	if !ok {
		return forbidden()
	}
	return nil
}
func transaction(ctx context.Context, fn func(context.Context, gdb.TX) error) error {
	return tenancy.WithTenantContext(ctx, bizctx.TenantID(ctx), fn)
}

// inValidPeriod 判断账号、角色此刻在有效期内。
const inValidPeriod = "(valid_from IS NULL OR valid_from<=NOW()) AND (valid_until IS NULL OR valid_until>=NOW())"

func userQuery(ctx context.Context, tx gdb.TX) *gdb.Model {
	return dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: bizctx.TenantID(ctx), Status: 1}).Where(inValidPeriod)
}
func roleQuery(ctx context.Context, tx gdb.TX) *gdb.Model {
	return dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: bizctx.TenantID(ctx), Status: 1}).Where(inValidPeriod)
}

// requireHandlerTx 要求接收人有「办理流程任务」权限：转交或委托给没有这个权限的人，任务到了他手里也办不了，
// 只能等管理员终止流程。
func requireHandlerTx(ctx context.Context, tx gdb.TX, userID int64) error {
	ok, err := systemaccess.UserHasAnyAccessCodeTx(ctx, tx, bizctx.TenantID(ctx), userID, []string{handleTaskCode})
	if err != nil {
		return err
	}
	if !ok {
		return invalid("flow.target_cannot_handle")
	}
	return nil
}

// findUserTx 查有效的账号，没有时返回的 Id 为 0。
func findUserTx(ctx context.Context, tx gdb.TX, id int64, lock bool) (entity.AdminUser, error) {
	var u entity.AdminUser
	q := userQuery(ctx, tx).Where("id", id).Fields("id,username,real_name,dept_id")
	if lock {
		q = q.Lock(gdb.LockForShare)
	}
	return u, optional(q.Scan(&u))
}

// userTx 查当前操作人的账号，已失效时按无权操作处理。
func userTx(ctx context.Context, tx gdb.TX, id int64, lock bool) (entity.AdminUser, error) {
	u, err := findUserTx(ctx, tx, id, lock)
	if err == nil && u.Id == 0 {
		err = forbidden()
	}
	return u, err
}
func userName(u entity.AdminUser) string {
	if u.RealName != "" {
		return u.RealName
	}
	return u.Username
}
func bounds(q fm.Query) (int, int) {
	p, n := q.Page, q.PageSize
	if p < 1 {
		p = 1
	}
	if n < 1 {
		n = 20
	}
	if n > 100 {
		n = 100
	}
	return p, n
}
func parseConfig(raw *gjson.Json) (fm.Config, error) {
	var c fm.Config
	if raw == nil {
		return c, invalid("flow.config_missing")
	}
	err := raw.Scan(&c)
	return c, err
}

// 列表不显示草稿，一份草稿最大 128 KB，只在查单个定义时读。
const definitionListFields = "id,code,name,category,description,enabled,revision,published_version_id,updated_at"
const definitionFields = definitionListFields + ",draft"
const instanceFields = "i.id,i.definition_id,i.version,i.flow_name,i.number,i.title,i.initiator_id,i.initiator_name,i.dept_id,i.business_key,i.priority,i.status,i.step_index,i.round,i.revision,i.created_at,i.ended_at"

// Launch grants remain effective only while the same-tenant role and membership are active.
func launchFilter(q *gdb.Model, ctx context.Context) *gdb.Model {
	// flow_definition has no deleted_at column. Each role relation below explicitly
	// filters its own soft-deleted rows, without ORM predicates on the outer table.
	return q.Unscoped().Where(`EXISTS(SELECT 1 FROM flow_definition_role fr JOIN `+consts.EffectiveUserRolesSQL+` ur ON ur.tenant_id=fr.tenant_id AND ur.role_id=fr.role_id JOIN admin_role r ON r.tenant_id=fr.tenant_id AND r.id=fr.role_id AND r.deleted_at IS NULL AND r.status=1 AND (r.valid_from IS NULL OR r.valid_from<=NOW()) AND (r.valid_until IS NULL OR r.valid_until>=NOW()) WHERE fr.tenant_id=d.tenant_id AND fr.definition_id=d.id AND ur.user_id=?)`, bizctx.UserID(ctx))
}
func (s *Service) Definitions(ctx context.Context, q fm.Query) (items []fm.Definition, total int, err error) {
	items = []fm.Definition{}
	code := "flow:definition:list"
	if q.View == "start" {
		code = "flow:start"
	}
	if err = require(ctx, code); err != nil {
		return
	}
	err = transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		m := dao.FlowDefinition.Ctx(ctx).TX(tx).As("d").Where("d.tenant_id", bizctx.TenantID(ctx))
		fields, name, category := "d."+strings.ReplaceAll(definitionListFields, ",", ",d."), "d.name", "d.category"
		if q.View == "start" {
			// 发起目录按正在使用的发布版显示和搜索名称、分类：草稿改了名还没发布时，发起人不该看到。
			m = launchFilter(m.InnerJoin(dao.FlowVersion.Table()+" v", "v.tenant_id=d.tenant_id AND v.id=d.published_version_id").Where("d.enabled", true), ctx)
			fields = strings.NewReplacer(name, "v.name", category, "v.category").Replace(fields)
			name, category = "v.name", "v.category"
		}
		if q.Keyword != "" {
			m = m.Where("("+name+" ILIKE ? OR d.code ILIKE ?)", pgmodel.LikeContains(q.Keyword), pgmodel.LikeContains(q.Keyword))
		}
		if q.Category != "" {
			m = m.Where(category, q.Category)
		}
		if q.Status == "enabled" {
			m = m.Where("d.enabled", true)
		} else if q.Status == "disabled" {
			m = m.Where("d.enabled", false)
		}
		var e error
		total, e = m.Count()
		if e != nil {
			return e
		}
		p, n := bounds(q)
		var rows []entity.FlowDefinition
		if e = m.Fields(fields).Order(listfilter.Order(ctx, "flowDefinition", "d.", "d.updated_at DESC, d.id DESC")).Page(p, n).Scan(&rows); e != nil {
			return e
		}
		for _, r := range rows {
			items = append(items, fm.Definition{ID: r.Id, Code: r.Code, Name: r.Name, Category: r.Category, Description: r.Description, Enabled: r.Enabled, Revision: r.Revision, PublishedVersionID: r.PublishedVersionId, UpdatedAt: viewtime.Format(r.UpdatedAt)})
		}
		return nil
	})
	return
}
func (s *Service) Definition(ctx context.Context, id int64, launch bool) (out fm.Definition, versions []fm.Version, err error) {
	code := "flow:definition:list"
	if launch {
		code = "flow:start"
	}
	if err = require(ctx, code); err != nil {
		return
	}
	versions = []fm.Version{}
	err = transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		m := dao.FlowDefinition.Ctx(ctx).TX(tx).As("d").Where("d.tenant_id", bizctx.TenantID(ctx)).Where("d.id", id)
		if launch {
			m = launchFilter(m.Where("d.enabled", true).WhereGT("d.published_version_id", 0), ctx)
		}
		var row entity.FlowDefinition
		if e := optional(m.Fields("d." + strings.ReplaceAll(definitionFields, ",", ",d.")).Scan(&row)); e != nil {
			return e
		}
		if row.Id == 0 {
			return forbidden()
		}
		out = fm.Definition{ID: row.Id, Code: row.Code, Name: row.Name, Category: row.Category, Description: row.Description, Enabled: row.Enabled, Revision: row.Revision, PublishedVersionID: row.PublishedVersionId, UpdatedAt: viewtime.Format(row.UpdatedAt)}
		var e error
		out.Config, e = parseConfig(row.Draft)
		if e != nil {
			return e
		}
		if !launch {
			ids, e := dao.FlowDefinitionRole.Ctx(ctx).TX(tx).Where(do.FlowDefinitionRole{TenantId: bizctx.TenantID(ctx), DefinitionId: id}).Fields("role_id").Order("role_id").Limit(100).Array()
			if e != nil {
				return e
			}
			out.RoleIDs = []string{}
			for _, v := range ids {
				out.RoleIDs = append(out.RoleIDs, v.String())
			}
		}
		var vv []entity.FlowVersion
		v := dao.FlowVersion.Ctx(ctx).TX(tx).Where(do.FlowVersion{TenantId: bizctx.TenantID(ctx), DefinitionId: id})
		if launch {
			v = v.Where("id", row.PublishedVersionId)
		}
		if e = v.Fields("id,version,name,category,config,created_at").OrderDesc("version").Limit(100).Scan(&vv); e != nil {
			return e
		}
		for _, r := range vv {
			c, e := parseConfig(r.Config)
			if e != nil {
				return e
			}
			versions = append(versions, fm.Version{ID: r.Id, Version: r.Version, Name: r.Name, Config: c, CreatedAt: viewtime.Format(r.CreatedAt)})
			if launch {
				out.Config = c
				out.Name = r.Name
				out.Category = r.Category
			}
		}
		if launch && len(vv) != 1 {
			return invalid("flow.published_version_missing_contact")
		}
		return nil
	})
	return
}

// stepTargets 返回节点在用的处理人编号。处理人来源从「指定用户」改成「角色成员」后，原来选的用户还留在配置里，但页面上看不到，
// 不能再按它们核对。
func stepTargets(step fm.Step) (users, roles []string) {
	switch step.AssigneeType {
	case "users":
		return step.UserIDs, nil
	case "roles":
		return nil, step.RoleIDs
	}
	return nil, nil
}
func validateReferences(ctx context.Context, tx gdb.TX, c fm.Config, grants []int64) error {
	users := map[int64]bool{}
	roles := map[int64]bool{}
	for _, id := range grants {
		roles[id] = true
	}
	for _, step := range c.Steps {
		stepUsers, stepRoles := stepTargets(step)
		u, e := positiveIDs(stepUsers)
		if e != nil {
			return e
		}
		r, e := positiveIDs(stepRoles)
		if e != nil {
			return e
		}
		for _, id := range u {
			users[id] = true
		}
		for _, id := range r {
			roles[id] = true
		}
	}
	for _, kind := range []string{"users", "roles"} {
		set := users
		if kind == "roles" {
			set = roles
		}
		ids := []int64{}
		for id := range set {
			ids = append(ids, id)
		}
		if len(ids) == 0 {
			continue
		}
		m := userQuery(ctx, tx)
		if kind == "roles" {
			m = roleQuery(ctx, tx)
		}
		rows, e := m.WhereIn("id", ids).Fields("id").Order("id").Lock(gdb.LockForShare).All()
		if e != nil {
			return e
		}
		if len(rows) != len(ids) {
			return invalid("flow.targets_inactive")
		}
	}
	return nil
}

// requireApproversTx 发布时核对审批节点指定的用户都有「办理流程任务」权限：没有权限的人收到待办也办不了，流程会停在他那里。
// 按角色指定的不在这里核对，成员和权限随时会变，由派待办时和流程体检处理。
func requireApproversTx(ctx context.Context, tx gdb.TX, c fm.Config) error {
	approvers := []string{}
	for _, step := range c.Steps {
		if step.Kind == "approval" {
			users, _ := stepTargets(step)
			approvers = append(approvers, users...)
		}
	}
	handlers, e := handlersTx(ctx, tx, approvers)
	if e != nil {
		return e
	}
	for _, step := range c.Steps {
		if users, _ := stepTargets(step); step.Kind == "approval" && !containsAll(handlers, users) {
			return invalid("flow.approver_cannot_handle", i18n.Params{"step": step.Name})
		}
	}
	return nil
}

// requireStepSizesTx 发布时核对按角色指定的节点没有超过人数上限：超过时审批会停住，抄送一个人也发不出去。
func requireStepSizesTx(ctx context.Context, tx gdb.TX, c fm.Config) error {
	for _, step := range c.Steps {
		crowded, e := crowdedTx(ctx, tx, step)
		if e != nil {
			return e
		}
		if crowded {
			return invalid("flow.step_too_many_people", i18n.Params{"step": step.Name})
		}
	}
	return nil
}

// handlersTx 返回给定用户里能办理流程任务的：账号有效，并有「办理流程任务」权限。编号用十进制字符串，和流程配置里的写法一致。
func handlersTx(ctx context.Context, tx gdb.TX, users []string) (map[string]bool, error) {
	if len(users) == 0 {
		return map[string]bool{}, nil
	}
	return idSet(withHandlePermission(ctx, tx, userQuery(ctx, tx)).WhereIn("id", users).Fields("id"))
}

// idSet 把只选一列编号的查询结果放进集合，键是十进制编号。
func idSet(query *gdb.Model) (map[string]bool, error) {
	values, e := query.Array()
	if e != nil {
		return nil, e
	}
	set := make(map[string]bool, len(values))
	for _, value := range values {
		set[value.String()] = true
	}
	return set, nil
}

func containsAll(set map[string]bool, ids []string) bool {
	return !slices.ContainsFunc(ids, func(id string) bool { return !set[id] })
}

func (s *Service) CreateDefinition(ctx context.Context, in fm.DefinitionCreateInput) (id int64, err error) {
	if err = require(ctx, "flow:definition:manage"); err != nil {
		return
	}
	if !keyPattern.MatchString(in.Code) || strings.TrimSpace(in.Name) == "" || len([]rune(in.Name)) > 128 || len([]rune(in.Description)) > 1000 || len([]rune(in.Category)) > 80 {
		return 0, invalid("flow.definition_invalid")
	}
	raw := gjson.New(in.Config)
	if len(raw.MustToJson()) > 128*1024 || len(in.Config.Fields) > 50 || len(in.Config.Steps) > 50 {
		return 0, invalid("flow.draft_too_large")
	}
	roles, e := positiveIDs(in.RoleIDs)
	if e != nil {
		return 0, e
	}
	err = transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		tenant := bizctx.TenantID(ctx)

		if e := validateReferences(ctx, tx, in.Config, roles); e != nil {
			return e
		}
		data := do.FlowDefinition{Code: in.Code, Name: strings.TrimSpace(in.Name), Category: in.Category, Description: in.Description, Enabled: in.Enabled, Draft: raw, UpdatedBy: bizctx.UserID(ctx)}

		id = snowflake.GenID()
		data.Id = id
		data.TenantId = tenant
		data.CreatedBy = bizctx.UserID(ctx)
		if _, e := dao.FlowDefinition.Ctx(ctx).TX(tx).Data(data).Insert(); e != nil {
			if uniqueConstraint(e) == flowDefinitionCodeConstraint {
				return invalid("flow.definition_code_exists")
			}
			return e
		}

		for _, r := range roles {
			if _, e := dao.FlowDefinitionRole.Ctx(ctx).TX(tx).Data(do.FlowDefinitionRole{Id: snowflake.GenID(), TenantId: tenant, DefinitionId: id, RoleId: r}).Insert(); e != nil {
				return e
			}
		}
		return nil
	})
	return
}

func (s *Service) UpdateDefinition(ctx context.Context, in fm.DefinitionUpdateInput) (id int64, err error) {
	if in.ID <= 0 {
		return 0, inputerror.Invalid("common.id_required")
	}
	if err = require(ctx, "flow:definition:manage"); err != nil {
		return
	}
	if !keyPattern.MatchString(in.Code) || strings.TrimSpace(in.Name) == "" || len([]rune(in.Name)) > 128 || len([]rune(in.Description)) > 1000 || len([]rune(in.Category)) > 80 {
		return 0, invalid("flow.definition_invalid")
	}
	raw := gjson.New(in.Config)
	if len(raw.MustToJson()) > 128*1024 || len(in.Config.Fields) > 50 || len(in.Config.Steps) > 50 {
		return 0, invalid("flow.draft_too_large")
	}
	roles, e := positiveIDs(in.RoleIDs)
	if e != nil {
		return 0, e
	}
	err = transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		tenant := bizctx.TenantID(ctx)
		id = in.ID

		var d entity.FlowDefinition
		if e := optional(dao.FlowDefinition.Ctx(ctx).TX(tx).Where(do.FlowDefinition{TenantId: tenant, Id: id}).Fields("id,revision").LockUpdate().Scan(&d)); e != nil {
			return e
		}
		if d.Id == 0 {
			return forbidden()
		}
		if d.Revision != in.Revision {
			return conflict()
		}

		// 停用的流程不核对引用：审批人离职后要能先把流程停掉；重新启用、发布时照样核对。
		if in.Enabled {
			if e := validateReferences(ctx, tx, in.Config, roles); e != nil {
				return e
			}
		}
		data := do.FlowDefinition{Code: in.Code, Name: strings.TrimSpace(in.Name), Category: in.Category, Description: in.Description, Enabled: in.Enabled, Draft: raw, UpdatedBy: bizctx.UserID(ctx)}

		data.Revision = in.Revision + 1
		if e := one(dao.FlowDefinition.Ctx(ctx).TX(tx).Where(do.FlowDefinition{TenantId: tenant, Id: id, Revision: in.Revision}).Data(data).Update()); e != nil {
			if uniqueConstraint(e) == flowDefinitionCodeConstraint {
				return invalid("flow.definition_code_exists")
			}
			return e
		}

		if _, e := dao.FlowDefinitionRole.Ctx(ctx).TX(tx).Where(do.FlowDefinitionRole{TenantId: tenant, DefinitionId: id}).Delete(); e != nil {
			return e
		}
		for _, r := range roles {
			if _, e := dao.FlowDefinitionRole.Ctx(ctx).TX(tx).Data(do.FlowDefinitionRole{Id: snowflake.GenID(), TenantId: tenant, DefinitionId: id, RoleId: r}).Insert(); e != nil {
				return e
			}
		}
		return nil
	})
	return
}
func (s *Service) Publish(ctx context.Context, id int64, revision int) error {
	if e := require(ctx, "flow:definition:publish"); e != nil {
		return e
	}
	return transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		tenant := bizctx.TenantID(ctx)
		var d entity.FlowDefinition
		if e := optional(dao.FlowDefinition.Ctx(ctx).TX(tx).Where(do.FlowDefinition{TenantId: tenant, Id: id}).Fields(definitionFields).LockUpdate().Scan(&d)); e != nil {
			return e
		}
		if d.Id == 0 {
			return forbidden()
		}
		if d.Revision != revision {
			return conflict()
		}
		c, e := parseConfig(d.Draft)
		if e != nil {
			return e
		}
		if e = validateConfig(c); e != nil {
			return e
		}
		if e = validateReferences(ctx, tx, c, nil); e != nil {
			return e
		}
		if e = requireApproversTx(ctx, tx, c); e != nil {
			return e
		}
		if e = requireStepSizesTx(ctx, tx, c); e != nil {
			return e
		}
		v, e := dao.FlowVersion.Ctx(ctx).TX(tx).Where(do.FlowVersion{TenantId: tenant, DefinitionId: id}).Fields("version").OrderDesc("version").Value()
		if e != nil {
			return e
		}
		version := v.Int() + 1
		vid := snowflake.GenID()
		if _, e = dao.FlowVersion.Ctx(ctx).TX(tx).Data(do.FlowVersion{Id: vid, TenantId: tenant, DefinitionId: id, Version: version, Name: d.Name, Category: d.Category, Config: d.Draft, CreatedBy: bizctx.UserID(ctx)}).Insert(); e != nil {
			return e
		}
		if e = one(dao.FlowDefinition.Ctx(ctx).TX(tx).Where(do.FlowDefinition{TenantId: tenant, Id: id, Revision: revision}).Data(do.FlowDefinition{PublishedVersionId: vid, Revision: revision + 1, UpdatedBy: bizctx.UserID(ctx)}).Update()); e != nil {
			return e
		}
		// Instances carry their immutable form/node snapshots. Keep the latest
		// 100 published definitions without changing or interrupting older runs.
		if version > 100 {
			old, e := dao.FlowVersion.Ctx(ctx).TX(tx).Where(do.FlowVersion{TenantId: tenant, DefinitionId: id}).WhereLTE("version", version-100).Fields("id").Order("version").Limit(100).Array()
			if e != nil {
				return e
			}
			if len(old) > 0 {
				result, e := dao.FlowVersion.Ctx(ctx).TX(tx).Where(do.FlowVersion{TenantId: tenant, DefinitionId: id}).WhereIn("id", old).Delete()
				if e != nil {
					return e
				}
				n, e := result.RowsAffected()
				if e != nil {
					return e
				}
				if n != int64(len(old)) {
					return conflict()
				}
			}
		}
		return nil
	})
}

// Options 供页面选择用户或角色，按关键字返回前 100 个有效的。传 ids 时改为按编号回显已选的（最多 100 个），
// 不看关键字，已失效的也返回并标出来，好让人知道该换掉谁。
func (s *Service) Options(ctx context.Context, kind, keyword string, ids []string) (items []fm.Option, err error) {
	items = []fm.Option{}
	if err = require(ctx, "flow:definition:list", "flow:definition:manage", "flow:task:handle", "flow:instance:manage"); err != nil {
		return
	}
	err = transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if kind == "roles" {
			if e := require(ctx, "flow:definition:list", "flow:definition:manage"); e != nil {
				return e
			}
		}
		if len(ids) > 0 {
			return selectedOptionsTx(ctx, tx, kind, ids, &items)
		}
		m := userQuery(ctx, tx).Fields("id," + userNameColumn)
		if kind == "roles" {
			m = roleQuery(ctx, tx).Fields("id,name")
		}
		if keyword != "" {
			if kind == "roles" {
				m = m.Where("name ILIKE ?", pgmodel.LikeContains(keyword))
			} else {
				m = m.Where("(username ILIKE ? OR real_name ILIKE ?)", pgmodel.LikeContains(keyword), pgmodel.LikeContains(keyword))
			}
		}
		return m.Order("id").Limit(100).Scan(&items)
	})
	return
}

const userNameColumn = "COALESCE(NULLIF(real_name,''),username) AS name"

func selectedOptionsTx(ctx context.Context, tx gdb.TX, kind string, ids []string, items *[]fm.Option) error {
	selected, e := positiveIDs(ids)
	if e != nil {
		return e
	}
	const inactiveColumn = "NOT (status=1 AND " + inValidPeriod + ") AS inactive"
	m := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: bizctx.TenantID(ctx)}).Fields("id," + userNameColumn + "," + inactiveColumn)
	if kind == "roles" {
		m = dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: bizctx.TenantID(ctx)}).Fields("id,name," + inactiveColumn)
	}
	return m.WhereIn("id", selected).Order("id").Scan(items)
}

// configTx 在流程事务里读本租户的流程运行参数（系统配置「流程中心」分组）；没有设置的用配置定义里的默认值。
func configTx(ctx context.Context, tx gdb.TX) (fm.Runtime, error) {
	tenant, config := bizctx.TenantID(ctx), configSvc
	number := func(key string) int {
		def, _ := systemconfig.DefinitionFor(key)
		return config.RuntimeIntForTenantTx(ctx, tx, tenant, key, gconv.Int(def.Default))
	}
	flag := func(key string) bool {
		def, _ := systemconfig.DefinitionFor(key)
		return config.RuntimeBoolForTenantTx(ctx, tx, tenant, key, def.Default == "true")
	}
	return fm.Runtime{
		Enabled:         flag(systemconfig.FlowEnabledKey),
		MaxActive:       number(systemconfig.FlowMaxActiveKey),
		DefaultDueHours: number(systemconfig.FlowDefaultDueHoursKey),
		ReminderMinutes: number(systemconfig.FlowReminderMinutesKey),
		// 流程事件按日志对待：存着的保留天数低于下限时按下限算，见 systemconfig.RetentionDays。
		HistoryDays:    systemconfig.RetentionDays(systemconfig.FlowHistoryDaysKey, number(systemconfig.FlowHistoryDaysKey), 180),
		TimeoutEnabled: flag(systemconfig.FlowTimeoutEnabledKey),
	}, nil
}

// eventTx 写一条当前用户的操作记录，comment 是他填写的意见；系统记录用 systemEventTx。
func eventTx(ctx context.Context, tx gdb.TX, i entity.FlowInstance, task int64, action, comment, key, hash string) error {
	u, e := userTx(ctx, tx, bizctx.UserID(ctx), false)
	if e != nil {
		return e
	}
	_, e = dao.FlowEvent.Ctx(ctx).TX(tx).Data(do.FlowEvent{Id: snowflake.GenID(), TenantId: i.TenantId, InstanceId: i.Id, TaskId: task, ActorId: u.Id, ActorName: userName(u), Action: action, Comment: comment, RequestKey: key, RequestHash: hash}).Insert()
	return e
}

// notifyTx 给流程相关的人写一条系统站内信，标题和正文是 flow.inbox_* 编码，读出时按查看人的语言渲染。
func notifyTx(ctx context.Context, tx gdb.TX, i entity.FlowInstance, user int64, key string, text notificationinbox.SystemText) error {
	// A deleted/inactive historical recipient must not prevent a state transition.
	count, e := userQuery(ctx, tx).Where("id", user).Count()
	if e != nil || count == 0 {
		return e
	}
	sourceKey := "flow:" + strconv.FormatInt(i.Id, 10) + ":" + fingerprint(key) + ":" + strconv.FormatInt(user, 10)
	if e = noticeSvc.RecordSystemInbox(ctx, i.TenantId, "system", sourceKey, user, text); e != nil {
		return e
	}
	remindByBotTx(ctx, tx, i, user, sourceKey, text)
	return nil
}
func instanceOutput(r entity.FlowInstance) fm.Instance {
	return fm.Instance{ID: r.Id, DefinitionID: r.DefinitionId, Version: r.Version, FlowName: r.FlowName, Number: r.Number, Title: r.Title, InitiatorID: r.InitiatorId, InitiatorName: r.InitiatorName, DeptID: r.DeptId, BusinessKey: r.BusinessKey, Priority: r.Priority, Status: r.Status, StepIndex: r.StepIndex, Round: r.Round, Revision: r.Revision, CreatedAt: viewtime.Format(r.CreatedAt), EndedAt: viewtime.Format(r.EndedAt)}
}

var configSvc = systemconfig.New()

var noticeSvc = notificationservice.NewNoticeService()
