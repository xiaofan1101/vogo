package tenant

import (
	"context"
	"crypto/rand"
	"errors"
	"math/big"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/util/grand"
	"github.com/lib/pq"
	"golang.org/x/crypto/bcrypt"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/operlog"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	tenantvalidation "vogo/internal/library/tenancy/validation"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemaccess "vogo/internal/service/system/access"
	systemconfig "vogo/internal/service/system/config"
	tenantruntime "vogo/internal/service/tenant/runtime"
	"vogo/utility/snowflake"
)

// 新增租户只把输入写进 public.tenant_provision，由后台任务建好租户（tenant_provision_worker.go）。建一个租户要给每张
// 租户业务表建分区并挂到父表上，耗时约 8.5 毫秒 × 已有租户数（1000 个租户时 8.5 秒），放在网页请求里会撞上请求里
// 单条语句 30 秒的上限（tenancy.RequestStatementTimeout）。

const (
	tenantProvisionPending = "pending"
	tenantProvisionRunning = "running"
	tenantProvisionFailed  = "failed"
	// tenantProvisionListLimit 是创建中和创建失败的租户列表最多返回的行数：正常只有刚提交的几个，失败的会被重试或取消。
	tenantProvisionListLimit = 200
	// tenantAdminPasswordLength 是新租户管理员初始密码的长度。
	tenantAdminPasswordLength = 12
	// tenantIdAlphabet 是系统生成租户号用的字符：小写字母和数字，去掉容易看错的 0、o、1、l、i，共 31 个。
	tenantIdAlphabet = "abcdefghjkmnpqrstuvwxyz23456789"
	// generatedTenantIdLength 是系统生成的租户号长度：31^10 ≈ 8.2 × 10^14 种。请求头 X-Tenant-Id 带着租户号，
	// 越长越难被人逐个猜出别的租户的租户号。
	generatedTenantIdLength = 10
	// tenantIdAttempts 是生成的租户号撞上已有租户号时最多生成的次数，用完还撞就报「没能生成可用的租户编号」。
	tenantIdAttempts = 5
	// tenantIdGenerationFailed 是系统生成的租户号用不了时给平台管理员看的编码：管理员没有选过编号，提示他联系研发。
	tenantIdGenerationFailed = "tenant.id_generation_failed"
	// tenantQuotaCode 是调整租户配额的权限码（配额接口的权限码），新增时一起设置配额也要它。
	tenantQuotaCode = "tenant:quota"
	// tenantArchivePurged 是数据已清除的租户的归档状态（public.tenant.archive_status）：只剩租户行和备份，可以重新开通。
	tenantArchivePurged = "purged"
	// tenantPurgedPageSizeMax 是数据已清除的租户列表每页最多的条数。
	tenantPurgedPageSizeMax = 100
)

