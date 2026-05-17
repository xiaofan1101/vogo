package service

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/admin/v1"
	"vogo/internal/consts"
	"vogo/utility"
)

type sTenantPackage struct{}

var tenantPackageService = &sTenantPackage{}

func TenantPackage() *sTenantPackage {
	return tenantPackageService
}

func tenantPackageMenuDelta(oldMenuIds, newMenuIds []int64) ([]int64, []int64) {
	oldSet := make(map[int64]struct{}, len(oldMenuIds))
	newSet := make(map[int64]struct{}, len(newMenuIds))
	for _, id := range oldMenuIds {
		oldSet[id] = struct{}{}
	}
	for _, id := range newMenuIds {
		newSet[id] = struct{}{}
	}

	added := make([]int64, 0)
	for id := range newSet {
		if _, ok := oldSet[id]; !ok {
			added = append(added, id)
		}
	}
	removed := make([]int64, 0)
	for id := range oldSet {
		if _, ok := newSet[id]; !ok {
			removed = append(removed, id)
		}
	}
	sort.Slice(added, func(i, j int) bool { return added[i] < added[j] })
	sort.Slice(removed, func(i, j int) bool { return removed[i] < removed[j] })
	return added, removed
}

func tenantMenuBusinessKey(row tenantMenuSeedRow) string {
	if row.AuthCode != "" {
		return "auth:" + row.AuthCode
	}
	if row.Path != "" {
		return "path:" + row.Path
	}
	return "name:" + row.Name
}

// List 获取套餐分页列表
func (s *sTenantPackage) List(ctx context.Context, req *v1.TenantPackageListReq) (*v1.TenantPackageListRes, error) {
	where := "tp.deleted_at IS NULL"
	args := []interface{}{}
	argIdx := 1

	if req.Name != "" {
		where += fmt.Sprintf(" AND tp.name ILIKE $%d", argIdx)
		args = append(args, "%"+req.Name+"%")
		argIdx++
	}
	if req.Code != "" {
		where += fmt.Sprintf(" AND tp.code ILIKE $%d", argIdx)
		args = append(args, "%"+req.Code+"%")
		argIdx++
	}
	if req.Status > 0 {
		where += fmt.Sprintf(" AND tp.status = $%d", argIdx)
		args = append(args, req.Status)
		argIdx++
	}

	// 查询总数
	countArgs := make([]interface{}, len(args))
	copy(countArgs, args)
	totalVal, err := g.DB().Ctx(ctx).Raw(
		"SELECT COUNT(*) FROM public.tenant_package tp WHERE "+where, countArgs...,
	).Value()
	if err != nil {
		return nil, err
	}
	total := totalVal.Int()

	// 查询列表（含关联租户数）
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf(`
		SELECT tp.id, tp.name, tp.code, tp.max_users, tp.max_storage, tp.max_apps,
		       COALESCE(tp.monthly_price_cents, 0) AS monthly_price_cents,
		       tp.status, tp.sort, tp.remark, tp.created_at,
		       COALESCE(tc.cnt, 0) AS tenant_count
		FROM public.tenant_package tp
		LEFT JOIN (
			SELECT package_id, COUNT(*) AS cnt
			FROM public.tenant
			WHERE deleted_at IS NULL
			GROUP BY package_id
		) tc ON tc.package_id = tp.id
		WHERE %s
		ORDER BY tp.sort ASC, tp.created_at DESC
		LIMIT $%d OFFSET $%d
	`, where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)

	var result []v1.TenantPackageItem
	err = g.DB().Ctx(ctx).Raw(query, args...).Scan(&result)
	if err != nil {
		return nil, err
	}
	if result == nil {
		result = []v1.TenantPackageItem{}
	}

	return &v1.TenantPackageListRes{Items: result, Total: total}, nil
}

