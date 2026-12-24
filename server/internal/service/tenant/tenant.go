package tenant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/lib/pq"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/operlog"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/portalread"
	recyclecatalog "vogo/internal/library/recyclecatalog"
	"vogo/internal/library/tenancy"
	tenantvalidation "vogo/internal/library/tenancy/validation"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/service/audituser"
	systemaccess "vogo/internal/service/system/access"
	systemconfig "vogo/internal/service/system/config"
	"vogo/internal/service/system/menuseed"
	backupservice "vogo/internal/service/tenant/backup"
	tenantrenewal "vogo/internal/service/tenant/renewal"
	tenantruntime "vogo/internal/service/tenant/runtime"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
)

// TenantService 的 newTenantId 是新增租户时生成租户号的函数，为空时用 generateTenantId。对外的 Default() 不设它；本包测试
// 另建一个设了它的实例，用自己指定的租户号新增租户（tenant_provision_pg_test.go 的 createAs）。
type TenantService struct {
	configSvc        *systemconfig.Service
	tenantBackupSvc  *backupservice.TenantBackupService
	tenantRuntimeSvc *tenantruntime.Service

	newTenantId func() (string, error)
}

var tenantService = &TenantService{
	configSvc:        systemconfig.New(),
	tenantBackupSvc:  backupservice.Default(),
	tenantRuntimeSvc: tenantruntime.New(),
}

func Default() *TenantService { return tenantService }

// tenantWithPackageModel 查未删除的租户并连上套餐（套餐已删除时名称为空）。两张表都有 deleted_at，GoFrame 自动加的
// 软删除条件不带表别名会报列名歧义，所以关掉自动条件，显式按 t.deleted_at 过滤。
func tenantWithPackageModel(ctx context.Context) *gdb.Model {
	return pgmodel.Public(ctx, dao.Tenant).As("t").Unscoped().
		LeftJoin("public."+dao.TenantPackage.Table()+" tp", "tp.id=t.package_id AND tp.deleted_at IS NULL").
		WhereNull("t.deleted_at")
}

// tenantArchiveSQL 是列表里归档进度取的那条记录：这次维护开始之后最近一条删除前归档（维护之前的归档不算：那之后数据可能改过）。
const tenantArchiveSQL = `FROM public.tenant_backup_record r
	WHERE r.tenant_id = t.id AND r.type = 'archive' AND r.created_at >= tm.started_at
	ORDER BY r.created_at DESC LIMIT 1`

// tenantTaskRunningSQL 是「这个租户有排队或进行中的备份、归档或恢复」：有任务时不能解除维护、不能删除。
const tenantTaskRunningSQL = `(EXISTS (SELECT 1 FROM public.tenant_backup_record b WHERE b.tenant_id = t.id AND b.type IN ('manual','archive') AND b.status IN ('queued','running'))
	OR EXISTS (SELECT 1 FROM public.tenant_restore x WHERE x.tenant_id = t.id AND x.status IN ('queued','running'))
	OR EXISTS (SELECT 1 FROM public.tenant_member_restore x WHERE x.tenant_id = t.id AND x.status IN ('queued','running')))`