// enqueueTenantProvision 校验新增租户的输入并排进后台创建，返回只显示这一次的管理员初始密码。新增的租户号由系统生成，
// 不用请求里的；租户号和域名在租户表和创建中的租户里都不能已被占用：创建中的先占住，提交后到建好之前别人不能再用。
// reprovision 表示用数据已清除的租户的原租户号（req.Id）重新开通（调用方已核对过），租户表里那一行旧的不算占用，
// 后台建租户时删掉它再从零建。
func (s *sTenant) enqueueTenantProvision(ctx context.Context, req *model.TenantEditInput, expireAt *gtime.Time, userId int64, reprovision bool) (*model.TenantEditOutput, error) {
	tenantId := req.Id
	if !reprovision {
		var err error
		if tenantId, err = s.allocateTenantId(ctx); err != nil {
			return nil, err
		}
	} else if err := ensureReprovisionIdFree(ctx, tenantId); err != nil {
		return nil, err
	}
	if err := tenantvalidation.ValidateTenantId(tenantId); err != nil {
		return nil, err
	}
	if err := tenantvalidation.RejectPlatformTenant(tenantId, "tenant.platform_tenant_cannot_recreate"); err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.PackageId) == "" {
		return nil, inputerror.Invalid("tenant.package_required")
	}
	if expireAt == nil {
		return nil, inputerror.Invalid("tenant.expire_at_required")
	}
	quotaOverrides, err := tenantCreateQuotaOverrides(ctx, req.Quotas)
	if err != nil {
		return nil, err
	}
	if err := ensureTenantPackageAssignable(ctx, req.PackageId, true); err != nil {
		return nil, err
	}
	if err := ensureTenantDomainFree(ctx, req.Domain); err != nil {
		return nil, err
	}
	adminPassword := grand.S(tenantAdminPasswordLength)
	hash, err := bcrypt.GenerateFromPassword([]byte(adminPassword), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	_, err = pgmodel.Public(ctx, dao.TenantProvision).Data(do.TenantProvision{
		TenantId: tenantId, Name: req.Name, PackageId: req.PackageId, ContactName: req.ContactName,
		ContactPhone: req.ContactPhone, ContactEmail: req.ContactEmail, Domain: req.Domain, ExpireAt: expireAt,
		GraceDays: req.GraceDays, Status: req.Status, Sort: req.Sort, Remark: req.Remark, QuotaOverrides: gjson.New(quotaOverrides),
		Reprovision: reprovision,
		AdminUserId: snowflake.GenID(), AdminPasswordHash: string(hash),
		AdminMustChangePassword: systemconfig.Config().RuntimeBool(ctx, "security.password.forceChangeOnReset", false),
		CreatedBy:               userId, State: tenantProvisionPending,
	}).Insert()
	if err = tenantProvisionConflict(ctx, err, reprovision); err != nil {
		return nil, err
	}
	action := "create"
	if reprovision {
		action = "reprovision"
	}
	operlog.Record(ctx, "tenant", action, tenantId, nil, req)
	tenancy.AfterCommit(ctx, func(context.Context) { wakeTenantProvisioner() })
	return &model.TenantEditOutput{Id: tenantId, AdminPassword: adminPassword, Provisioning: true}, nil
}

// tenantCreateQuotaOverrides 校验新增时一起设置的配额覆盖值，返回填了值的配额项（没填值的用默认值）。校验同配额接口
// （QuotaEdit）：配额项有效、取值在范围内；填了值时要有配额接口的权限码，字段权限要能改配额覆盖值。
func tenantCreateQuotaOverrides(ctx context.Context, quotas []model.TenantQuotaParam) (map[string]int64, error) {
	overrides := map[string]int64{}
	for _, quota := range quotas {
		err := tenantruntime.ValidateQuotaKey(quota.Key)
		if err == nil && quota.Value != nil {
			err = tenantruntime.ValidateQuotaValue(quota.Key, *quota.Value)
		}
		if err != nil {
			return nil, err
		}
		if quota.Value == nil {
			delete(overrides, quota.Key)
			continue
		}
		overrides[quota.Key] = *quota.Value
	}
	if len(overrides) == 0 {
		return overrides, nil
	}
	if err := systemaccess.RequireAccessCode(ctx, tenantQuotaCode, "tenant.quota_forbidden"); err != nil {
		return nil, err
	}
	policy, err := systemaccess.CurrentFieldPolicy(ctx)
	if err != nil {
		return nil, err
	}
	for _, value := range overrides {
		if err := fieldpolicy.ValidateChanged(policy, "tenant.quotaOverrides", &value, (*int64)(nil)); err != nil {
			return nil, err
		}
	}
	return overrides, nil
}

// generateTenantId 用 crypto/rand 生成一个 generatedTenantIdLength 位的租户号（字符见 tenantIdAlphabet）。
func generateTenantId() (string, error) {
	size := big.NewInt(int64(len(tenantIdAlphabet)))
	id := make([]byte, generatedTenantIdLength)
	for i := range id {
		n, err := rand.Int(rand.Reader, size)
		if err != nil {
			return "", err
		}
		id[i] = tenantIdAlphabet[n.Int64()]
	}
	return string(id), nil
}

// allocateTenantId 生成一个没被租户和创建中的租户占用的租户号，撞上了重新生成，最多 tenantIdAttempts 次；
// 次次都撞上说明生成或去重出了问题，记 Error 日志、提示管理员联系研发。两个人同时生成到同一个租户号时，开头的检查
// 都查不到，后排队的一方在插入时撞上主键（tenantProvisionConflict）。
func (s *sTenant) allocateTenantId(ctx context.Context) (string, error) {
	generate := s.newTenantId
	if generate == nil {
		generate = generateTenantId
	}
	for range tenantIdAttempts {
		tenantId, err := generate()
		if err != nil {
			return "", err
		}
		used, err := tenantIdUsed(ctx, tenantId, false)
		if err != nil || !used {
			return tenantId, err
		}
	}
	g.Log().Errorf(ctx, "新增租户没能生成可用的租户号：连续生成 %d 次都已被占用", tenantIdAttempts)
	return "", inputerror.Invalid(tenantIdGenerationFailed)
}

