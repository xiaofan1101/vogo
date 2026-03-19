package service

import (
	"context"
	"fmt"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/grand"

	v1 "vogo/api/admin/v1"
	"vogo/internal/consts"
	"vogo/utility"
)

type sTenant struct{}

var tenantService = &sTenant{}

func Tenant() *sTenant {
	return tenantService
}

// List 获取租户分页列表
func (s *sTenant) List(ctx context.Context, req *v1.TenantListReq) (*v1.TenantListRes, error) {
	where := "t.deleted_at IS NULL"
	args := []interface{}{}
	argIdx := 1

	if req.Name != "" {
		where += fmt.Sprintf(" AND t.name ILIKE $%d", argIdx)
		args = append(args, "%"+req.Name+"%")
		argIdx++
	}
	if req.Id != "" {
		where += fmt.Sprintf(" AND t.id ILIKE $%d", argIdx)
		args = append(args, "%"+req.Id+"%")
		argIdx++
	}
	if req.PackageId != "" {
		where += fmt.Sprintf(" AND t.package_id = $%d", argIdx)
		args = append(args, req.PackageId)
		argIdx++
	}
	if req.Status > 0 {
		where += fmt.Sprintf(" AND t.status = $%d", argIdx)
		args = append(args, req.Status)
		argIdx++
	}
	if req.SchemaMode != "" {
		where += fmt.Sprintf(" AND t.schema_mode = $%d", argIdx)
		args = append(args, req.SchemaMode)
		argIdx++
	}
	if req.ContactName != "" {
		where += fmt.Sprintf(" AND t.contact_name ILIKE $%d", argIdx)
		args = append(args, "%"+req.ContactName+"%")
		argIdx++
	}

	// 查询总数
	countArgs := make([]interface{}, len(args))
	copy(countArgs, args)
	totalVal, err := g.DB().Ctx(ctx).Raw(
		"SELECT COUNT(*) FROM public.tenant t WHERE "+where, countArgs...,
	).Value()
	if err != nil {
		return nil, err
	}
	total := totalVal.Int()

	// 查询列表
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf(`
		SELECT t.id, t.name, t.package_id, COALESCE(tp.name, '') AS package_name,
		       t.schema_mode, t.contact_name, t.contact_phone, t.domain,
		       t.expire_at, t.status, t.created_at
		FROM public.tenant t
		LEFT JOIN public.tenant_package tp ON tp.id = t.package_id AND tp.deleted_at IS NULL
		WHERE %s
		ORDER BY t.sort ASC, t.created_at DESC
		LIMIT $%d OFFSET $%d
	`, where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)

	var result []v1.TenantItem
	err = g.DB().Ctx(ctx).Raw(query, args...).Scan(&result)
	if err != nil {
		return nil, err
	}
	if result == nil {
		result = []v1.TenantItem{}
	}

	return &v1.TenantListRes{Items: result, Total: total}, nil
}

// Detail 获取租户详情
func (s *sTenant) Detail(ctx context.Context, id string) (*v1.TenantDetailRes, error) {
	var result v1.TenantDetailRes
	err := g.DB().Ctx(ctx).Raw(`
		SELECT t.id, t.name, t.package_id, COALESCE(tp.name, '') AS package_name,
		       t.schema_mode, t.schema_name, t.contact_name, t.contact_phone,
		       t.contact_email, t.domain, t.logo, t.theme, t.expire_at,
		       t.grace_days, t.status, t.sort, t.remark, t.created_at
		FROM public.tenant t
		LEFT JOIN public.tenant_package tp ON tp.id = t.package_id AND tp.deleted_at IS NULL
		WHERE t.id = $1 AND t.deleted_at IS NULL
	`, id).Scan(&result)
	if err != nil {
		return nil, err
	}

	// 查询配额信息
	result.Quotas, err = s.getQuotas(ctx, id, result.PackageId)
	if err != nil {
		return nil, err
	}

	return &result, nil
}