// List 获取租户分页列表
func (s *TenantService) List(ctx context.Context, req *model.TenantListInput) (*model.TenantListOutput, error) {
	buildModel := func() *gdb.Model {
		// 维护状态一个租户最多一条，连上它不改变行数。
		query := tenantWithPackageModel(ctx).LeftJoin("public."+dao.TenantMaintenance.Table()+" tm", "tm.tenant_id=t.id")
		if req.Name != "" {
			query = query.Where(fieldpolicy.KeywordSQL(ctx, "t.name ILIKE ?"), pgmodel.LikeContains(req.Name))
		}
		if req.Id != "" {
			query = query.Where(fieldpolicy.KeywordSQL(ctx, "t.id ILIKE ?"), pgmodel.LikeContains(req.Id))
		}
		if req.PackageId != "" {
			query = query.Where("t.package_id", req.PackageId)
		}
		if req.Status > 0 {
			query = query.Where("t.status", req.Status)
		}
		if req.ContactName != "" {
			query = query.Where(fieldpolicy.KeywordSQL(ctx, "t.contact_name ILIKE ?"), pgmodel.LikeContains(req.ContactName))
		}
		return query
	}

	total, _, err := pgmodel.ListTotal(ctx, buildModel())
	if err != nil {
		return nil, err
	}

	var result []model.TenantItem
	if err = buildModel().
		Fields(`t.id,t.name,t.package_id,
			COALESCE(tp.name,'') AS package_name,t.contact_name,t.contact_phone,
			t.domain,t.expire_at,t.status,t.created_by,t.updated_by,t.created_at,t.updated_at,
			tm.tenant_id IS NOT NULL AS maintenance,
			tm.started_at AS maintenance_started_at,COALESCE(tm.started_by_name,'') AS maintenance_started_by_name,
			COALESCE((SELECT CASE WHEN r.status IN ('queued','running') THEN 'archiving' WHEN r.status = 'success' THEN 'ready'
				WHEN r.status = 'failed' THEN 'failed' ELSE '' END `+tenantArchiveSQL+`),'') AS archive_state,
			COALESCE((SELECT CASE WHEN r.status = 'failed' THEN r.error ELSE '' END `+tenantArchiveSQL+`),'') AS archive_error,
			`+tenantTaskRunningSQL+` AS task_running`).
		Order(listfilter.Order(ctx, "tenant", "t.", "t.created_at DESC, t.id DESC")).
		Page(req.Page, req.PageSize).
		Scan(&result); err != nil {
		return nil, err
	}
	if result == nil {
		result = []model.TenantItem{}
	}
	for i := range result {
		if result[i].ArchiveError != "" {
			result[i].ArchiveError = i18n.T(ctx, result[i].ArchiveError, nil)
		}
	}
	if err := audituser.Fill(ctx, consts.DefaultTenantId, result, func(item *model.TenantItem) *model.AuditInfo {
		return &item.AuditInfo
	}); err != nil {
		return nil, err
	}

	platform, err := tenancy.PlatformMaintenance(ctx)
	if err != nil {
		return nil, err
	}
	output := &model.TenantListOutput{Items: result, Total: total}
	if platform != nil {
		output.PlatformMaintenance = &model.PlatformMaintenanceInfo{StartedAt: platform.StartedAt, StartedByName: platform.StartedByName}
	}
	return output, nil
}

// Detail 获取租户详情
func (s *TenantService) Detail(ctx context.Context, id string) (*model.TenantDetailOutput, error) {
	var result model.TenantDetailOutput
	err := tenantWithPackageModel(ctx).
		Fields(`t.id,t.name,t.package_id,COALESCE(tp.name,'') AS package_name,
			t.contact_name,t.contact_phone,t.contact_email,t.domain,t.expire_at,
			t.grace_days,t.status,t.remark,t.created_at`).
		Where("t.id", id).
		Scan(&result)
	if err != nil && !pgmodel.IsNoRows(err) {
		return nil, err
	}
	if result.Id == "" {
		return nil, inputerror.Invalid("tenant.not_found")
	}

	// 查询配额信息
	result.Quotas, err = s.tenantRuntimeSvc.GetQuotas(ctx, id, result.PackageId)
	if err != nil {
		return nil, err
	}

	return &result, nil
}

func parseTenantGTime(value string) (*gtime.Time, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	parsed, err := tenantrenewal.ParseTenantTime(value)
	if err != nil {
		return nil, err
	}
	return gtime.New(parsed), nil
}

// ensureTenantPackageAssignable 校验租户要使用的套餐存在且未删除；newlyAssigned 时还要求套餐处于启用状态。
// 套餐缺失时配额无法计算（按拒绝处理），不能让租户带着不存在的套餐继续使用。
// 调用方在事务内调用时，套餐行加共享锁直到事务结束，与删除套餐（排他锁后再检查引用）串行。
func ensureTenantPackageAssignable(ctx context.Context, packageId string, newlyAssigned bool) error {
	packageId = strings.TrimSpace(packageId)
	if packageId == "" {
		return inputerror.Invalid("tenant.package_required")
	}
	var row struct {
		Id     string `json:"id"`
		Status int    `json:"status"`
	}
	if err := pgmodel.Public(ctx, dao.TenantPackage).Fields("id,status").Where(do.TenantPackage{Id: packageId}).WhereNull("deleted_at").
		LockShared().Scan(&row); err != nil && !pgmodel.IsNoRows(err) {
		return err
	}
	if row.Id == "" {
		return inputerror.Invalid("tenant.package_not_found_or_deleted")
	}
	if newlyAssigned && row.Status != consts.StatusEnabled {
		return inputerror.Invalid("tenant.package_disabled")
	}
	return nil
}