// ensureReprovisionIdFree 确认重新开通用的原租户号没被别的创建中的租户占用。
func ensureReprovisionIdFree(ctx context.Context, tenantId string) error {
	used, err := tenantIdUsed(ctx, tenantId, true)
	if err != nil {
		return err
	}
	if used {
		return inputerror.Invalid("tenant.id_taken")
	}
	return nil
}

// tenantIdUsed 查租户号是否被租户（含已删除、已清除的）或创建中的租户占用；重新开通时不看租户表（那一行是
// 已清除的旧租户），只看创建中的租户。
func tenantIdUsed(ctx context.Context, tenantId string, reprovision bool) (bool, error) {
	if !reprovision {
		used, err := pgmodel.Public(ctx, dao.Tenant).Unscoped().Where(do.Tenant{Id: tenantId}).Count()
		if err != nil || used > 0 {
			return used > 0, err
		}
	}
	used, err := pgmodel.Public(ctx, dao.TenantProvision).Where(do.TenantProvision{TenantId: tenantId}).Count()
	return used > 0, err
}

// ensureTenantDomainFree 确认域名（不区分大小写）没被未删除的租户和创建中的租户占用；不绑定域名时不检查。
func ensureTenantDomainFree(ctx context.Context, domain string) error {
	host := strings.ToLower(domain)
	if host == "" {
		return nil
	}
	used, err := pgmodel.Public(ctx, dao.Tenant).Where(consts.TenantDomainCondition, host).Count()
	if err != nil {
		return err
	}
	if used > 0 {
		return inputerror.Invalid("tenant.domain_taken")
	}
	return ensureProvisionDomainFree(ctx, host)
}

// ensureProvisionDomainFree 确认域名没被创建中的租户先占住（条件和 uk_tenant_provision_domain 的 WHERE 一致才用得上它）。
func ensureProvisionDomainFree(ctx context.Context, domain string) error {
	host := strings.ToLower(domain)
	if host == "" {
		return nil
	}
	used, err := pgmodel.Public(ctx, dao.TenantProvision).Where(consts.TenantDomainCondition, host).Count()
	if err != nil {
		return err
	}
	if used > 0 {
		return inputerror.Invalid("tenant.domain_taken")
	}
	return nil
}

// tenantProvisionConflict 把排队时撞上的唯一约束换成给操作人看的报错：两个排队的租户号相同或域名相同时，开头的检查
// 都查不到，后插入的一方等先插入的一方提交后在这里失败。租户号相同时，重新开通是两个人同时重新开通同一个租户（报
// 「已被占用」）；新增是系统生成的租户号恰好相同，管理员没有选过编号，记 Error 日志、提示联系研发。
func tenantProvisionConflict(ctx context.Context, err error, reprovision bool) error {
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == "23505" {
		switch pqErr.Constraint {
		case "tenant_provision_pkey":
			if reprovision {
				return inputerror.Invalid("tenant.id_taken")
			}
			g.Log().Error(ctx, "新增租户排队时系统生成的租户号撞上了别的创建中的租户")
			return inputerror.Invalid(tenantIdGenerationFailed)
		case "uk_tenant_provision_domain":
			return inputerror.Invalid("tenant.domain_taken")
		}
	}
	return err
}

// ListPurged 列出数据已清除的租户（按删除前归档完成的时间倒序）：它们只能导出备份，可以用原租户号重新开通。Keyword 按租户号或名称搜。
func (s *sTenant) ListPurged(ctx context.Context, req *model.TenantPurgedListInput) (*model.TenantPurgedListOutput, error) {
	columns := dao.Tenant.Columns()
	buildModel := func() *gdb.Model {
		query := pgmodel.Public(ctx, dao.Tenant).Unscoped().
			Where(do.Tenant{ArchiveStatus: tenantArchivePurged}).WhereNotNull(columns.DeletedAt)
		if keyword := strings.TrimSpace(req.Keyword); keyword != "" {
			query = query.Where("(id ILIKE ? OR name ILIKE ?)", pgmodel.LikeContains(keyword), pgmodel.LikeContains(keyword))
		}
		return query
	}
	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}
	pageSize := min(max(req.PageSize, 1), tenantPurgedPageSizeMax)
	items := []model.TenantPurgedItem{}
	if err = buildModel().Fields(columns.Id, columns.Name, columns.ArchivedAt).
		OrderDesc(columns.ArchivedAt).OrderAsc(columns.Id).Page(max(req.Page, 1), pageSize).Scan(&items); err != nil {
		return nil, err
	}
	return &model.TenantPurgedListOutput{Items: items, Total: total}, nil
}