// Detail 获取套餐详情
func (s *sTenantPackage) Detail(ctx context.Context, id string) (*v1.TenantPackageDetailRes, error) {
	var result v1.TenantPackageDetailRes
	err := g.DB().Ctx(ctx).Raw(
		`SELECT id, name, code, COALESCE(version, 1) AS version,
		        max_users, max_storage, max_apps, COALESCE(monthly_price_cents, 0) AS monthly_price_cents,
		        menu_ids, status, sort, remark, created_at
		 FROM public.tenant_package WHERE id = $1 AND deleted_at IS NULL`, id,
	).Scan(&result)
	if err != nil {
		return nil, err
	}
	// 解析 menu_ids JSON
	if result.MenuIds == nil {
		result.MenuIds = []int64{}
	}
	return &result, nil
}

// Edit 创建或更新套餐
func (s *sTenantPackage) Edit(ctx context.Context, req *v1.TenantPackageEditReq) error {
	r := ghttp.RequestFromCtx(ctx)
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")

	if err := ensurePackageMenuIdsAssignable(ctx, req.MenuIds); err != nil {
		return err
	}

	menuIdsJson, _ := gjson.New(req.MenuIds).ToJsonString()

	if req.Id != "" {
		// 更新
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE public.tenant_package
			 SET name=$1, code=$2, max_users=$3, max_storage=$4, max_apps=$5, monthly_price_cents=$6,
			     menu_ids=$7, status=$8, sort=$9, remark=$10, updated_by=$11, updated_at=$12,
			     version=COALESCE(version, 1) + 1
			 WHERE id=$13 AND deleted_at IS NULL`,
			req.Name, req.Code, req.MaxUsers, req.MaxStorage, req.MaxApps,
			req.MonthlyPriceCents, menuIdsJson, req.Status, req.Sort, req.Remark, userId, now, req.Id,
		)
		if err == nil {
			_ = Audit().RecordPlatform(ctx, "tenant_package", "edit", req.Id, nil, req)
		}
		return err
	}

	// 创建
	id := fmt.Sprintf("%d", utility.GenID())
	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`INSERT INTO public.tenant_package (id, name, code, max_users, max_storage, max_apps, monthly_price_cents, menu_ids, status, sort, remark, created_by, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)`,
		id, req.Name, req.Code, req.MaxUsers, req.MaxStorage, req.MaxApps,
		req.MonthlyPriceCents, menuIdsJson, req.Status, req.Sort, req.Remark, userId, now,
	)
	if err == nil {
		_ = Audit().RecordPlatform(ctx, "tenant_package", "create", id, nil, req)
	}
	return err
}

// Delete 删除套餐
func (s *sTenantPackage) Delete(ctx context.Context, ids []string) error {
	r := ghttp.RequestFromCtx(ctx)
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")

	for _, id := range ids {
		// 检查是否有关联的启用中租户
		countVal, err := g.DB().Ctx(ctx).Raw(
			`SELECT COUNT(*) FROM public.tenant WHERE package_id = $1 AND status = 1 AND deleted_at IS NULL`, id,
		).Value()
		if err != nil {
			return err
		}
		if countVal.Int() > 0 {
			return fmt.Errorf("套餐下存在启用中的租户，无法删除")
		}

		_, err = g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE public.tenant_package SET deleted_by=$1, deleted_at=$2 WHERE id=$3 AND deleted_at IS NULL`,
			userId, now, id,
		)
		if err != nil {
			return err
		}
		_ = Audit().RecordPlatform(ctx, "tenant_package", "delete", id, nil, map[string]interface{}{"deletedAt": now})
	}
	return nil
}

// SetStatus 修改套餐状态
func (s *sTenantPackage) SetStatus(ctx context.Context, id string, status int) error {
	r := ghttp.RequestFromCtx(ctx)
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")

	// 停用时检查是否有关联的启用中租户
	if status == consts.StatusDisabled {
		countVal, err := g.DB().Ctx(ctx).Raw(
			`SELECT COUNT(*) FROM public.tenant WHERE package_id = $1 AND status = 1 AND deleted_at IS NULL`, id,
		).Value()
		if err != nil {
			return err
		}
		if countVal.Int() > 0 {
			return fmt.Errorf("套餐下存在启用中的租户，请先处理后再停用")
		}
	}

	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`UPDATE public.tenant_package SET status=$1, updated_by=$2, updated_at=$3 WHERE id=$4 AND deleted_at IS NULL`,
		status, userId, now, id,
	)
	if err == nil {
		_ = Audit().RecordPlatform(ctx, "tenant_package", "status", id, nil, map[string]interface{}{"status": status})
	}
	return err
}