// ensureTenantNotDeleted 确认租户存在且没有删除：删除前要先归档，归档读不到已删除的租户，只会留下一条失败的删除前归档。
func ensureTenantNotDeleted(ctx context.Context, tenantId string) error {
	live, err := pgmodel.Public(ctx, dao.Tenant).Where(do.Tenant{Id: tenantId}).Count()
	if err != nil {
		return err
	}
	if live == 0 {
		return inputerror.Invalid("tenant.not_found_or_deleted")
	}
	return nil
}

// ensureNoPendingOrders 拒绝删除还有待支付订单的租户：客户可能已经拿到付款信息，租户删除后到账的付款无法履约。
// 先在订单列表里关闭订单（会先关闭渠道交易），再删除租户。
func ensureNoPendingOrders(ctx context.Context, tenantId string) error {
	pending, err := pgmodel.Public(ctx, dao.TenantOrder).
		Where(do.TenantOrder{TenantId: tenantId, Status: consts.TenantOrderStatusPending}).WhereNull("deleted_at").Count()
	if err != nil {
		return err
	}
	if pending > 0 {
		return inputerror.Invalid("tenant.pending_orders_block_delete")
	}
	return nil
}

func formatTenantGTime(value *gtime.Time) string {
	if value == nil {
		return ""
	}
	return value.Time.UTC().Format(time.RFC3339)
}

func tenantArchivePurgeAfter(now time.Time) time.Time {
	return now.AddDate(0, 0, 30)
}

// Create 校验资料后排入租户开通任务。
func (s *TenantService) Create(ctx context.Context, req *model.TenantCreateInput) (*model.TenantWriteOutput, error) {
	if err := operlog.Require(ctx); err != nil {
		return nil, err
	}
	userId := bizctx.UserID(ctx)
	expireAt, err := parseTenantGTime(req.ExpireAt)
	if err != nil {
		return nil, inputerror.Invalid("tenant.expire_at_format_invalid")
	}

	if err := tenantvalidation.ValidateGraceDays(req.GraceDays); err != nil {
		return nil, err
	}

	if req.Reprovision {
		return nil, inputerror.Invalid("tenant.reprovision_not_purged")
	}

	return s.enqueueTenantProvision(ctx, req, expireAt, userId, "")
}

