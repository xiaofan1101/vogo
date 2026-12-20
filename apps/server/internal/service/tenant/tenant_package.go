package tenant

import (
	"context"
	"fmt"
	"sort"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/operlog"
	"vogo/internal/library/pgmodel"
	recyclecatalog "vogo/internal/library/recyclecatalog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/service/audituser"
	systemaccess "vogo/internal/service/system/access"
	systemconfig "vogo/internal/service/system/config"
	"vogo/internal/service/system/menuseed"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
)

type TenantPackageService struct {
	configSvc *systemconfig.Service
	tenantSvc *TenantService
}

func NewTenantPackageService() *TenantPackageService {
	return &TenantPackageService{
		configSvc: systemconfig.New(),
		tenantSvc: Default(),
	}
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

// List 获取套餐分页列表
func (s *TenantPackageService) List(ctx context.Context, req *model.TenantPackageListInput) (*model.TenantPackageListOutput, error) {
	buildModel := func() *gdb.Model {
		model := pgmodel.Public(ctx, dao.TenantPackage).
			As("tp").
			LeftJoin("(SELECT package_id,COUNT(*) AS cnt FROM public.tenant WHERE deleted_at IS NULL GROUP BY package_id) tc", "tc.package_id=tp.id")
		if req.Name != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "tp.name ILIKE ?"), pgmodel.LikeContains(req.Name))
		}
		if req.Code != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "tp.code ILIKE ?"), pgmodel.LikeContains(req.Code))
		}
		if req.Status > 0 {
			model = model.Where("tp.status", req.Status)
		}
		return model
	}

	total, _, err := pgmodel.ListTotal(ctx, buildModel())
	if err != nil {
		return nil, err
	}

	offset := (req.Page - 1) * req.PageSize
	var result []model.TenantPackageItem
	if err = buildModel().
		Fields(`tp.id, tp.name, tp.code, tp.max_users, tp.max_storage,
			        COALESCE(tp.monthly_price_cents, 0) AS monthly_price_cents, tp.allow_custom_brand,
		        tp.status, tp.sort, tp.remark, tp.created_by, tp.updated_by, tp.created_at, tp.updated_at,
		        COALESCE(tc.cnt, 0) AS tenant_count`).
		Order(listfilter.Order(ctx, "tenantPackage", "tp.", "tp.sort ASC, tp.id ASC")).
		Limit(offset, req.PageSize).
		Scan(&result); err != nil {
		return nil, err
	}
	if result == nil {
		result = []model.TenantPackageItem{}
	}
	if err := audituser.Fill(ctx, consts.DefaultTenantId, result, func(item *model.TenantPackageItem) *model.AuditInfo {
		return &item.AuditInfo
	}); err != nil {
		return nil, err
	}

	return &model.TenantPackageListOutput{Items: result, Total: total}, nil
}

// Detail 获取套餐详情
func (s *TenantPackageService) Detail(ctx context.Context, id string) (*model.TenantPackageDetailOutput, error) {
	var result model.TenantPackageDetailOutput
	err := pgmodel.Public(ctx, dao.TenantPackage).
		Fields(`id, name, code, COALESCE(version, 1) AS version,
		        max_users, max_storage, COALESCE(monthly_price_cents, 0) AS monthly_price_cents, allow_custom_brand,
		        menu_ids, status, sort, remark, created_at`).
		Where(do.TenantPackage{Id: id}).
		Scan(&result)
	if err != nil && !pgmodel.IsNoRows(err) {
		return nil, err
	}
	if result.Id == "" {
		return nil, inputerror.Invalid("tenant.package_not_found")
	}
	// 解析 menu_ids JSON
	if result.MenuIds == nil {
		result.MenuIds = []int64{}
	}
	return &result, nil
}

// Create 新增套餐
func (s *TenantPackageService) Create(ctx context.Context, req *model.TenantPackageCreateInput) error {
	if err := operlog.Require(ctx); err != nil {
		return err
	}
	userId := bizctx.UserID(ctx)

	if err := systemaccess.EnsurePackageMenuIdsAssignable(ctx, req.MenuIds); err != nil {
		return err
	}

	position, orderErr := pgmodel.ManualOrder(pgmodel.Public(ctx, dao.TenantPackage), req.Sort, true, 0)
	if orderErr != nil {
		return orderErr
	}

	// 创建
	id := fmt.Sprintf("%d", snowflake.GenID())
	_, err := pgmodel.Public(ctx, dao.TenantPackage).Data(do.TenantPackage{
		Id:                id,
		Name:              req.Name,
		Code:              req.Code,
		MaxUsers:          req.MaxUsers,
		MaxStorage:        req.MaxStorage,
		MonthlyPriceCents: req.MonthlyPriceCents,
		AllowCustomBrand:  req.AllowCustomBrand,
		MenuIds:           gjson.New(req.MenuIds),
		Status:            req.Status,
		Sort:              position,
		Remark:            req.Remark,
		CreatedBy:         userId,
	}).Insert()
	if err == nil {
		operlog.Record(ctx, "tenant_package", "create", id, nil, req)
	}
	return err
}

