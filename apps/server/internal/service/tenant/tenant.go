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
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/lib/pq"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/operlog"
	"vogo/internal/library/pgmodel"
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
	tenantbackup "vogo/internal/service/tenant/backup"
	tenantrenewal "vogo/internal/service/tenant/renewal"
	tenantruntime "vogo/internal/service/tenant/runtime"
	"vogo/utility/snowflake"
)

type sTenant struct{}

var tenantService = &sTenant{}

func Tenant() *sTenant {
	return tenantService
}

// tenantWithPackageModel 查未删除的租户并连上套餐（套餐已删除时名称为空）。两张表都有 deleted_at，GoFrame 自动加的
// 软删除条件不带表别名会报列名歧义，所以关掉自动条件，显式按 t.deleted_at 过滤。
func tenantWithPackageModel(ctx context.Context) *gdb.Model {
	return pgmodel.Public(ctx, dao.Tenant).As("t").Unscoped().
		LeftJoin("public."+dao.TenantPackage.Table()+" tp", "tp.id=t.package_id AND tp.deleted_at IS NULL").
		WhereNull("t.deleted_at")
}

// List 获取租户分页列表
func (s *sTenant) List(ctx context.Context, req *model.TenantListInput) (*model.TenantListOutput, error) {
	buildModel := func() *gdb.Model {
		// 维护状态（恢复数据期间只能看）一个租户最多一条，连上它不改变行数。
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

	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}

	var result []model.TenantItem
	if err = buildModel().
		Fields(`t.id,t.name,t.package_id,
			COALESCE(tp.name,'') AS package_name,t.contact_name,t.contact_phone,
			t.domain,t.expire_at,t.status,t.sort,t.created_by,t.updated_by,t.created_at,t.updated_at,
			COALESCE(tm.reason,'') AS maintenance_reason,COALESCE(tm.task_id,'') AS maintenance_task_id,
			tm.started_at AS maintenance_started_at,COALESCE(tm.started_by_name,'') AS maintenance_started_by_name`).
		Order("t.sort ASC,t.created_at DESC").
		Page(req.Page, req.PageSize).
		Scan(&result); err != nil {
		return nil, err
	}
	if result == nil {
		result = []model.TenantItem{}
	}
	if err := audituser.Fill(ctx, consts.DefaultTenantId, result, func(item *model.TenantItem) *model.AuditInfo {
		return &item.AuditInfo
	}); err != nil {
		return nil, err
	}

	return &model.TenantListOutput{Items: result, Total: total}, nil
}