// Update 修改租户资料，已清除的租户可用原租户号重新开通。
func (s *TenantService) Update(ctx context.Context, req *model.TenantUpdateInput) (*model.TenantWriteOutput, error) {
	if req.Id == "" {
		return nil, inputerror.Invalid("common.id_required")
	}
	if err := operlog.Require(ctx); err != nil {
		return nil, err
	}
	userId := bizctx.UserID(ctx)
	expireAt, err := parseTenantGTime(req.ExpireAt)
	if err != nil {
		return nil, inputerror.Invalid("tenant.expire_at_format_invalid")
	}

	if err := tenantvalidation.ValidateGraceDays(req.GraceDays); err != nil {
		return nil, err
	}

	// 删除租户是软删除，彻底清除后这一行也保留：已删除的租户不能编辑；数据已清除的租户只能用「重新开通」
	// 以原租户号开通一个全新的租户。
	current, err := pgmodel.Public(ctx, dao.Tenant).Unscoped().Fields("id,package_id,deleted_at,archive_status").Where(do.Tenant{Id: req.Id}).One()
	if err != nil {
		return nil, err
	}
	deleted := !current.IsEmpty() && !current["deleted_at"].IsNil()
	purged := deleted && current["archive_status"].String() == tenantArchivePurged
	switch {
	case req.Reprovision && !purged:
		return nil, inputerror.Invalid("tenant.reprovision_not_purged")
	case !req.Reprovision && (current.IsEmpty() || deleted):
		return nil, inputerror.Invalid("tenant.not_found")
	}

	currentPackageId := current["package_id"].String()

	if !req.Reprovision {
		// 编辑只改资料、套餐和宽限天数：到期时间走续费，状态走改状态接口，各有自己的权限码和并发控制。
		// 平台租户没有套餐。
		data := do.Tenant{
			Name: req.Name, ContactName: req.ContactName,
			ContactPhone: req.ContactPhone, ContactEmail: req.ContactEmail, Domain: req.Domain,
			GraceDays: req.GraceDays, Remark: req.Remark,
			UpdatedBy: userId,
		}
		if tenantvalidation.IsPlatformTenant(req.Id) && strings.TrimSpace(req.PackageId) != "" {
			return nil, tenantvalidation.RejectPlatformTenant(req.Id, "tenant.platform_tenant_cannot_bind_package")
		}
		// 别的租户在用的域名由唯一索引拦下；创建中的租户先占住的域名不在租户表里，要另外查。
		if err := ensureProvisionDomainFree(ctx, req.Domain); err != nil {
			return nil, err
		}
		if err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
			if !tenantvalidation.IsPlatformTenant(req.Id) {
				if err := ensureTenantPackageAssignable(ctx, req.PackageId, req.PackageId != currentPackageId); err != nil {
					return err
				}
				data.PackageId = req.PackageId
			}
			_, err := pgmodel.PublicTX(ctx, tx, dao.Tenant).Where(do.Tenant{Id: req.Id}).WhereNull("deleted_at").Data(data).Update()
			if tenantvalidation.IsDomainConflict(err) {
				return inputerror.Invalid("tenant.domain_taken")
			}
			return err
		}); err != nil {
			return nil, err
		}
		operlog.Record(ctx, "tenant", "update", req.Id, nil, req)
		// 套餐可能变了，能否自定义品牌随之变化；提交后再清缓存，避免并发读取把旧值写回。
		tenancy.AfterCommit(ctx, func(ctx context.Context) { s.configSvc.InvalidatePublicProfile(ctx, req.Id) })
		return &model.TenantWriteOutput{}, nil
	}

	return s.enqueueTenantProvision(ctx, &req.TenantCreateInput, expireAt, userId, req.Id)
}

// isTenantIdConflict 判断后台建租户插入租户行时是否撞上编号主键。建租户只走排队、排队表按租户号唯一，正常不会撞上；
// 直接改库等排队以外的写入先用了这个编号时在这里失败。
func isTenantIdConflict(err error) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && pqErr.Code == "23505" && pqErr.Constraint == "tenant_pkey"
}

func (s *TenantService) initTenantAgentRuntime(
	ctx context.Context,
	tx gdb.TX,
	tenantId string,
	userId int64,
) error {
	environmentId := snowflake.GenID()
	if _, err := dao.AgentRuntimeEnvironment.Ctx(ctx).TX(tx).Data(do.AgentRuntimeEnvironment{
		Id: environmentId, TenantId: tenantId, Code: "default", Name: "Default Runtime",
		Description: "Default Agent runtime environment", IsDefault: true, Status: "enabled",
		CreatedBy: userId, UpdatedBy: userId,
	}).Insert(); err != nil {
		return gerror.Wrap(err, "创建默认 Agent 运行环境失败")
	}
	if _, err := dao.AgentConfiguration.Ctx(ctx).TX(tx).Data(do.AgentConfiguration{
		Id: snowflake.GenID(), TenantId: tenantId, RuntimeEnvironmentId: environmentId,
		AgentType: "task", RouteStrategy: "round_robin", BlockStrategy: "serial",
		MaxConcurrency: 100,
		Settings:       gjson.New(map[string]any{"diagnosticIntervalSeconds": 30, "diagnosticRetentionDays": 30}),
		Revision:       1, Status: "enabled", CreatedBy: userId, UpdatedBy: userId,
	}).Insert(); err != nil {
		return gerror.Wrap(err, "创建默认 Task Agent 配置失败")
	}
	return nil
}

