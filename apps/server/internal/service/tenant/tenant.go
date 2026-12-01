package tenant

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/util/grand"
	"golang.org/x/crypto/bcrypt"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/fieldpolicy"
	"vogo/internal/inputerror"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/service/audituser"
	systemservice "vogo/internal/service/system"
	systemconfig "vogo/internal/service/system/config"
	"vogo/internal/service/system/menuseed"
	recyclecatalog "vogo/internal/service/system/recycle/catalog"
	tenantbackup "vogo/internal/service/tenant/backup"
	tenantrenewal "vogo/internal/service/tenant/renewal"
	tenantruntime "vogo/internal/service/tenant/runtime"
	"vogo/internal/tenancy"
	tenantvalidation "vogo/internal/tenancy/validation"
	"vogo/utility"
)

type sTenant struct{}

var tenantService = &sTenant{}

func Tenant() *sTenant {
	return tenantService
}

// List 获取租户分页列表
func (s *sTenant) List(ctx context.Context, req *model.TenantListInput) (*model.TenantListOutput, error) {
	buildModel := func() *gdb.Model {
		query := dbmodel.Public(ctx, dao.Tenant).As("t").
			LeftJoin("public."+dao.TenantPackage.Table()+" tp", "tp.id=t.package_id AND tp.deleted_at IS NULL")
		if req.Name != "" {
			query = query.Where(fieldpolicy.KeywordSQL(ctx, "t.name ILIKE ?"), "%"+req.Name+"%")
		}
		if req.Id != "" {
			query = query.Where(fieldpolicy.KeywordSQL(ctx, "t.id ILIKE ?"), "%"+req.Id+"%")
		}
		if req.PackageId != "" {
			query = query.Where("t.package_id", req.PackageId)
		}
		if req.Status > 0 {
			query = query.Where("t.status", req.Status)
		}
		if req.SchemaMode != "" {
			query = query.Where("t.schema_mode", req.SchemaMode)
		}
		if req.ContactName != "" {
			query = query.Where(fieldpolicy.KeywordSQL(ctx, "t.contact_name ILIKE ?"), "%"+req.ContactName+"%")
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
			COALESCE(tp.name,'') AS package_name,t.schema_mode,t.contact_name,t.contact_phone,
			t.domain,t.expire_at,t.status,t.sort,t.created_by,t.updated_by,t.created_at,t.updated_at`).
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
	err := dbmodel.Public(ctx, dao.Tenant).As("t").
		LeftJoin("public."+dao.TenantPackage.Table()+" tp", "tp.id=t.package_id AND tp.deleted_at IS NULL").
		Fields(`t.id,t.name,t.package_id,COALESCE(tp.name,'') AS package_name,t.schema_mode,t.schema_name,
			t.contact_name,t.contact_phone,t.contact_email,t.domain,t.expire_at,
			t.grace_days,t.status,t.sort,t.remark,t.created_at`).
		Where("t.id", id).
		Scan(&result)
	if err != nil && !dbmodel.IsNoRows(err) {
		return nil, err
	}
	if result.Id == "" {
		return nil, inputerror.Invalid("租户不存在")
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
		return inputerror.Invalid("请选择套餐")
	}
	var row struct {
		Id     string `json:"id"`
		Status int    `json:"status"`
	}
	if err := dbmodel.Public(ctx, dao.TenantPackage).Fields("id,status").Where(do.TenantPackage{Id: packageId}).WhereNull("deleted_at").
		LockShared().Scan(&row); err != nil && !dbmodel.IsNoRows(err) {
		return err
	}
	if row.Id == "" {
		return inputerror.Invalid("套餐不存在或已删除")
	}
	if newlyAssigned && row.Status != consts.StatusEnabled {
		return inputerror.Invalid("套餐已停用，不能分配给租户")
	}
	return nil
}

// ensureNoPendingOrders 拒绝删除还有待支付订单的租户：客户可能已经拿到付款信息，租户删除后到账的付款无法履约。
// 先在订单列表里关闭订单（会先关闭渠道交易），再删除租户。
func ensureNoPendingOrders(ctx context.Context, tenantId string) error {
	pending, err := dbmodel.Public(ctx, dao.TenantOrder).
		Where(do.TenantOrder{TenantId: tenantId, Status: consts.TenantOrderStatusPending}).WhereNull("deleted_at").Count()
	if err != nil {
		return err
	}
	if pending > 0 {
		return inputerror.Invalid("租户还有待支付的订单，请先关闭订单再删除租户")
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

// Edit 创建或更新租户
func (s *sTenant) Edit(ctx context.Context, req *model.TenantEditInput) (*model.TenantEditOutput, error) {
	userId := bizctx.UserID(ctx)
	expireAt, err := parseTenantGTime(req.ExpireAt)
	if err != nil {
		return nil, gerror.WrapCode(gcode.New(consts.CodeParamInvalid, "", nil), err, "租户到期时间格式无效")
	}

	if err := tenantvalidation.ValidateGraceDays(req.GraceDays); err != nil {
		return nil, err
	}

	// 判断是创建还是更新：查询数据库看 Id 是否已存在
	isUpdate := false
	currentPackageId := ""
	if req.Id != "" {
		current, err := dbmodel.Public(ctx, dao.Tenant).Fields("id,package_id").Where(do.Tenant{Id: req.Id}).WhereNull("deleted_at").One()
		if err != nil {
			return nil, err
		}
		isUpdate = !current.IsEmpty()
		currentPackageId = current["package_id"].String()
	}

	if isUpdate {
		// 编辑只改资料、套餐和宽限天数：到期时间走续费，状态走改状态接口，各有自己的权限码和并发控制；
		// 不允许修改 schema_mode。平台租户没有套餐。
		data := do.Tenant{
			Name: req.Name, ContactName: req.ContactName,
			ContactPhone: req.ContactPhone, ContactEmail: req.ContactEmail, Domain: req.Domain,
			GraceDays: req.GraceDays, Sort: req.Sort, Remark: req.Remark,
			UpdatedBy: userId,
		}
		if tenantvalidation.IsPlatformTenant(req.Id) && strings.TrimSpace(req.PackageId) != "" {
			return nil, tenantvalidation.RejectPlatformTenant(req.Id, "绑定套餐")
		}
		if err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
			if !tenantvalidation.IsPlatformTenant(req.Id) {
				if err := ensureTenantPackageAssignable(ctx, req.PackageId, req.PackageId != currentPackageId); err != nil {
					return err
				}
				data.PackageId = req.PackageId
			}
			_, err := dbmodel.PublicTX(ctx, tx, dao.Tenant).Where(do.Tenant{Id: req.Id}).WhereNull("deleted_at").Data(data).Update()
			return err
		}); err != nil {
			return nil, err
		}
		_ = systemservice.Audit().RecordPlatform(ctx, "tenant", "edit", req.Id, nil, req)
		// 套餐可能变了，能否自定义品牌随之变化；提交后再清缓存，避免并发读取把旧值写回。
		tenancy.AfterCommit(ctx, func(ctx context.Context) { systemconfig.Config().InvalidatePublicProfile(ctx, req.Id) })
		return &model.TenantEditOutput{}, nil
	}

	// 创建新租户
	tenantId := req.Id
	if tenantId == "" {
		tenantId = fmt.Sprintf("t_%s", strings.ToLower(grand.S(8)))
	}
	if err := tenantvalidation.ValidateTenantId(tenantId); err != nil {
		return nil, err
	}
	if err := tenantvalidation.RejectPlatformTenant(tenantId, "重新创建"); err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.PackageId) == "" {
		return nil, inputerror.Invalid("请选择套餐")
	}
	if expireAt == nil {
		return nil, inputerror.Invalid("到期时间不能为空")
	}
	req.SchemaMode = tenancy.NormalizeTenantSchemaMode(req.SchemaMode)
	if _, err := tenancy.ResolveTenantDataSchema(req.SchemaMode, "tenant_"+tenantId); err != nil && req.SchemaMode != "shared" {
		return nil, err
	}

	schemaName := "shared"
	if req.SchemaMode == "isolated" {
		schemaName = fmt.Sprintf("tenant_%s", tenantId)
	}

	packageMenuIds, err := s.getPackageMenuIds(ctx, req.PackageId)
	if err != nil {
		return nil, err
	}
	defaultMenus, err := s.getDefaultMenuSeedRows(ctx)
	if err != nil {
		return nil, err
	}

	adminPassword := grand.S(12)
	hashedPwdBytes, _ := bcrypt.GenerateFromPassword([]byte(adminPassword), bcrypt.DefaultCost)
	hashedPwd := string(hashedPwdBytes)
	adminId := utility.GenID()
	forcePasswordChange := systemconfig.Config().RuntimeBool(ctx, "security.password.forceChangeOnReset", true)

	err = g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if err := ensureTenantPackageAssignable(ctx, req.PackageId, true); err != nil {
			return err
		}
		_, err := dbmodel.PublicTX(ctx, tx, dao.Tenant).Data(do.Tenant{
			Id: tenantId, Name: req.Name, SchemaMode: req.SchemaMode, SchemaName: schemaName,
			PackageId: req.PackageId, ContactName: req.ContactName, ContactPhone: req.ContactPhone,
			ContactEmail: req.ContactEmail, Domain: req.Domain,
			ExpireAt: expireAt, GraceDays: req.GraceDays, Status: req.Status, Sort: req.Sort,
			Remark: req.Remark, CreatedBy: userId,
		}).Insert()
		if err != nil {
			return err
		}

		if req.SchemaMode == "isolated" {
			if err := tenancy.InitIsolatedSchemaTx(ctx, tx, schemaName); err != nil {
				return fmt.Errorf("创建租户 schema 失败: %v", err)
			}
		}

		if err = tenancy.SetTenantScopeTx(ctx, tx, tenantId, schemaName); err != nil {
			return err
		}
		if err = s.initTenantAgentRuntime(ctx, tx, tenantId, userId); err != nil {
			return err
		}

		if _, err = dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{
			Id: adminId, TenantId: tenantId, Username: "admin", Password: hashedPwd,
			RealName: req.ContactName, Status: 1, MustChangePassword: forcePasswordChange, CreatedBy: userId,
		}).Insert(); err != nil {
			return fmt.Errorf("创建租户管理员失败: %v", err)
		}

		if err := systemservice.CreateLocalEmployeeTx(ctx, tx, tenantId, adminId); err != nil {
			return err
		}
		return s.initTenantAccess(ctx, tx, tenantId, packageMenuIds, defaultMenus, adminId, userId)
	})
	if err != nil {
		return nil, err
	}
	_ = systemservice.Audit().RecordPlatform(ctx, "tenant", "create", tenantId, nil, req)

	return &model.TenantEditOutput{Id: tenantId, AdminPassword: adminPassword}, nil
}

func (s *sTenant) initTenantAgentRuntime(
	ctx context.Context,
	tx gdb.TX,
	tenantId string,
	userId int64,
) error {
	environmentId := utility.GenID()
	if _, err := dao.AgentRuntimeEnvironment.Ctx(ctx).TX(tx).Data(do.AgentRuntimeEnvironment{
		Id: environmentId, TenantId: tenantId, Code: "default", Name: "Default Runtime",
		Description: "Default Agent runtime environment", IsDefault: true, Status: "enabled",
		CreatedBy: userId, UpdatedBy: userId,
	}).Insert(); err != nil {
		return fmt.Errorf("创建默认 Agent 运行环境失败: %w", err)
	}
	if _, err := dao.AgentConfiguration.Ctx(ctx).TX(tx).Data(do.AgentConfiguration{
		Id: utility.GenID(), TenantId: tenantId, RuntimeEnvironmentId: environmentId,
		AgentType: "task", RouteStrategy: "round_robin", BlockStrategy: "serial",
		MaxConcurrency: 100, TrustedExecution: false,
		Settings: gjson.New(map[string]any{"diagnosticIntervalSeconds": 30, "diagnosticRetentionDays": 30}),
		Revision: 1, Status: "enabled", CreatedBy: userId, UpdatedBy: userId,
	}).Insert(); err != nil {
		return fmt.Errorf("创建默认 Task Agent 配置失败: %w", err)
	}
	return nil
}

func (s *sTenant) getPackageMenuIds(ctx context.Context, packageId string) ([]int64, error) {
	if packageId == "" {
		return []int64{}, nil
	}
	val, err := dbmodel.Public(ctx, dao.TenantPackage).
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

func (s *sTenant) getDefaultMenuSeedRows(ctx context.Context) ([]menuseed.TenantMenuSeedRow, error) {
	var rows []menuseed.TenantMenuSeedRow
	columns := dao.AdminMenu.Columns()
	err := dbmodel.Shared(ctx, dao.AdminMenu).
		Fields(columns.Id, columns.Pid, columns.Level, columns.TreePath, columns.Name, columns.Title,
			columns.Path, columns.Component, columns.Icon, columns.Type, columns.AuthCode, columns.Redirect,
			columns.HideInMenu, columns.AffixTab, columns.KeepAlive, columns.Link, columns.IframeSrc,
			columns.Status, columns.Sort, columns.Remark).
		Where(do.AdminMenu{TenantId: consts.DefaultTenantId}).
		Order(columns.Level + " ASC," + columns.Sort + " ASC," + columns.Id + " ASC").
		Scan(&rows)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []menuseed.TenantMenuSeedRow{}
	}
	return rows, nil
}

func (s *sTenant) initTenantAccess(ctx context.Context, tx gdb.TX, tenantId string, packageMenuIds []int64, defaultMenus []menuseed.TenantMenuSeedRow, adminUserId, actorUserId int64) error {
	roleId := utility.GenID()
	if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Data(do.AdminRole{
		Id: roleId, TenantId: tenantId, Name: "租户管理员", Code: consts.RoleCodeTenantAdmin,
		IsBuiltin: true, DataScope: 1, Status: 1, Sort: 1,
		Remark: "租户初始化默认管理员角色", CreatedBy: actorUserId,
	}).Insert(); err != nil {
		return fmt.Errorf("创建租户管理员角色失败: %w", err)
	}

	if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{
		Id: utility.GenID(), TenantId: tenantId, UserId: adminUserId, RoleId: roleId,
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

		newId := utility.GenID()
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
				Id: utility.GenID(), TenantId: tenantId, RoleId: roleId, MenuId: newId,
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
	userId := bizctx.UserID(ctx)
	now := time.Now()
	purgeAfter := tenantArchivePurgeAfter(now)

	// 先整体校验：批量里有平台租户或待支付订单时一条都不删，避免前面的租户已经归档删除。
	for _, id := range ids {
		if err := tenantvalidation.RejectPlatformTenant(id, "删除"); err != nil {
			return err
		}
		if err := ensureNoPendingOrders(ctx, id); err != nil {
			return err
		}
	}
	for _, id := range ids {
		if _, err := tenantbackup.TenantBackup().ExportArchive(ctx, id, "删除前自动归档"); err != nil {
			return fmt.Errorf("删除前归档失败: %w", err)
		}
		err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
			// 锁住租户行后再查一次：下单对租户行加共享锁，删除会等进行中的下单提交，看得到它创建的订单。
			if _, err := dbmodel.PublicTX(ctx, tx, dao.Tenant).Fields("id").Where(do.Tenant{Id: id}).LockUpdate().Value(); err != nil && !dbmodel.IsNoRows(err) {
				return err
			}
			if err := ensureNoPendingOrders(ctx, id); err != nil {
				return err
			}
			tenantModel := dbmodel.PublicTX(ctx, tx, dao.Tenant).Where(do.Tenant{Id: id})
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
				return inputerror.Invalid("租户不存在或已删除")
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
				return inputerror.Invalid("租户删除状态已变化")
			}
			return nil
		})
		if err != nil {
			return err
		}
		_ = systemservice.Audit().RecordPlatform(ctx, "tenant", "delete", id, nil, map[string]interface{}{
			"archiveStatus": "archived",
			"purgeAfter":    purgeAfter,
		})
	}
	return nil
}

// SetStatus 修改租户状态
func (s *sTenant) SetStatus(ctx context.Context, id string, status int) error {
	if err := tenantvalidation.RejectPlatformTenant(id, "修改状态"); err != nil {
		return err
	}
	userId := bizctx.UserID(ctx)

	_, err := dbmodel.Public(ctx, dao.Tenant).
		Where(do.Tenant{Id: id}).
		Data(do.Tenant{Status: status, UpdatedBy: userId}).
		Update()
	if err == nil {
		_ = systemservice.Audit().RecordPlatform(ctx, "tenant", "status", id, nil, map[string]interface{}{"status": status})
	}
	return err
}

// Renew 租户续费，并把已过期/停用租户恢复为启用。到期时间在事务内加行锁读取后计算，与支付续期（同样加锁）串行，
// 不会用旧值覆盖对方刚续上的时长。租户的套餐必须仍然存在，否则配额无法计算。
func (s *sTenant) Renew(ctx context.Context, req *model.TenantRenewInput) (*model.TenantRenewOutput, error) {
	if err := tenantvalidation.RejectPlatformTenant(req.Id, "续费"); err != nil {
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
		if err := dbmodel.PublicTX(ctx, tx, dao.Tenant).Fields("id,package_id,expire_at").
			Where(do.Tenant{Id: req.Id}).WhereNull("deleted_at").LockUpdate().Scan(&row); err != nil && !dbmodel.IsNoRows(err) {
			return err
		}
		if row.Id == "" {
			return inputerror.Invalid("租户不存在")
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
		if _, err := dbmodel.PublicTX(ctx, tx, dao.Tenant).
			Where(do.Tenant{Id: req.Id}).
			Data(renewTenantData{
				ExpireAt: gtime.New(newExpireAt), Status: consts.TenantStatusEnabled,
				ArchiveStatus: "active", PurgeAfter: nil, UpdatedBy: userId,
			}).Update(); err != nil {
			return err
		}

		_, err = dbmodel.PublicTX(ctx, tx, dao.TenantRenewalRecord).Data(do.TenantRenewalRecord{
			Id: fmt.Sprintf("%d", utility.GenID()), TenantId: req.Id, Months: req.Months,
			OldExpireAt: row.ExpireAt, NewExpireAt: gtime.New(newExpireAt), OperatorId: userId, Remark: req.Remark,
		}).Insert()
		return err
	})
	if err != nil {
		return nil, err
	}
	_ = systemservice.Audit().RecordPlatform(ctx, "tenant", "renew", req.Id, map[string]interface{}{"expireAt": oldExpireAtText}, map[string]interface{}{
		"expireAt": newExpireAt.Format(time.RFC3339),
		"months":   req.Months,
	})

	return &model.TenantRenewOutput{ExpireAt: newExpireAt.Format(time.RFC3339)}, nil
}

// RenewRecords 获取租户续费记录。
func (s *sTenant) RenewRecords(ctx context.Context, req *model.TenantRenewRecordListInput) (*model.TenantRenewRecordListOutput, error) {
	query := dbmodel.Public(ctx, dao.TenantRenewalRecord).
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
		policy, err := systemservice.Role().CurrentFieldPolicy(ctx)
		if err != nil {
			return err
		}
		var existing []entity.TenantQuota
		if err := dbmodel.PublicTX(ctx, tx, dao.TenantQuota).Where(do.TenantQuota{TenantId: req.TenantId}).Order("id ASC").LockUpdate().Scan(&existing); err != nil && !dbmodel.IsNoRows(err) {
			return err
		}
		previous := map[string]*int64{}
		for i := range existing {
			previous[existing[i].QuotaKey] = &existing[i].QuotaValue
		}
		for _, quota := range req.Quotas {
			if err := fieldpolicy.ValidateChanged(policy, "tenant:quota.quotaValue", quota.Value, previous[quota.Key]); err != nil {
				return err
			}
		}
		userID := bizctx.UserID(ctx)
		for _, quota := range req.Quotas {
			query := dbmodel.PublicTX(ctx, tx, dao.TenantQuota).Where(do.TenantQuota{TenantId: req.TenantId, QuotaKey: quota.Key})
			if quota.Value == nil {
				if _, err := query.Clone().Data(do.TenantQuota{DeletedBy: userID}).Update(); err != nil {
					return err
				}
				if _, err := query.Delete(); err != nil {
					return err
				}
			} else if previous[quota.Key] != nil {
				if _, err := query.Data(do.TenantQuota{QuotaValue: *quota.Value, UpdatedBy: userID}).Update(); err != nil {
					return err
				}
			} else {
				if _, err := dbmodel.PublicTX(ctx, tx, dao.TenantQuota).Data(do.TenantQuota{
					Id: fmt.Sprint(utility.GenID()), TenantId: req.TenantId, QuotaKey: quota.Key,
					QuotaValue: *quota.Value, CreatedBy: userID,
				}).Insert(); err != nil {
					return err
				}
				previous[quota.Key] = quota.Value
			}
		}
		return systemservice.Audit().RecordPlatform(ctx, "tenant", "quota", req.TenantId, nil, req.Quotas)
	})
	if err != nil {
		return err
	}
	// 后台限流倍率在每个进程缓存：提交后再清本进程的缓存，避免并发读取把旧值写回；其他实例最多晚一个缓存周期生效。
	tenancy.AfterCommit(ctx, func(context.Context) { tenantruntime.Service().InvalidateRateLimitScale(req.TenantId) })
	return nil
}