// getQuotas 获取租户配额信息（含套餐默认值、覆盖值、当前用量）
func (s *sTenant) getQuotas(ctx context.Context, tenantId, packageId string) ([]v1.TenantQuotaInfo, error) {
	// 查询套餐默认值
	var pkg struct {
		MaxUsers   int64 `json:"maxUsers"`
		MaxStorage int64 `json:"maxStorage"`
		MaxApps    int64 `json:"maxApps"`
	}
	if packageId != "" {
		_ = g.DB().Ctx(ctx).Raw(
			`SELECT max_users, max_storage, max_apps FROM public.tenant_package WHERE id = $1 AND deleted_at IS NULL`, packageId,
		).Scan(&pkg)
	}

	// 查询覆盖值
	type quotaRow struct {
		QuotaKey   string `json:"quotaKey"`
		QuotaValue int64  `json:"quotaValue"`
	}
	var overrides []quotaRow
	_ = g.DB().Ctx(ctx).Raw(
		`SELECT quota_key, quota_value FROM public.tenant_quota WHERE tenant_id = $1 AND deleted_at IS NULL`, tenantId,
	).Scan(&overrides)

	overrideMap := make(map[string]int64)
	for _, o := range overrides {
		overrideMap[o.QuotaKey] = o.QuotaValue
	}

	// 查询当前用量
	stats, _ := s.Stats(ctx, tenantId)
	var userCount, storageUsage, appCount int64
	if stats != nil {
		userCount = stats.UserCount
		storageUsage = stats.StorageUsage
		appCount = stats.AppCount
	}

	quotas := []v1.TenantQuotaInfo{
		{Key: "max_users", PackageValue: pkg.MaxUsers, CurrentUsage: userCount},
		{Key: "max_storage", PackageValue: pkg.MaxStorage, CurrentUsage: storageUsage},
		{Key: "max_apps", PackageValue: pkg.MaxApps, CurrentUsage: appCount},
	}

	for i, q := range quotas {
		if v, ok := overrideMap[q.Key]; ok {
			quotas[i].OverrideVal = &v
		}
	}

	return quotas, nil
}