func (s *TenantService) getPackageMenuIds(ctx context.Context, packageId string) ([]int64, error) {
	if packageId == "" {
		return []int64{}, nil
	}
	val, err := pgmodel.Public(ctx, dao.TenantPackage).
		Where(do.TenantPackage{Id: packageId}).
		Value(dao.TenantPackage.Columns().MenuIds)
	if err != nil {
		return nil, err
	}
	if val.IsNil() || strings.TrimSpace(val.String()) == "" {
		return []int64{}, nil
	}
	var ids []int64
	if err := json.Unmarshal([]byte(val.String()), &ids); err != nil {
		return nil, gerror.Wrap(err, "解析套餐菜单权限失败")
	}
	return ids, nil
}

// getDefaultMenuSeedRows 读平台租户的菜单作为新租户菜单的模板。在平台租户的租户事务里查：事务外 search_path 找不到
// admin_menu，GoFrame 取不到表结构，会把结构体条件（租户）和软删除条件悄悄丢掉，新进程里第一次建租户就读到全部租户的菜单。
func (s *TenantService) getDefaultMenuSeedRows(ctx context.Context) ([]menuseed.TenantMenuSeedRow, error) {
	var rows []menuseed.TenantMenuSeedRow
	columns := dao.AdminMenu.Columns()
	err := tenancy.WithTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		return dao.AdminMenu.Ctx(ctx).TX(tx).
			Fields(columns.Id, columns.Pid, columns.Level, columns.TreePath, columns.Name, columns.Title,
				columns.Path, columns.Component, columns.Icon, columns.Type, columns.AuthCode, columns.Redirect,
				columns.HideInMenu, columns.AffixTab, columns.KeepAlive, columns.Link, columns.IframeSrc,
				columns.Status, columns.Sort, columns.Remark).
			Where(do.AdminMenu{TenantId: consts.DefaultTenantId}).
			Order(columns.Level + " ASC," + columns.Sort + " ASC," + columns.Id + " ASC").
			Scan(&rows)
	})
	if err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []menuseed.TenantMenuSeedRow{}
	}
	return rows, nil
}

// tenantAdminFieldPermissions 是新租户内置管理员角色的字段权限：字段目录里默认隐藏的员工邮箱、手机号对管理员可见可编辑，
// 管理员没有隐藏字段，开箱就能导出全部数据，不依赖套餐里有没有角色管理菜单。
var tenantAdminFieldPermissions = []string{"system:user.email:editable", "system:user.phone:editable"}

// initTenantAccess 创建新租户的内置管理员角色并授予套餐菜单。角色名称和备注存内置数据编码（role.seed.*），
// 接口按查看人的语言返回；租户改过之后是数据，原样显示。
func (s *TenantService) initTenantAccess(ctx context.Context, tx gdb.TX, tenantId string, packageMenuIds []int64, defaultMenus []menuseed.TenantMenuSeedRow, adminUserId, actorUserId int64) error {
	roleId := snowflake.GenID()
	if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Data(do.AdminRole{
		Id: roleId, TenantId: tenantId, Name: "role.seed.tenant_admin", Code: consts.RoleCodeTenantAdmin,
		IsBuiltin: true, DataScope: 1, FieldPermissions: gjson.New(tenantAdminFieldPermissions), Status: 1, Sort: 1,
		Remark: "role.seed.tenant_admin_remark", CreatedBy: actorUserId,
	}).Insert(); err != nil {
		return gerror.Wrap(err, "创建租户管理员角色失败")
	}

	if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{
		Id: snowflake.GenID(), TenantId: tenantId, UserId: adminUserId, RoleId: roleId,
	}).Insert(); err != nil {
		return gerror.Wrap(err, "绑定租户管理员角色失败")
	}

	allowed := menuseed.BuildTenantSeedMenuAllowSet(defaultMenus, packageMenuIds)
	if len(allowed) == 0 {
		return nil
	}

	idMap := map[int64]int64{0: 0}
	treePathMap := map[int64]string{0: "0/"}

	for _, row := range defaultMenus {
		if !allowed[row.Id] {
			continue
		}

		newId := snowflake.GenID()
		newPid := int64(0)
		treePath := "0/"
		if row.Pid > 0 {
			parentNewId, ok := idMap[row.Pid]
			if !ok {
				continue
			}
			newPid = parentNewId
			treePath = fmt.Sprintf("%s%d/", treePathMap[row.Pid], parentNewId)
		}

		if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Data(do.AdminMenu{
			Id: newId, TenantId: tenantId, Pid: newPid, Level: row.Level, TreePath: treePath,
			Name: row.Name, Title: row.Title, Path: row.Path, Component: row.Component, Icon: row.Icon,
			Type: row.Type, AuthCode: row.AuthCode, Redirect: row.Redirect, HideInMenu: row.HideInMenu,
			AffixTab: row.AffixTab, KeepAlive: row.KeepAlive, Link: row.Link, IframeSrc: row.IframeSrc, Status: row.Status, Sort: row.Sort, Remark: row.Remark, CreatedBy: actorUserId,
		}).Insert(); err != nil {
			return gerror.Wrap(err, "初始化租户菜单失败")
		}

		if !recyclecatalog.IsDeletedDataPermission(row.AuthCode) {
			if _, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Data(do.AdminRoleMenu{
				Id: snowflake.GenID(), TenantId: tenantId, RoleId: roleId, MenuId: newId,
			}).Insert(); err != nil {
				return gerror.Wrap(err, "绑定租户菜单权限失败")
			}
		}

		idMap[row.Id] = newId
		treePathMap[row.Id] = treePath
	}

	return nil
}