// ListProvisions 列出创建中和创建失败的租户，按提交时间排；失败原因按查看人的语言显示。
func (s *sTenant) ListProvisions(ctx context.Context) (*model.TenantProvisionListOutput, error) {
	columns := dao.TenantProvision.Columns()
	var rows []entity.TenantProvision
	if err := pgmodel.Public(ctx, dao.TenantProvision).
		Fields(columns.TenantId, columns.Name, columns.State, columns.Error, columns.TextParams, columns.CreatedAt).
		Order(columns.CreatedAt + " ASC," + columns.TenantId + " ASC").
		Limit(tenantProvisionListLimit).
		Scan(&rows); err != nil {
		return nil, err
	}
	items := make([]model.TenantProvisionItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, model.TenantProvisionItem{
			Id: row.TenantId, Name: row.Name, State: row.State, Error: tenantProvisionErrorText(ctx, row), CreatedAt: row.CreatedAt,
		})
	}
	return &model.TenantProvisionListOutput{Items: items}, nil
}

// tenantProvisionErrorText 按查看人的语言渲染失败原因：error 列存编码，text_params 列存参数。
func tenantProvisionErrorText(ctx context.Context, row entity.TenantProvision) string {
	if row.Error == "" {
		return ""
	}
	params := ""
	if row.TextParams != nil {
		params = row.TextParams.MustToJsonString()
	}
	return i18n.Stored(ctx, row.Error, params)
}

// RetryProvision 把创建失败的租户重新排队：尝试次数和失败原因清空，唤醒后台任务。
func (s *sTenant) RetryProvision(ctx context.Context, tenantId string) error {
	if err := operlog.Require(ctx); err != nil {
		return err
	}
	result, err := pgmodel.Public(ctx, dao.TenantProvision).
		Where(do.TenantProvision{TenantId: tenantId, State: tenantProvisionFailed}).
		Data(do.TenantProvision{State: tenantProvisionPending, Attempts: 0, Error: "", TextParams: i18n.ParamsJSON(nil)}).
		Update()
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return tenantProvisionStateError(ctx, tenantId, "tenant.provision_not_failed")
	}
	operlog.Record(ctx, "tenant", "retry", tenantId, nil, nil)
	tenancy.AfterCommit(ctx, func(context.Context) { wakeTenantProvisioner() })
	return nil
}

// CancelProvision 取消一个排队或创建失败的租户，删掉这一行，租户号和域名随之放开。正在创建的不能取消：后台任务
// 可能马上就建好。
func (s *sTenant) CancelProvision(ctx context.Context, tenantId string) error {
	if err := operlog.Require(ctx); err != nil {
		return err
	}
	result, err := pgmodel.Public(ctx, dao.TenantProvision).
		Where(do.TenantProvision{TenantId: tenantId}).
		WhereIn(dao.TenantProvision.Columns().State, []string{tenantProvisionPending, tenantProvisionFailed}).
		Delete()
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return tenantProvisionStateError(ctx, tenantId, "tenant.provision_running")
	}
	operlog.Record(ctx, "tenant", "cancel", tenantId, nil, nil)
	return nil
}

// tenantProvisionStateError 说明重试、取消为什么没改到这一行：已经建好或已取消（行不在了）、正在创建，或者状态不对
// （wrongStateKey）。
func tenantProvisionStateError(ctx context.Context, tenantId, wrongStateKey string) error {
	state, err := pgmodel.Public(ctx, dao.TenantProvision).Fields(dao.TenantProvision.Columns().State).
		Where(do.TenantProvision{TenantId: tenantId}).Value()
	if err != nil && !pgmodel.IsNoRows(err) {
		return err
	}
	switch {
	case state.IsEmpty():
		return inputerror.Invalid("tenant.provision_not_found")
	case state.String() == tenantProvisionRunning:
		return inputerror.Invalid("tenant.provision_running")
	}
	return inputerror.Invalid(wrongStateKey)
}