// Update 修改套餐
func (s *TenantPackageService) Update(ctx context.Context, req *model.TenantPackageUpdateInput) error {
	if req.Id == "" {
		return inputerror.Invalid("common.id_required")
	}
	if err := operlog.Require(ctx); err != nil {
		return err
	}
	userId := bizctx.UserID(ctx)

	if err := systemaccess.EnsurePackageMenuIdsAssignable(ctx, req.MenuIds); err != nil {
		return err
	}

	position, orderErr := pgmodel.ManualOrder(pgmodel.Public(ctx, dao.TenantPackage), req.Sort, false, 0)
	if orderErr != nil {
		return orderErr
	}

	result, err := pgmodel.Public(ctx, dao.TenantPackage).
		Where(do.TenantPackage{Id: req.Id}).
		Data(do.TenantPackage{
			Name:              req.Name,
			Code:              req.Code,
			MaxUsers:          req.MaxUsers,
			MaxStorage:        req.MaxStorage,
			MonthlyPriceCents: req.MonthlyPriceCents,
			AllowCustomBrand:  req.AllowCustomBrand,
			MenuIds:           gjson.New(req.MenuIds),
			Status:            req.Status,
			Sort:              position,
			Remark:            req.Remark,
			UpdatedBy:         userId,
			Version:           gdb.Raw("COALESCE(version, 1) + 1"),
		}).
		Update()
	err = pgmodel.RequireAffected(result, err, 1, "tenant.package_not_found")
	if err == nil {
		operlog.Record(ctx, "tenant_package", "update", req.Id, nil, req)
		// 「允许自定义品牌」可能变了，使用这个套餐的租户都要重新读取品牌；提交后再清缓存。
		tenancy.AfterCommit(ctx, func(ctx context.Context) {
			s.configSvc.InvalidatePublicProfile(ctx, consts.DefaultTenantId)
		})
	}
	return err
}

// Delete 删除套餐
func (s *TenantPackageService) Delete(ctx context.Context, ids []string) error {
	if err := operlog.Require(ctx); err != nil {
		return err
	}
	ids, err := batchids.NormalizeStrings(ids)
	if err != nil {
		return err
	}
	userId := bizctx.UserID(ctx)

	for _, id := range ids {
		if err := deleteTenantPackage(ctx, id, userId); err != nil {
			return err
		}
		operlog.Record(ctx, "tenant_package", "delete", id, nil, map[string]interface{}{"deletedBy": userId})
	}
	return nil
}

// deleteTenantPackage 先对套餐行加排他锁再检查引用：给租户分配套餐、下单、付款都对套餐行加共享锁（lockTenantPackageTx），
// 删除会等它们提交后再检查，不会在检查之后又冒出指向它的租户或订单。
// 还在用这个套餐的租户（含停用、过期，删除后未清除、仍可恢复的归档租户，以及创建中和创建失败的租户）或待支付订单存在时都不能删除：
// 套餐缺失时租户配额无法计算，续费、恢复或付款后租户也拿不到套餐。
func deleteTenantPackage(ctx context.Context, id string, userId int64) error {
	return g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		locked, err := pgmodel.PublicTX(ctx, tx, dao.TenantPackage).Fields("id").Where(do.TenantPackage{Id: id}).WhereNull("deleted_at").LockUpdate().Value()
		if err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if locked.IsEmpty() {
			return inputerror.Invalid("tenant.package_not_found_or_deleted")
		}
		tenants, err := pgmodel.PublicTX(ctx, tx, dao.Tenant).Unscoped().Where(do.Tenant{PackageId: id}).WhereNot("archive_status", "purged").Count()
		if err != nil {
			return err
		}
		if tenants == 0 {
			// 创建中和创建失败的租户也算：后台建租户时要用它，失败的重试也要用它。排队和建租户都对套餐行加共享锁。
			if tenants, err = pgmodel.PublicTX(ctx, tx, dao.TenantProvision).Where(do.TenantProvision{PackageId: id}).Count(); err != nil {
				return err
			}
		}
		if tenants > 0 {
			return inputerror.Invalid("tenant.package_has_tenants")
		}
		pending, err := pgmodel.PublicTX(ctx, tx, dao.TenantOrder).
			Where(do.TenantOrder{PackageId: id, Status: consts.TenantOrderStatusPending}).WhereNull("deleted_at").
			Count()
		if err != nil {
			return err
		}
		if pending > 0 {
			return inputerror.Invalid("tenant.package_has_pending_orders")
		}
		if _, err = pgmodel.PublicTX(ctx, tx, dao.TenantPackage).Where(do.TenantPackage{Id: id}).Data(do.TenantPackage{DeletedBy: userId}).Update(); err != nil {
			return err
		}
		_, err = pgmodel.PublicTX(ctx, tx, dao.TenantPackage).Where(do.TenantPackage{Id: id}).Delete()
		return err
	})
}