// SetStatus 修改租户状态
func (s *TenantService) SetStatus(ctx context.Context, id string, status int) error {
	if err := operlog.Require(ctx); err != nil {
		return err
	}
	if err := tenantvalidation.RejectPlatformTenant(id, "tenant.platform_tenant_cannot_change_status"); err != nil {
		return err
	}
	userId := bizctx.UserID(ctx)
	var before entity.Tenant
	// 和批量启停同一条规则：只在启用、停用之间切换，已过期的租户不能直接启用（要先续费），与续费、过期处理按行锁串行。
	err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if err := pgmodel.PublicTX(ctx, tx, dao.Tenant).Fields("id,status,expire_at").Where(do.Tenant{Id: id}).LockUpdate().Scan(&before); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if before.Id == "" {
			return inputerror.Invalid("tenant.not_found_or_deleted")
		}
		if before.Status == status {
			return nil
		}
		if !canBatchSetStatus(before, status, time.Now()) {
			return inputerror.Invalid("tenant.status_expired_renew_first")
		}
		return pgmodel.RequireOne(pgmodel.PublicTX(ctx, tx, dao.Tenant).Where(do.Tenant{Id: id}).Data(do.Tenant{Status: status, UpdatedBy: userId}).Update())
	})
	if err == nil && before.Status != status {
		tenancy.AfterCommit(ctx, func(ctx context.Context) { portalread.Invalidate(ctx, id) })
		operlog.Record(ctx, "tenant", "status", id, map[string]any{"status": before.Status}, map[string]any{"status": status})
	}
	return err
}

func canBatchSetStatus(row entity.Tenant, status int, now time.Time) bool {
	return ((row.Status == 1 && status == 2) || (row.Status == 2 && status == 1)) && (row.ExpireAt == nil || row.ExpireAt.Time.After(now))
}

// BatchStatus 同一事务按租户号顺序加锁，与续费、过期处理串行。确认后状态发生变化时整批取消。
func (s *TenantService) BatchStatus(ctx context.Context, ids []string, status int) error {
	if err := operlog.Require(ctx); err != nil {
		return err
	}
	ids, err := batchids.NormalizeStrings(ids)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := tenantvalidation.RejectPlatformTenant(id, "tenant.platform_tenant_cannot_change_status"); err != nil {
			return err
		}
	}
	err = g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		var rows []entity.Tenant
		if err := pgmodel.PublicTX(ctx, tx, dao.Tenant).Fields("id,status,expire_at").WhereIn("id", ids).OrderAsc("id").LockUpdate().Scan(&rows); err != nil {
			return err
		}
		if len(rows) != len(ids) {
			return inputerror.Invalid("tenant.not_found_or_deleted")
		}
		now := time.Now()
		for _, row := range rows {
			if !canBatchSetStatus(row, status, now) {
				return inputerror.Invalid("tenant.batch_status_changed")
			}
		}
		result, err := pgmodel.PublicTX(ctx, tx, dao.Tenant).WhereIn("id", ids).Data(do.Tenant{Status: status, UpdatedBy: bizctx.UserID(ctx)}).Update()
		return pgmodel.RequireAffected(result, err, len(ids), "tenant.batch_status_changed")
	})
	if err == nil {
		for _, id := range ids {
			tenancy.AfterCommit(ctx, func(ctx context.Context) { portalread.Invalidate(ctx, id) })
			operlog.Record(ctx, "tenant", "status", id, map[string]any{"status": 3 - status}, map[string]any{"status": status})
		}
	}
	return err
}