// SyncPreview 预览套餐菜单同步影响。
func (s *sTenantPackage) SyncPreview(ctx context.Context, id string) (*v1.TenantPackageSyncPreviewRes, error) {
	detail, err := s.Detail(ctx, id)
	if err != nil {
		return nil, err
	}
	countVal, err := g.DB().Ctx(ctx).Raw(
		`SELECT COUNT(*) FROM public.tenant WHERE package_id = $1 AND deleted_at IS NULL`, id,
	).Value()
	if err != nil {
		return nil, err
	}
	return &v1.TenantPackageSyncPreviewRes{
		PackageId:      id,
		PackageVersion: detail.Version,
		TenantCount:    countVal.Int(),
		MenuCount:      len(detail.MenuIds),
		MenuIds:        detail.MenuIds,
	}, nil
}

// Sync 将套餐菜单同步到已关联租户，默认只新增缺失菜单。
func (s *sTenantPackage) Sync(ctx context.Context, req *v1.TenantPackageSyncReq) (*v1.TenantPackageSyncRes, error) {
	r := ghttp.RequestFromCtx(ctx)
	userId := int64(0)
	if r != nil {
		userId = r.GetCtxVar(consts.CtxKeyUserId).Int64()
	}

	detail, err := s.Detail(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	defaultMenus, err := Tenant().getDefaultMenuSeedRows(ctx)
	if err != nil {
		return nil, err
	}

	var tenants []tenantScope
	err = g.DB().Ctx(ctx).Raw(
		`SELECT id, schema_mode, schema_name
		   FROM public.tenant
		  WHERE package_id = $1 AND deleted_at IS NULL
		  ORDER BY id ASC`,
		req.Id,
	).Scan(&tenants)
	if err != nil {
		return nil, err
	}

	for _, scope := range tenants {
		if err := s.syncTenantMenus(ctx, scope, detail.MenuIds, defaultMenus, req.RemoveMissing, userId); err != nil {
			_ = s.recordSync(ctx, req.Id, detail.Version, len(tenants), !req.RemoveMissing, userId, "failed", err.Error())
			return nil, err
		}
	}
	if err := s.recordSync(ctx, req.Id, detail.Version, len(tenants), !req.RemoveMissing, userId, "success", ""); err != nil {
		return nil, err
	}
	_ = Audit().RecordPlatform(ctx, "tenant_package", "sync", req.Id, nil, map[string]interface{}{
		"tenantCount":   len(tenants),
		"removeMissing": req.RemoveMissing,
		"version":       detail.Version,
	})
	return &v1.TenantPackageSyncRes{TenantCount: len(tenants)}, nil
}

func (s *sTenantPackage) syncTenantMenus(ctx context.Context, scope tenantScope, packageMenuIds []int64, defaultMenus []tenantMenuSeedRow, removeMissing bool, actorUserId int64) error {
	schemaName, err := resolveTenantDataSchema(scope.SchemaMode, scope.SchemaName)
	if err != nil {
		return err
	}
	allowed := buildTenantSeedMenuAllowSet(defaultMenus, packageMenuIds)
	now := time.Now().Format("2006-01-02 15:04:05")

	return g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if err := setTenantScopeTx(ctx, tx, scope.Id, schemaName); err != nil {
			return err
		}
		return s.syncTenantMenusTx(ctx, tx, scope.Id, allowed, defaultMenus, removeMissing, actorUserId, now)
	})
}