// SetStatus 修改套餐状态
func (s *TenantPackageService) SetStatus(ctx context.Context, ids []string, status int) error {
	if err := operlog.Require(ctx); err != nil {
		return err
	}
	if status != consts.StatusEnabled && status != consts.StatusDisabled {
		return inputerror.Invalid("tenant.package_status_invalid")
	}
	ids, err := batchids.NormalizeStrings(ids)
	if err != nil {
		return err
	}
	userId := bizctx.UserID(ctx)

	// 停用时检查是否有关联的启用中租户
	if status == consts.StatusDisabled {
		count, err := pgmodel.Public(ctx, dao.Tenant).
			Where(do.Tenant{Status: consts.TenantStatusEnabled}).WhereIn("package_id", ids).
			Count()
		if err != nil {
			return err
		}
		if count > 0 {
			return inputerror.Invalid("tenant.package_has_enabled_tenants")
		}
	}

	result, err := pgmodel.Public(ctx, dao.TenantPackage).
		WhereIn("id", ids).
		Data(do.TenantPackage{Status: status, UpdatedBy: userId}).
		Update()
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected != int64(len(ids)) {
		return inputerror.Invalid("tenant.packages_partially_missing")
	}
	for _, id := range ids {
		operlog.Record(ctx, "tenant_package", "status", id, nil, map[string]interface{}{"status": status})
	}
	return nil
}

// SyncPreview 预览套餐菜单同步影响。
func (s *TenantPackageService) SyncPreview(ctx context.Context, id string) (*model.TenantPackageSyncPreviewOutput, error) {
	detail, err := s.Detail(ctx, id)
	if err != nil {
		return nil, err
	}
	count, err := pgmodel.Public(ctx, dao.Tenant).Where(do.Tenant{PackageId: id}).Count()
	if err != nil {
		return nil, err
	}
	return &model.TenantPackageSyncPreviewOutput{
		PackageId:      id,
		PackageVersion: detail.Version,
		TenantCount:    count,
		MenuCount:      len(detail.MenuIds),
		MenuIds:        detail.MenuIds,
	}, nil
}

// Sync 将套餐菜单同步到已关联租户，默认只新增缺失菜单。
func (s *TenantPackageService) Sync(ctx context.Context, req *model.TenantPackageSyncInput) (*model.TenantPackageSyncOutput, error) {
	if err := operlog.Require(ctx); err != nil {
		return nil, err
	}
	userId := bizctx.UserID(ctx)

	detail, err := s.Detail(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	defaultMenus, err := s.tenantSvc.getDefaultMenuSeedRows(ctx)
	if err != nil {
		return nil, err
	}

	// 平台租户的菜单是所有租户菜单的模板，不能按套餐同步（带 removeMissing 时会删掉平台菜单）。
	var tenants []tenancy.ScopeInfo
	err = pgmodel.Public(ctx, dao.Tenant).
		Fields(dao.Tenant.Columns().Id).
		Where(do.Tenant{PackageId: req.Id}).
		WhereNot("id", consts.DefaultTenantId).
		Order("id ASC").
		Scan(&tenants)
	if err != nil {
		return nil, err
	}

	// 同步成功时把汇总交给操作日志；失败时请求记为失败，出错原因在响应里。
	summary := map[string]interface{}{
		"tenantCount":   len(tenants),
		"removeMissing": req.RemoveMissing,
		"version":       detail.Version,
	}
	for _, scope := range tenants {
		if err := s.syncTenantMenus(ctx, scope, detail.MenuIds, defaultMenus, req.RemoveMissing, userId); err != nil {
			return nil, err
		}
	}
	operlog.Record(ctx, "tenant_package", "sync", req.Id, nil, summary)
	return &model.TenantPackageSyncOutput{TenantCount: len(tenants)}, nil
}

func (s *TenantPackageService) syncTenantMenus(ctx context.Context, scope tenancy.ScopeInfo, packageMenuIds []int64, defaultMenus []menuseed.TenantMenuSeedRow, removeMissing bool, actorUserId int64) error {
	allowed := menuseed.BuildTenantSeedMenuAllowSet(defaultMenus, packageMenuIds)

	return g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if err := tenancy.SetTenantScopeTx(ctx, tx, scope.Id); err != nil {
			return err
		}
		return s.syncTenantMenusTx(ctx, tx, scope.Id, allowed, defaultMenus, removeMissing, actorUserId)
	})
}