// Edit 创建或更新租户
func (s *sTenant) Edit(ctx context.Context, req *v1.TenantEditReq) (*v1.TenantEditRes, error) {
	r := ghttp.RequestFromCtx(ctx)
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")

	themeJson, _ := gjson.New(req.Theme).ToJsonString()

	// 判断是创建还是更新：查询数据库看 Id 是否已存在
	isUpdate := false
	if req.Id != "" {
		existVal, _ := g.DB().Ctx(ctx).Raw(
			`SELECT COUNT(*) FROM public.tenant WHERE id = $1 AND deleted_at IS NULL`, req.Id,
		).Value()
		isUpdate = existVal.Int() > 0
	}

	if isUpdate {
		// 更新（不允许修改 schema_mode）
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE public.tenant
			 SET name=$1, package_id=$2, contact_name=$3, contact_phone=$4, contact_email=$5,
			     domain=$6, logo=$7, theme=$8, expire_at=$9, grace_days=$10,
			     status=$11, sort=$12, remark=$13, updated_by=$14, updated_at=$15
			 WHERE id=$16 AND deleted_at IS NULL`,
			req.Name, req.PackageId, req.ContactName, req.ContactPhone, req.ContactEmail,
			req.Domain, req.Logo, themeJson, req.ExpireAt, req.GraceDays,
			req.Status, req.Sort, req.Remark, userId, now, req.Id,
		)
		if err != nil {
			return nil, err
		}
		return &v1.TenantEditRes{}, nil
	}

	// 创建新租户
	tenantId := req.Id
	if tenantId == "" {
		tenantId = fmt.Sprintf("t_%s", grand.S(8))
	}

	schemaName := "shared"
	if req.SchemaMode == "isolated" {
		schemaName = fmt.Sprintf("tenant_%s", tenantId)
	}

	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`INSERT INTO public.tenant (id, name, schema_mode, schema_name, package_id, contact_name, contact_phone, contact_email,
		 domain, logo, theme, expire_at, grace_days, status, sort, remark, created_by, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)`,
		tenantId, req.Name, req.SchemaMode, schemaName, req.PackageId,
		req.ContactName, req.ContactPhone, req.ContactEmail,
		req.Domain, req.Logo, themeJson, req.ExpireAt, req.GraceDays,
		req.Status, req.Sort, req.Remark, userId, now,
	)
	if err != nil {
		return nil, err
	}

	// 为 isolated 模式创建 schema 并初始化表结构
	if req.SchemaMode == "isolated" {
		if err := s.initIsolatedSchema(ctx, schemaName); err != nil {
			return nil, fmt.Errorf("创建租户 schema 失败: %v", err)
		}
	}

	// 创建租户管理员账号
	adminPassword := grand.S(12)
	hashedPwdBytes, _ := bcrypt.GenerateFromPassword([]byte(adminPassword), bcrypt.DefaultCost)
	hashedPwd := string(hashedPwdBytes)
	adminId := utility.GenID()
	_, err = g.DB().Ctx(ctx).Exec(ctx,
		`INSERT INTO shared.admin_user (id, tenant_id, username, password, real_name, status, created_by, created_at)
		 VALUES ($1, $2, $3, $4, $5, 1, $6, $7)`,
		adminId, tenantId, "admin", hashedPwd, req.ContactName, userId, now,
	)
	if err != nil {
		return nil, fmt.Errorf("创建租户管理员失败: %v", err)
	}

	return &v1.TenantEditRes{Id: tenantId, AdminPassword: adminPassword}, nil
}

// initIsolatedSchema 为 isolated 租户创建独立 schema 并复制表结构
func (s *sTenant) initIsolatedSchema(ctx context.Context, schemaName string) error {
	// 创建 schema
	_, err := g.DB().Ctx(ctx).Exec(ctx, fmt.Sprintf("CREATE SCHEMA IF NOT EXISTS %s", schemaName))
	if err != nil {
		return err
	}

	// 从 shared schema 复制核心表结构（不含数据）
	tables := []string{"admin_user", "admin_role", "admin_menu", "admin_user_role", "admin_role_menu", "admin_dept", "admin_post"}
	for _, table := range tables {
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			fmt.Sprintf("CREATE TABLE IF NOT EXISTS %s.%s (LIKE shared.%s INCLUDING ALL)", schemaName, table, table),
		)
		if err != nil {
			return fmt.Errorf("复制表 %s 失败: %v", table, err)
		}
	}
	return nil
}

// Delete 删除租户（软删除）
func (s *sTenant) Delete(ctx context.Context, ids []string) error {
	r := ghttp.RequestFromCtx(ctx)
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")

	for _, id := range ids {
		if id == "default" {
			return fmt.Errorf("默认租户不允许删除")
		}
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE public.tenant SET deleted_by=$1, deleted_at=$2 WHERE id=$3 AND deleted_at IS NULL`,
			userId, now, id,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

// SetStatus 修改租户状态
func (s *sTenant) SetStatus(ctx context.Context, id string, status int) error {
	if id == "default" {
		return fmt.Errorf("默认租户状态不允许修改")
	}
	r := ghttp.RequestFromCtx(ctx)
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")

	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`UPDATE public.tenant SET status=$1, updated_by=$2, updated_at=$3 WHERE id=$4 AND deleted_at IS NULL`,
		status, userId, now, id,
	)
	return err
}

// QuotaEdit 更新租户配额覆盖
func (s *sTenant) QuotaEdit(ctx context.Context, req *v1.TenantQuotaEditReq) error {
	r := ghttp.RequestFromCtx(ctx)
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")

	for _, q := range req.Quotas {
		if q.Value == nil {
			// 删除覆盖（软删除）
			_, err := g.DB().Ctx(ctx).Exec(ctx,
				`UPDATE public.tenant_quota SET deleted_by=$1, deleted_at=$2
				 WHERE tenant_id=$3 AND quota_key=$4 AND deleted_at IS NULL`,
				userId, now, req.TenantId, q.Key,
			)
			if err != nil {
				return err
			}
		} else {
			// 尝试更新，如果不存在则插入
			result, err := g.DB().Ctx(ctx).Exec(ctx,
				`UPDATE public.tenant_quota SET quota_value=$1, updated_by=$2, updated_at=$3
				 WHERE tenant_id=$4 AND quota_key=$5 AND deleted_at IS NULL`,
				*q.Value, userId, now, req.TenantId, q.Key,
			)
			if err != nil {
				return err
			}
			affected, _ := result.RowsAffected()
			if affected == 0 {
				id := fmt.Sprintf("%d", utility.GenID())
				_, err = g.DB().Ctx(ctx).Exec(ctx,
					`INSERT INTO public.tenant_quota (id, tenant_id, quota_key, quota_value, created_by, created_at)
					 VALUES ($1, $2, $3, $4, $5, $6)`,
					id, req.TenantId, q.Key, *q.Value, userId, now,
				)
				if err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// Stats 获取租户统计
func (s *sTenant) Stats(ctx context.Context, tenantId string) (*v1.TenantStatsRes, error) {
	var result v1.TenantStatsRes

	// 用户数
	userCount, err := g.DB().Ctx(ctx).Raw(
		`SELECT COUNT(*) FROM shared.admin_user WHERE tenant_id = $1 AND deleted_at IS NULL`, tenantId,
	).Value()
	if err != nil {
		return nil, err
	}
	result.UserCount = userCount.Int64()

	// 存储用量（附件大小之和，MB）
	storageVal, err := g.DB().Ctx(ctx).Raw(
		`SELECT COALESCE(SUM(size), 0) / 1048576 FROM shared.sys_attachment WHERE tenant_id = $1`, tenantId,
	).Value()
	if err != nil {
		return nil, err
	}
	result.StorageUsage = storageVal.Int64()

	// 应用数暂时返回 0（待业务扩展）
	result.AppCount = 0

	return &result, nil
}