// Detail 获取租户详情
func (s *sTenant) Detail(ctx context.Context, id string) (*model.TenantDetailOutput, error) {
	var result model.TenantDetailOutput
	err := tenantWithPackageModel(ctx).
		Fields(`t.id,t.name,t.package_id,COALESCE(tp.name,'') AS package_name,
			t.contact_name,t.contact_phone,t.contact_email,t.domain,t.expire_at,
			t.grace_days,t.status,t.sort,t.remark,t.created_at`).
		Where("t.id", id).
		Scan(&result)
	if err != nil && !pgmodel.IsNoRows(err) {
		return nil, err
	}
	if result.Id == "" {
		return nil, inputerror.Invalid("tenant.not_found")
	}

	// 查询配额信息
	result.Quotas, err = tenantruntime.Service().GetQuotas(ctx, id, result.PackageId)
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

// Edit 编辑租户，或新增租户。新增只校验输入并排进后台创建（enqueueTenantProvision），租户由后台任务建好后才出现在
// 租户表里。Reprovision 时用数据已清除的租户的原租户号重新开通一个全新的租户，其余同新增。
func (s *sTenant) Edit(ctx context.Context, req *model.TenantEditInput) (*model.TenantEditOutput, error) {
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

	// 判断是创建还是更新：查询数据库看 Id 是否已存在
	isUpdate := false
	currentPackageId := ""
	purged := false
	if req.Id != "" {
		// 删除租户是软删除，彻底清除后这一行也保留：编号和已删除的租户相同时既不能编辑也不能新建；数据已清除的租户
		// 只能用「重新开通」以原编号开通一个全新的租户。
		current, err := pgmodel.Public(ctx, dao.Tenant).Unscoped().Fields("id,package_id,deleted_at,archive_status").Where(do.Tenant{Id: req.Id}).One()
		if err != nil {
			return nil, err
		}
		deleted := !current.IsEmpty() && !current["deleted_at"].IsNil()
		purged = deleted && current["archive_status"].String() == tenantArchivePurged
		switch {
		case req.Reprovision && !purged:
			return nil, inputerror.Invalid("tenant.reprovision_not_purged")
		case purged && !req.Reprovision:
			return nil, inputerror.Invalid("tenant.id_used_by_purged_tenant")
		case deleted && !purged:
			return nil, inputerror.Invalid("tenant.id_used_by_deleted_tenant")
		}
		isUpdate = !current.IsEmpty() && !deleted
		currentPackageId = current["package_id"].String()
	} else if req.Reprovision {
		return nil, inputerror.Invalid("tenant.reprovision_not_purged")
	}

	if isUpdate {
		// 编辑只改资料、套餐和宽限天数：到期时间走续费，状态走改状态接口，各有自己的权限码和并发控制。
		// 平台租户没有套餐。
		data := do.Tenant{
			Name: req.Name, ContactName: req.ContactName,
			ContactPhone: req.ContactPhone, ContactEmail: req.ContactEmail, Domain: req.Domain,
			GraceDays: req.GraceDays, Sort: req.Sort, Remark: req.Remark,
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
		tenancy.AfterCommit(ctx, func(ctx context.Context) { systemconfig.Config().InvalidatePublicProfile(ctx, req.Id) })
		return &model.TenantEditOutput{}, nil
	}

	return s.enqueueTenantProvision(ctx, req, expireAt, userId, purged)
}

// isTenantIdConflict 判断后台建租户插入租户行时是否撞上编号主键。建租户只走排队、排队表按租户号唯一，正常不会撞上；
// 直接改库等排队以外的写入先用了这个编号时在这里失败。
func isTenantIdConflict(err error) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && pqErr.Code == "23505" && pqErr.Constraint == "tenant_pkey"
}

func (s *sTenant) initTenantAgentRuntime(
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
		return fmt.Errorf("创建默认 Agent 运行环境失败: %w", err)
	}
	if _, err := dao.AgentConfiguration.Ctx(ctx).TX(tx).Data(do.AgentConfiguration{
		Id: snowflake.GenID(), TenantId: tenantId, RuntimeEnvironmentId: environmentId,
		AgentType: "task", RouteStrategy: "round_robin", BlockStrategy: "serial",
		MaxConcurrency: 100,
		Settings:       gjson.New(map[string]any{"diagnosticIntervalSeconds": 30, "diagnosticRetentionDays": 30}),
		Revision:       1, Status: "enabled", CreatedBy: userId, UpdatedBy: userId,
	}).Insert(); err != nil {
		return fmt.Errorf("创建默认 Task Agent 配置失败: %w", err)
	}
	return nil
}

func (s *sTenant) getPackageMenuIds(ctx context.Context, packageId string) ([]int64, error) {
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
		return nil, fmt.Errorf("解析套餐菜单权限失败: %w", err)
	}
	return ids, nil
}