// Renew 租户续费到指定的到期时间，并把已过期/停用租户恢复为启用。当前到期时间在事务内加行锁读取后再核对，
// 与支付续期（同样加锁）串行：对方刚续上的时长已晚于这次的目标时，按「不能缩短」拒绝，不会用旧值覆盖。
// 租户的套餐必须仍然存在，否则配额无法计算。
func (s *TenantService) Renew(ctx context.Context, req *model.TenantRenewInput) (*model.TenantRenewOutput, error) {
	if err := operlog.Require(ctx); err != nil {
		return nil, err
	}
	if err := tenantvalidation.RejectPlatformTenant(req.Id, "tenant.platform_tenant_cannot_renew"); err != nil {
		return nil, err
	}

	newExpireAt, err := tenantrenewal.ParseTenantTime(req.ExpireAt)
	if err != nil {
		return nil, err
	}
	newExpireAt = newExpireAt.UTC()
	userId := bizctx.UserID(ctx)
	now := time.Now().UTC()
	var oldExpireAtText string
	err = g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		var row struct {
			Id        string      `json:"id"`
			PackageId string      `json:"package_id"`
			ExpireAt  *gtime.Time `json:"expire_at"`
		}
		if err := pgmodel.PublicTX(ctx, tx, dao.Tenant).Fields("id,package_id,expire_at").
			Where(do.Tenant{Id: req.Id}).WhereNull("deleted_at").LockUpdate().Scan(&row); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if row.Id == "" {
			return inputerror.Invalid("tenant.not_found")
		}
		if err := ensureTenantPackageAssignable(ctx, row.PackageId, false); err != nil {
			return err
		}
		oldExpireAtText = formatTenantGTime(row.ExpireAt)
		base, err := tenantrenewal.RenewBase(oldExpireAtText, now)
		if err != nil {
			return err
		}
		if err = tenantrenewal.ValidateRenewTarget(base, newExpireAt); err != nil {
			return err
		}
		type renewTenantData struct {
			ExpireAt      *gtime.Time `json:"expire_at"`
			Status        int         `json:"status"`
			ArchiveStatus string      `json:"archive_status"`
			PurgeAfter    any         `json:"purge_after"`
			UpdatedBy     int64       `json:"updated_by"`
		}
		if _, err := pgmodel.PublicTX(ctx, tx, dao.Tenant).
			Where(do.Tenant{Id: req.Id}).
			Data(renewTenantData{
				ExpireAt: gtime.New(newExpireAt), Status: consts.TenantStatusEnabled,
				ArchiveStatus: "active", PurgeAfter: nil, UpdatedBy: userId,
			}).Update(); err != nil {
			return err
		}

		_, err = pgmodel.PublicTX(ctx, tx, dao.TenantRenewalRecord).Data(do.TenantRenewalRecord{
			Id: fmt.Sprintf("%d", snowflake.GenID()), TenantId: req.Id, Source: consts.TenantRenewalSourcePlatform,
			OldExpireAt: row.ExpireAt, NewExpireAt: gtime.New(newExpireAt), OperatorId: userId, Remark: req.Remark,
		}).Insert()
		return err
	})
	if err != nil {
		return nil, err
	}
	operlog.Record(ctx, "tenant", "renew", req.Id, map[string]interface{}{"expireAt": oldExpireAtText}, map[string]interface{}{
		"expireAt": newExpireAt.Format(time.RFC3339),
	})

	return &model.TenantRenewOutput{ExpireAt: newExpireAt.Format(time.RFC3339)}, nil
}