func (s *TenantPackageService) syncTenantMenusTx(ctx context.Context, tx gdb.TX, tenantId string, allowed map[int64]bool, defaultMenus []menuseed.TenantMenuSeedRow, removeMissing bool, actorUserId int64) error {
	type existingMenuRow struct {
		Id       int64  `json:"id"`
		Name     string `json:"name"`
		Path     string `json:"path"`
		AuthCode string `json:"auth_code"`
		TreePath string `json:"tree_path"`
	}
	var existing []existingMenuRow
	menuColumns := dao.AdminMenu.Columns()
	if err := dao.AdminMenu.Ctx(ctx).TX(tx).
		Fields(menuColumns.Id, menuColumns.Name, menuColumns.Path, menuColumns.AuthCode, menuColumns.TreePath).
		Where(do.AdminMenu{TenantId: tenantId}).
		Scan(&existing); err != nil {
		return err
	}

	existingByKey := make(map[string]int64, len(existing))
	existingPaths := make(map[int64]string, len(existing))
	for _, row := range existing {
		existingPaths[row.Id] = row.TreePath
		existingByKey[menuseed.TenantMenuBusinessKey(menuseed.TenantMenuSeedRow{Name: row.Name, Path: row.Path, AuthCode: row.AuthCode})] = row.Id
	}

	var adminRoles []struct {
		Id int64 `json:"id"`
	}
	if err := dao.AdminRole.Ctx(ctx).TX(tx).
		Fields(dao.AdminRole.Columns().Id).
		Where(do.AdminRole{TenantId: tenantId, Code: consts.RoleCodeTenantAdmin}).
		Scan(&adminRoles); err != nil {
		return err
	}

	idMap := map[int64]int64{0: 0}
	treePathMap := map[int64]string{0: "0/"}
	defaultKeys := make(map[string]struct{}, len(defaultMenus))
	allowedKeys := make(map[string]struct{}, len(allowed))

	for _, row := range defaultMenus {
		key := menuseed.TenantMenuBusinessKey(row)
		defaultKeys[key] = struct{}{}
		if !allowed[row.Id] {
			continue
		}
		allowedKeys[key] = struct{}{}
		if existingId, ok := existingByKey[key]; ok {
			idMap[row.Id] = existingId
			treePathMap[row.Id] = existingPaths[existingId]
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

		newId := snowflake.GenID()
		if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Data(do.AdminMenu{
			Id: newId, TenantId: tenantId, Pid: newPid, Level: row.Level, TreePath: treePath,
			Name: row.Name, Title: row.Title, Path: row.Path, Component: row.Component, Icon: row.Icon,
			Type: row.Type, AuthCode: row.AuthCode, Redirect: row.Redirect, HideInMenu: row.HideInMenu,
			AffixTab: row.AffixTab, KeepAlive: row.KeepAlive, Link: row.Link, IframeSrc: row.IframeSrc, Status: row.Status, Sort: row.Sort, Remark: row.Remark, CreatedBy: actorUserId,
		}).Insert(); err != nil {
			return err
		}
		for _, role := range adminRoles {
			if recyclecatalog.IsDeletedDataPermission(row.AuthCode) {
				continue
			}
			if _, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Data(do.AdminRoleMenu{
				Id: snowflake.GenID(), TenantId: tenantId, RoleId: role.Id, MenuId: newId,
			}).InsertIgnore(); err != nil {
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
		if _, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).
			Where(do.AdminRoleMenu{TenantId: tenantId, MenuId: menuId}).
			Delete(); err != nil {
			return err
		}
		menuModel := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: tenantId, Id: menuId})
		if _, err := menuModel.Data(do.AdminMenu{DeletedBy: actorUserId}).Update(); err != nil {
			return err
		}
		if _, err := menuModel.Delete(); err != nil {
			return err
		}
	}
	return nil
}