// getDefaultMenuSeedRows 读平台租户的菜单作为新租户菜单的模板。在平台租户的租户事务里查：事务外 search_path 找不到
// admin_menu，GoFrame 取不到表结构，会把结构体条件（租户）和软删除条件悄悄丢掉，新进程里第一次建租户就读到全部租户的菜单。
func (s *sTenant) getDefaultMenuSeedRows(ctx context.Context) ([]menuseed.TenantMenuSeedRow, error) {
	var rows []menuseed.TenantMenuSeedRow
	columns := dao.AdminMenu.Columns()
	err := tenancy.Service().WithTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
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
func (s *sTenant) initTenantAccess(ctx context.Context, tx gdb.TX, tenantId string, packageMenuIds []int64, defaultMenus []menuseed.TenantMenuSeedRow, adminUserId, actorUserId int64) error {
	roleId := snowflake.GenID()
	if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Data(do.AdminRole{
		Id: roleId, TenantId: tenantId, Name: "role.seed.tenant_admin", Code: consts.RoleCodeTenantAdmin,
		IsBuiltin: true, DataScope: 1, FieldPermissions: gjson.New(tenantAdminFieldPermissions), Status: 1, Sort: 1,
		Remark: "role.seed.tenant_admin_remark", CreatedBy: actorUserId,
	}).Insert(); err != nil {
		return fmt.Errorf("创建租户管理员角色失败: %w", err)
	}

	if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{
		Id: snowflake.GenID(), TenantId: tenantId, UserId: adminUserId, RoleId: roleId,
	}).Insert(); err != nil {
		return fmt.Errorf("绑定租户管理员角色失败: %w", err)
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
			return fmt.Errorf("初始化租户菜单失败: %w", err)
		}

		if !recyclecatalog.IsDeletedDataPermission(row.AuthCode) {
			if _, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Data(do.AdminRoleMenu{
				Id: snowflake.GenID(), TenantId: tenantId, RoleId: roleId, MenuId: newId,
			}).Insert(); err != nil {
				return fmt.Errorf("绑定租户菜单权限失败: %w", err)
			}
		}

		idMap[row.Id] = newId
		treePathMap[row.Id] = treePath
	}

	return nil
}

// Delete 删除租户（软删除）
func (s *sTenant) Delete(ctx context.Context, ids []string) error {
	if err := operlog.Require(ctx); err != nil {
		return err
	}
	userId := bizctx.UserID(ctx)
	now := time.Now()
	purgeAfter := tenantArchivePurgeAfter(now)

	// 先整体校验：批量里有平台租户、不存在或已删除的租户、待支付订单时一条都不删，避免前面的租户已经归档删除。
	for _, id := range ids {
		if err := tenantvalidation.RejectPlatformTenant(id, "tenant.platform_tenant_cannot_delete"); err != nil {
			return err
		}
		if err := ensureTenantNotDeleted(ctx, id); err != nil {
			return err
		}
		if err := ensureNoPendingOrders(ctx, id); err != nil {
			return err
		}
	}
	for _, id := range ids {
		// 归档记录的备注存编码，备份列表按查看人的语言渲染。
		archive, err := tenantbackup.TenantBackup().ExportArchive(ctx, id, "backup.archive_remark_before_delete")
		if err != nil {
			return fmt.Errorf("删除前归档失败: %w", err)
		}
		err = g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
			// 锁住租户行后再查一次：下单对租户行加共享锁，删除会等进行中的下单提交，看得到它创建的订单。
			if _, err := pgmodel.PublicTX(ctx, tx, dao.Tenant).Fields("id").Where(do.Tenant{Id: id}).LockUpdate().Value(); err != nil && !pgmodel.IsNoRows(err) {
				return err
			}
			if err := ensureNoPendingOrders(ctx, id); err != nil {
				return err
			}
			tenantModel := pgmodel.PublicTX(ctx, tx, dao.Tenant).Where(do.Tenant{Id: id})
			result, err := tenantModel.Data(do.Tenant{
				DeletedBy: userId, ArchiveStatus: "archived", ArchivedAt: gtime.New(now), PurgeAfter: gtime.New(purgeAfter),
			}).Update()
			if err != nil {
				return err
			}
			rowsAffected, err := result.RowsAffected()
			if err != nil {
				return err
			}
			if rowsAffected != 1 {
				return inputerror.Invalid("tenant.not_found_or_deleted")
			}
			result, err = tenantModel.Delete()
			if err != nil {
				return err
			}
			rowsAffected, err = result.RowsAffected()
			if err != nil {
				return err
			}
			if rowsAffected != 1 {
				return inputerror.Invalid("tenant.delete_state_changed")
			}
			return nil
		})
		if err != nil {
			return err
		}
		// 删除前自动归档的备份记在删除这一条里。
		operlog.Record(ctx, "tenant", "delete", id, nil, map[string]interface{}{
			"archiveStatus": "archived",
			"purgeAfter":    purgeAfter,
			"backupId":      archive.Id,
		})
	}
	return nil
}