func (s *sTenantPackage) syncTenantMenusTx(ctx context.Context, tx gdb.TX, tenantId string, allowed map[int64]bool, defaultMenus []tenantMenuSeedRow, removeMissing bool, actorUserId int64, now string) error {
	type existingMenuRow struct {
		Id       int64  `json:"id"`
		Name     string `json:"name"`
		Path     string `json:"path"`
		AuthCode string `json:"auth_code"`
	}
	var existing []existingMenuRow
	if err := tx.Ctx(ctx).Raw(
		`SELECT id, name, path, auth_code FROM admin_menu WHERE tenant_id = $1 AND deleted_at IS NULL`,
		tenantId,
	).Scan(&existing); err != nil {
		return err
	}

	existingByKey := make(map[string]int64, len(existing))
	for _, row := range existing {
		existingByKey[tenantMenuBusinessKey(tenantMenuSeedRow{Name: row.Name, Path: row.Path, AuthCode: row.AuthCode})] = row.Id
	}

	var adminRoleIds []int64
	if err := tx.Ctx(ctx).Raw(
		`SELECT id FROM admin_role WHERE tenant_id = $1 AND code = 'tenant_admin' AND deleted_at IS NULL`,
		tenantId,
	).Scan(&adminRoleIds); err != nil {
		return err
	}

	idMap := map[int64]int64{0: 0}
	treePathMap := map[int64]string{0: "0/"}
	defaultKeys := make(map[string]struct{}, len(defaultMenus))
	allowedKeys := make(map[string]struct{}, len(allowed))

	for _, row := range defaultMenus {
		key := tenantMenuBusinessKey(row)
		defaultKeys[key] = struct{}{}
		if !allowed[row.Id] {
			continue
		}
		allowedKeys[key] = struct{}{}
		if existingId, ok := existingByKey[key]; ok {
			idMap[row.Id] = existingId
			if row.Pid == 0 {
				treePathMap[row.Id] = "0/"
			}
			continue
		}

		newPid := int64(0)
		treePath := "0/"
		if row.Pid > 0 {
			parentId, ok := idMap[row.Pid]
			if !ok {
				continue
			}
			newPid = parentId
			treePath = fmt.Sprintf("%s%d/", treePathMap[row.Pid], parentId)
		}

		newId := utility.GenID()
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO admin_menu
			 (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, auth_code,
			  redirect, hide_in_menu, affix_tab, status, sort, remark, created_by, created_at)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20)`,
			newId, tenantId, newPid, row.Level, treePath, row.Name, row.Title, row.Path, row.Component, row.Icon,
			row.Type, row.AuthCode, row.Redirect, row.HideInMenu, row.AffixTab, row.Status, row.Sort,
			row.Remark, actorUserId, now,
		); err != nil {
			return err
		}
		for _, roleId := range adminRoleIds {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO admin_role_menu (id, tenant_id, role_id, menu_id, created_at)
				 VALUES ($1, $2, $3, $4, $5)
				 ON CONFLICT DO NOTHING`,
				utility.GenID(), tenantId, roleId, newId, now,
			); err != nil {
				return err
			}
		}

		idMap[row.Id] = newId
		treePathMap[row.Id] = treePath
	}

	if !removeMissing {
		return nil
	}
	for key, menuId := range existingByKey {
		if _, isDefaultMenu := defaultKeys[key]; !isDefaultMenu {
			continue
		}
		if _, ok := allowedKeys[key]; ok {
			continue
		}
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM admin_role_menu WHERE tenant_id = $1 AND menu_id = $2`,
			tenantId, menuId,
		); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE admin_menu SET deleted_by=$1, deleted_at=$2 WHERE tenant_id = $3 AND id = $4 AND deleted_at IS NULL`,
			actorUserId, now, tenantId, menuId,
		); err != nil {
			return err
		}
	}
	return nil
}

func (s *sTenantPackage) recordSync(ctx context.Context, packageId string, version, tenantCount int, addOnly bool, operatorId int64, status, errText string) error {
	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`INSERT INTO public.tenant_package_sync_record
			(id, package_id, package_version, tenant_count, add_only, operator_id, status, error, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NOW())`,
		fmt.Sprintf("%d", utility.GenID()), packageId, version, tenantCount, addOnly, operatorId, status, errText,
	)
	return err
}