// RenewRecords 获取租户续费记录。
func (s *TenantService) RenewRecords(ctx context.Context, req *model.TenantRenewRecordListInput) (*model.TenantRenewRecordListOutput, error) {
	query := pgmodel.Public(ctx, dao.TenantRenewalRecord).
		Where(do.TenantRenewalRecord{TenantId: req.TenantId}).
		Order("created_at DESC, id DESC")
	total, err := query.Clone().Count()
	if err != nil {
		return nil, err
	}

	var rows []entity.TenantRenewalRecord
	if err = query.Page(req.Page, req.PageSize).Scan(&rows); err != nil {
		return nil, err
	}
	items := make([]model.TenantRenewRecordItem, 0, len(rows))
	// 操作人都是平台用户（平台续费的操作人、后台登记收款的确认人）；支付回调自动续上的没有操作人。
	// 用户表按租户上下文查，放进平台租户的事务里（请求外调用时连接没有租户 search_path）。
	operators := make([]model.AuditInfo, len(rows))
	for index, row := range rows {
		operators[index].CreatedBy = row.OperatorId
	}
	if err = tenancy.WithTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		return audituser.FillTx(ctx, tx, consts.DefaultTenantId, operators, func(info *model.AuditInfo) *model.AuditInfo { return info })
	}); err != nil {
		return nil, err
	}
	for index, row := range rows {
		items = append(items, model.TenantRenewRecordItem{
			Id: row.Id, TenantId: row.TenantId, Source: row.Source, OrderNo: row.OrderNo,
			OldExpireAt: formatTenantGTime(row.OldExpireAt), NewExpireAt: formatTenantGTime(row.NewExpireAt),
			OperatorId: row.OperatorId, OperatorName: operators[index].CreatedByName,
			Remark: row.Remark, CreatedAt: formatTenantGTime(row.CreatedAt),
		})
	}
	return &model.TenantRenewRecordListOutput{Items: items, Total: total}, nil
}

// QuotaUpdate 更新租户配额覆盖
func (s *TenantService) QuotaUpdate(ctx context.Context, req *model.TenantQuotaUpdateInput) error {
	if err := operlog.Require(ctx); err != nil {
		return err
	}
	// 清除覆盖值（Value 为空）只要求配额项有效。
	for _, quota := range req.Quotas {
		err := tenantruntime.ValidateQuotaKey(quota.Key)
		if err == nil && quota.Value != nil {
			err = tenantruntime.ValidateQuotaValue(quota.Key, *quota.Value)
		}
		if err != nil {
			return err
		}
	}
	err := tenancy.WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		policy, err := systemaccess.CurrentFieldPolicy(ctx)
		if err != nil {
			return err
		}
		// 配额覆盖值存在 tenant 表的 3 列上；锁住租户行再比对和写入，列为空表示用套餐的值。
		overrides, err := tenantruntime.LoadQuotaOverrides(ctx, pgmodel.PublicTX(ctx, tx, dao.Tenant).LockUpdate(), req.TenantId)
		if err != nil {
			return err
		}
		for _, quota := range req.Quotas {
			var previous *int64
			if value, ok := overrides[quota.Key]; ok {
				previous = &value
			}
			if err := fieldpolicy.ValidateChanged(policy, "tenant.quotaOverrides", quota.Value, previous); err != nil {
				return err
			}
		}
		for _, quota := range req.Quotas {
			data, err := tenantruntime.QuotaOverrideData(quota.Key, quota.Value)
			if err != nil {
				return err
			}
			data.UpdatedBy = bizctx.UserID(ctx)
			if err := pgmodel.RequireOne(pgmodel.PublicTX(ctx, tx, dao.Tenant).Where(do.Tenant{Id: req.TenantId}).Data(data).Update()); err != nil {
				return err
			}
		}
		operlog.Record(ctx, "tenant", "quota", req.TenantId, nil, req.Quotas)
		return nil
	})
	if err != nil {
		return err
	}
	// 后台限流倍率在每个进程缓存：提交后再清本进程的缓存，避免并发读取把旧值写回；其他实例最多晚一个缓存周期生效。
	tenancy.AfterCommit(ctx, func(context.Context) { s.tenantRuntimeSvc.InvalidateRateLimitScale(req.TenantId) })
	return nil
}