// SetStatus 修改租户状态
func (s *sTenant) SetStatus(ctx context.Context, id string, status int) error {
	if err := operlog.Require(ctx); err != nil {
		return err
	}
	if err := tenantvalidation.RejectPlatformTenant(id, "tenant.platform_tenant_cannot_change_status"); err != nil {
		return err
	}
	userId := bizctx.UserID(ctx)

	_, err := pgmodel.Public(ctx, dao.Tenant).
		Where(do.Tenant{Id: id}).
		Data(do.Tenant{Status: status, UpdatedBy: userId}).
		Update()
	if err == nil {
		operlog.Record(ctx, "tenant", "status", id, nil, map[string]interface{}{"status": status})
	}
	return err
}

// Renew 租户续费，并把已过期/停用租户恢复为启用。到期时间在事务内加行锁读取后计算，与支付续期（同样加锁）串行，
// 不会用旧值覆盖对方刚续上的时长。租户的套餐必须仍然存在，否则配额无法计算。
func (s *sTenant) Renew(ctx context.Context, req *model.TenantRenewInput) (*model.TenantRenewOutput, error) {
	if err := operlog.Require(ctx); err != nil {
		return nil, err
	}
	if err := tenantvalidation.RejectPlatformTenant(req.Id, "tenant.platform_tenant_cannot_renew"); err != nil {
		return nil, err
	}

	userId := bizctx.UserID(ctx)
	now := time.Now().UTC()
	var oldExpireAtText string
	var newExpireAt time.Time
	err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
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
		var err error
		if newExpireAt, err = tenantrenewal.CalculateRenewExpireAt(oldExpireAtText, req.Months, now); err != nil {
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
			Id: fmt.Sprintf("%d", snowflake.GenID()), TenantId: req.Id, Months: req.Months,
			OldExpireAt: row.ExpireAt, NewExpireAt: gtime.New(newExpireAt), OperatorId: userId, Remark: req.Remark,
		}).Insert()
		return err
	})
	if err != nil {
		return nil, err
	}
	operlog.Record(ctx, "tenant", "renew", req.Id, map[string]interface{}{"expireAt": oldExpireAtText}, map[string]interface{}{
		"expireAt": newExpireAt.Format(time.RFC3339),
		"months":   req.Months,
	})

	return &model.TenantRenewOutput{ExpireAt: newExpireAt.Format(time.RFC3339)}, nil
}

// RenewRecords 获取租户续费记录。
func (s *sTenant) RenewRecords(ctx context.Context, req *model.TenantRenewRecordListInput) (*model.TenantRenewRecordListOutput, error) {
	query := pgmodel.Public(ctx, dao.TenantRenewalRecord).
		Where(do.TenantRenewalRecord{TenantId: req.TenantId}).
		Order(dao.TenantRenewalRecord.Columns().CreatedAt + " DESC")
	total, err := query.Clone().Count()
	if err != nil {
		return nil, err
	}

	var rows []entity.TenantRenewalRecord
	if err = query.Page(req.Page, req.PageSize).Scan(&rows); err != nil {
		return nil, err
	}
	items := make([]model.TenantRenewRecordItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, model.TenantRenewRecordItem{
			Id: row.Id, TenantId: row.TenantId, Months: row.Months,
			OldExpireAt: formatTenantGTime(row.OldExpireAt), NewExpireAt: formatTenantGTime(row.NewExpireAt),
			OperatorId: row.OperatorId, Remark: row.Remark, CreatedAt: formatTenantGTime(row.CreatedAt),
		})
	}
	return &model.TenantRenewRecordListOutput{Items: items, Total: total}, nil
}

// QuotaEdit 更新租户配额覆盖
func (s *sTenant) QuotaEdit(ctx context.Context, req *model.TenantQuotaEditInput) error {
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
	err := tenancy.Service().WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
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
	tenancy.AfterCommit(ctx, func(context.Context) { tenantruntime.Service().InvalidateRateLimitScale(req.TenantId) })
	return nil
}
