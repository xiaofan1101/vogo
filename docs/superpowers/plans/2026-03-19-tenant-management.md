# 租户管理功能实现计划

> **For agentic workers:** REQUIRED: Use superpowers:subagent-driven-development (if subagents available) or superpowers:executing-plans to implement this plan. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 为 Vogo SaaS 系统新增租户管理模块（套餐管理 + 租户管理），支持租户全生命周期管理。

**Architecture:** 独立顶级菜单模块 `/tenant`，包含套餐管理和租户列表两个子页面。后端在 `public` schema 操作（不经过 RLS），前端遵循 Ant Design Vue + Vben5 模式。租户管理表放在 `public` schema，仅超级管理员可访问。

**Tech Stack:** GoFrame (Go) + Vue 3 + TypeScript + Ant Design Vue + PostgreSQL

**Spec:** `docs/superpowers/specs/2026-03-19-tenant-management-design.md`

---

## Chunk 1: 数据库迁移

### Task 1: 创建数据库迁移文件

**Files:**

- Create: `apps/server/manifest/migrations/000008_tenant_management.up.sql`
- Create: `apps/server/manifest/migrations/000008_tenant_management.down.sql`

- [ ] **Step 1: 编写 up 迁移文件**

```sql
-- 000008_tenant_management.up.sql

-- ============================================
-- 1. 扩展 public.tenant 表
-- ============================================
ALTER TABLE public.tenant ADD COLUMN IF NOT EXISTS package_id VARCHAR(32);
ALTER TABLE public.tenant ADD COLUMN IF NOT EXISTS contact_name VARCHAR(50);
ALTER TABLE public.tenant ADD COLUMN IF NOT EXISTS contact_phone VARCHAR(20);
ALTER TABLE public.tenant ADD COLUMN IF NOT EXISTS contact_email VARCHAR(100);
ALTER TABLE public.tenant ADD COLUMN IF NOT EXISTS domain VARCHAR(200);
ALTER TABLE public.tenant ADD COLUMN IF NOT EXISTS logo VARCHAR(500);
ALTER TABLE public.tenant ADD COLUMN IF NOT EXISTS theme JSONB DEFAULT '{}';
ALTER TABLE public.tenant ADD COLUMN IF NOT EXISTS expire_at TIMESTAMPTZ;
ALTER TABLE public.tenant ADD COLUMN IF NOT EXISTS grace_days INT DEFAULT 7;
ALTER TABLE public.tenant ADD COLUMN IF NOT EXISTS sort INT DEFAULT 0;
ALTER TABLE public.tenant ADD COLUMN IF NOT EXISTS created_by BIGINT;
ALTER TABLE public.tenant ADD COLUMN IF NOT EXISTS updated_by BIGINT;
ALTER TABLE public.tenant ADD COLUMN IF NOT EXISTS deleted_by BIGINT;
ALTER TABLE public.tenant ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

COMMENT ON COLUMN public.tenant.package_id IS '关联套餐ID';
COMMENT ON COLUMN public.tenant.contact_name IS '联系人姓名';
COMMENT ON COLUMN public.tenant.contact_phone IS '联系人电话';
COMMENT ON COLUMN public.tenant.contact_email IS '联系人邮箱';
COMMENT ON COLUMN public.tenant.domain IS '独立域名';
COMMENT ON COLUMN public.tenant.logo IS '租户Logo URL';
COMMENT ON COLUMN public.tenant.theme IS '主题定制JSON';
COMMENT ON COLUMN public.tenant.expire_at IS '到期时间';
COMMENT ON COLUMN public.tenant.grace_days IS '宽限天数';
COMMENT ON COLUMN public.tenant.sort IS '排序';
COMMENT ON COLUMN public.tenant.status IS '状态: 1启用 2停用 3已过期 4宽限期';

-- ============================================
-- 2. 创建套餐表
-- ============================================
CREATE TABLE IF NOT EXISTS public.tenant_package (
    id          VARCHAR(32) PRIMARY KEY,
    name        VARCHAR(100) NOT NULL,
    code        VARCHAR(50) NOT NULL,
    max_users   INT DEFAULT 0,
    max_storage BIGINT DEFAULT 0,
    max_apps    INT DEFAULT 0,
    menu_ids    JSONB DEFAULT '[]',
    status      SMALLINT DEFAULT 1,
    sort        INT DEFAULT 0,
    remark      TEXT,
    created_by  BIGINT,
    updated_by  BIGINT,
    deleted_by  BIGINT,
    created_at  TIMESTAMPTZ DEFAULT NOW(),
    updated_at  TIMESTAMPTZ DEFAULT NOW(),
    deleted_at  TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_tenant_package_code ON public.tenant_package (code) WHERE deleted_at IS NULL;

COMMENT ON TABLE public.tenant_package IS '租户套餐表';
COMMENT ON COLUMN public.tenant_package.max_users IS '最大用户数，0=不限';
COMMENT ON COLUMN public.tenant_package.max_storage IS '最大存储空间(MB)，0=不限';
COMMENT ON COLUMN public.tenant_package.max_apps IS '最大应用数，0=不限';
COMMENT ON COLUMN public.tenant_package.menu_ids IS '可用菜单ID列表';

-- ============================================
-- 3. 创建配额覆盖表
-- ============================================
CREATE TABLE IF NOT EXISTS public.tenant_quota (
    id          VARCHAR(32) PRIMARY KEY,
    tenant_id   VARCHAR(32) NOT NULL,
    quota_key   VARCHAR(50) NOT NULL,
    quota_value BIGINT NOT NULL DEFAULT 0,
    status      SMALLINT DEFAULT 1,
    sort        INT DEFAULT 0,
    remark      TEXT,
    created_by  BIGINT,
    updated_by  BIGINT,
    deleted_by  BIGINT,
    created_at  TIMESTAMPTZ DEFAULT NOW(),
    updated_at  TIMESTAMPTZ DEFAULT NOW(),
    deleted_at  TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_tenant_quota ON public.tenant_quota (tenant_id, quota_key) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_tenant_quota_tenant ON public.tenant_quota (tenant_id);

COMMENT ON TABLE public.tenant_quota IS '租户配额覆盖表';
COMMENT ON COLUMN public.tenant_quota.quota_key IS '配额项: max_users/max_storage/max_apps';
COMMENT ON COLUMN public.tenant_quota.quota_value IS '覆盖值，0=不限制';

-- ============================================
-- 4. 租户管理菜单种子数据
-- ============================================

-- 设置 RLS 上下文（shared schema 表启用了 RLS）
SET LOCAL app.tenant_id = 'default';

-- 租户管理目录
INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, status, sort)
VALUES (400, 'default', 0, 1, '0/', 'Tenant', '租户管理', '/tenant', '', 'lucide:building-2', 1, 1, 5)
ON CONFLICT DO NOTHING;

-- 套餐管理
INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, status, sort)
VALUES (401, 'default', 400, 2, '0/400/', 'TenantPackage', '套餐管理', '/tenant/package', '#/views/tenant/package/index.vue', 'lucide:package', 2, 1, 1)
ON CONFLICT DO NOTHING;

INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, auth_code, status, sort)
VALUES
  (4011, 'default', 401, 3, '0/400/401/', 'TenantPackageEdit', '编辑套餐', '', '', '', 3, 'tenant:package:edit', 1, 1),
  (4012, 'default', 401, 3, '0/400/401/', 'TenantPackageDelete', '删除套餐', '', '', '', 3, 'tenant:package:delete', 1, 2),
  (4013, 'default', 401, 3, '0/400/401/', 'TenantPackageStatus', '启停套餐', '', '', '', 3, 'tenant:package:status', 1, 3)
ON CONFLICT DO NOTHING;

-- 租户列表
INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, status, sort)
VALUES (402, 'default', 400, 2, '0/400/', 'TenantList', '租户列表', '/tenant/list', '#/views/tenant/list/index.vue', 'lucide:list', 2, 1, 2)
ON CONFLICT DO NOTHING;

INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, auth_code, status, sort)
VALUES
  (4021, 'default', 402, 3, '0/400/402/', 'TenantEdit', '编辑租户', '', '', '', 3, 'tenant:edit', 1, 1),
  (4022, 'default', 402, 3, '0/400/402/', 'TenantDelete', '删除租户', '', '', '', 3, 'tenant:delete', 1, 2),
  (4023, 'default', 402, 3, '0/400/402/', 'TenantStatus', '启停租户', '', '', '', 3, 'tenant:status', 1, 3),
  (4024, 'default', 402, 3, '0/400/402/', 'TenantQuota', '配额管理', '', '', '', 3, 'tenant:quota', 1, 4)
ON CONFLICT DO NOTHING;

-- 租户详情页（隐藏菜单）
INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, hide_in_menu, status, sort)
VALUES (403, 'default', 400, 2, '0/400/', 'TenantDetail', '租户详情', '/tenant/detail/:id', '#/views/tenant/detail/index.vue', '', 2, true, 1, 3)
ON CONFLICT DO NOTHING;

-- 分配给超级管理员角色（role_id=1）
INSERT INTO shared.admin_role_menu (id, tenant_id, role_id, menu_id, created_at)
VALUES
  (10100, 'default', 1, 400, NOW()),
  (10101, 'default', 1, 401, NOW()),
  (10102, 'default', 1, 4011, NOW()),
  (10103, 'default', 1, 4012, NOW()),
  (10104, 'default', 1, 4013, NOW()),
  (10105, 'default', 1, 402, NOW()),
  (10106, 'default', 1, 4021, NOW()),
  (10107, 'default', 1, 4022, NOW()),
  (10108, 'default', 1, 4023, NOW()),
  (10109, 'default', 1, 4024, NOW()),
  (10110, 'default', 1, 403, NOW())
ON CONFLICT DO NOTHING;
```

- [ ] **Step 2: 编写 down 迁移文件**

```sql
-- 000008_tenant_management.down.sql

-- 删除菜单角色关联
DELETE FROM shared.admin_role_menu WHERE menu_id IN (400, 401, 4011, 4012, 4013, 402, 4021, 4022, 4023, 4024, 403);

-- 删除菜单
DELETE FROM shared.admin_menu WHERE id IN (400, 401, 4011, 4012, 4013, 402, 4021, 4022, 4023, 4024, 403);

-- 删除配额覆盖表
DROP TABLE IF EXISTS public.tenant_quota;

-- 删除套餐表
DROP TABLE IF EXISTS public.tenant_package;

-- 回滚 tenant 表扩展字段
ALTER TABLE public.tenant DROP COLUMN IF EXISTS package_id;
ALTER TABLE public.tenant DROP COLUMN IF EXISTS contact_name;
ALTER TABLE public.tenant DROP COLUMN IF EXISTS contact_phone;
ALTER TABLE public.tenant DROP COLUMN IF EXISTS contact_email;
ALTER TABLE public.tenant DROP COLUMN IF EXISTS domain;
ALTER TABLE public.tenant DROP COLUMN IF EXISTS logo;
ALTER TABLE public.tenant DROP COLUMN IF EXISTS theme;
ALTER TABLE public.tenant DROP COLUMN IF EXISTS expire_at;
ALTER TABLE public.tenant DROP COLUMN IF EXISTS grace_days;
ALTER TABLE public.tenant DROP COLUMN IF EXISTS sort;
ALTER TABLE public.tenant DROP COLUMN IF EXISTS created_by;
ALTER TABLE public.tenant DROP COLUMN IF EXISTS updated_by;
ALTER TABLE public.tenant DROP COLUMN IF EXISTS deleted_by;
ALTER TABLE public.tenant DROP COLUMN IF EXISTS deleted_at;
```

- [ ] **Step 3: 提交**

```bash
cd apps/server
git add manifest/migrations/000008_tenant_management.up.sql manifest/migrations/000008_tenant_management.down.sql
git commit -m "feat: 添加租户管理数据库迁移文件"
```

---

## Chunk 2: 后端套餐管理（API + Controller + Service）

### Task 2: 套餐管理 API 定义

**Files:**

- Create: `apps/server/api/admin/v1/tenant_package.go`

- [ ] **Step 1: 编写套餐 API 定义**

```go
package v1

import "github.com/gogf/gf/v2/frame/g"

// TenantPackageListReq 套餐列表请求
type TenantPackageListReq struct {
	g.Meta   `path:"/list" method:"get" tags:"套餐管理" summary:"获取套餐列表"`
	Page     int    `json:"page" d:"1" v:"min:1"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:1000"`
	Name     string `json:"name"`
	Code     string `json:"code"`
	Status   int    `json:"status"`
}

// TenantPackageListRes 套餐列表响应
type TenantPackageListRes struct {
	Items []TenantPackageItem `json:"items"`
	Total int                 `json:"total"`
}

// TenantPackageItem 套餐列表项
type TenantPackageItem struct {
	Id          string `json:"id"`
	Name        string `json:"name"`
	Code        string `json:"code"`
	MaxUsers    int    `json:"maxUsers"`
	MaxStorage  int64  `json:"maxStorage"`
	MaxApps     int    `json:"maxApps"`
	Status      int    `json:"status"`
	Sort        int    `json:"sort"`
	Remark      string `json:"remark"`
	TenantCount int    `json:"tenantCount"`
	CreatedAt   string `json:"createdAt"`
}

// TenantPackageDetailReq 套餐详情请求
type TenantPackageDetailReq struct {
	g.Meta `path:"/detail" method:"get" tags:"套餐管理" summary:"获取套餐详情"`
	Id     string `json:"id" v:"required#套餐ID不能为空"`
}

// TenantPackageDetailRes 套餐详情响应
type TenantPackageDetailRes struct {
	Id         string  `json:"id"`
	Name       string  `json:"name"`
	Code       string  `json:"code"`
	MaxUsers   int     `json:"maxUsers"`
	MaxStorage int64   `json:"maxStorage"`
	MaxApps    int     `json:"maxApps"`
	MenuIds    []int64 `json:"menuIds"`
	Status     int     `json:"status"`
	Sort       int     `json:"sort"`
	Remark     string  `json:"remark"`
	CreatedAt  string  `json:"createdAt"`
}

// TenantPackageEditReq 套餐编辑请求（创建/更新）
type TenantPackageEditReq struct {
	g.Meta     `path:"/edit" method:"post" tags:"套餐管理" summary:"创建或更新套餐"`
	Id         string  `json:"id"`
	Name       string  `json:"name" v:"required#套餐名称不能为空"`
	Code       string  `json:"code" v:"required#套餐编码不能为空"`
	MaxUsers   int     `json:"maxUsers" d:"0"`
	MaxStorage int64   `json:"maxStorage" d:"0"`
	MaxApps    int     `json:"maxApps" d:"0"`
	MenuIds    []int64 `json:"menuIds"`
	Status     int     `json:"status" d:"1"`
	Sort       int     `json:"sort" d:"0"`
	Remark     string  `json:"remark"`
}

// TenantPackageEditRes 套餐编辑响应
type TenantPackageEditRes struct{}

// TenantPackageDeleteReq 套餐删除请求
type TenantPackageDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"套餐管理" summary:"删除套餐"`
	Ids    []string `json:"ids" v:"required#请选择要删除的套餐"`
}

// TenantPackageDeleteRes 套餐删除响应
type TenantPackageDeleteRes struct{}

// TenantPackageStatusReq 套餐状态修改请求
type TenantPackageStatusReq struct {
	g.Meta `path:"/status" method:"post" tags:"套餐管理" summary:"修改套餐状态"`
	Id     string `json:"id" v:"required#套餐ID不能为空"`
	Status int    `json:"status" v:"required|in:1,2#状态不能为空|状态值无效"`
}

// TenantPackageStatusRes 套餐状态修改响应
type TenantPackageStatusRes struct{}
```

- [ ] **Step 2: 提交**

```bash
git add apps/server/api/admin/v1/tenant_package.go
git commit -m "feat: 添加套餐管理 API 定义"
```

### Task 3: 套餐管理 Service

**Files:**

- Create: `apps/server/internal/service/tenant_package.go`

- [ ] **Step 1: 编写套餐 Service**

```go
package service

import (
	"context"
	"fmt"
	"time"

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
		`SELECT id, name, code, max_users, max_storage, max_apps, menu_ids, status, sort, remark, created_at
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

	menuIdsJson, _ := gjson.New(req.MenuIds).ToJsonString()

	if req.Id != "" {
		// 更新
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE public.tenant_package
			 SET name=$1, code=$2, max_users=$3, max_storage=$4, max_apps=$5,
			     menu_ids=$6, status=$7, sort=$8, remark=$9, updated_by=$10, updated_at=$11
			 WHERE id=$12 AND deleted_at IS NULL`,
			req.Name, req.Code, req.MaxUsers, req.MaxStorage, req.MaxApps,
			menuIdsJson, req.Status, req.Sort, req.Remark, userId, now, req.Id,
		)
		return err
	}

	// 创建
	id := fmt.Sprintf("%d", utility.GenID())
	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`INSERT INTO public.tenant_package (id, name, code, max_users, max_storage, max_apps, menu_ids, status, sort, remark, created_by, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
		id, req.Name, req.Code, req.MaxUsers, req.MaxStorage, req.MaxApps,
		menuIdsJson, req.Status, req.Sort, req.Remark, userId, now,
	)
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
	return err
}
```

> **注意**：varchar(32) 主键使用 `fmt.Sprintf("%d", utility.GenID())` 将雪花 ID 转为字符串。

- [ ] **Step 2: 提交**

```bash
git add apps/server/internal/service/tenant_package.go
git commit -m "feat: 添加套餐管理 Service"
```

### Task 4: 套餐管理 Controller

**Files:**

- Create: `apps/server/internal/controller/admin/tenant_package.go`

- [ ] **Step 1: 编写套餐 Controller**

```go
package admin

import (
	"context"

	v1 "vogo/api/admin/v1"
	"vogo/internal/service"
)

var TenantPackage = cTenantPackage{}

type cTenantPackage struct{}

// List 获取套餐列表
func (c *cTenantPackage) List(ctx context.Context, req *v1.TenantPackageListReq) (res *v1.TenantPackageListRes, err error) {
	return service.TenantPackage().List(ctx, req)
}

// Detail 获取套餐详情
func (c *cTenantPackage) Detail(ctx context.Context, req *v1.TenantPackageDetailReq) (res *v1.TenantPackageDetailRes, err error) {
	return service.TenantPackage().Detail(ctx, req.Id)
}

// Edit 创建或更新套餐
func (c *cTenantPackage) Edit(ctx context.Context, req *v1.TenantPackageEditReq) (res *v1.TenantPackageEditRes, err error) {
	err = service.TenantPackage().Edit(ctx, req)
	return &v1.TenantPackageEditRes{}, err
}

// Delete 删除套餐
func (c *cTenantPackage) Delete(ctx context.Context, req *v1.TenantPackageDeleteReq) (res *v1.TenantPackageDeleteRes, err error) {
	err = service.TenantPackage().Delete(ctx, req.Ids)
	return &v1.TenantPackageDeleteRes{}, err
}

// SetStatus 修改套餐状态
func (c *cTenantPackage) SetStatus(ctx context.Context, req *v1.TenantPackageStatusReq) (res *v1.TenantPackageStatusRes, err error) {
	err = service.TenantPackage().SetStatus(ctx, req.Id, req.Status)
	return &v1.TenantPackageStatusRes{}, err
}
```

- [ ] **Step 2: 提交**

```bash
git add apps/server/internal/controller/admin/tenant_package.go
git commit -m "feat: 添加套餐管理 Controller"
```

---

## Chunk 3: 后端租户管理（API + Controller + Service）

### Task 5: 租户管理 API 定义

**Files:**

- Create: `apps/server/api/admin/v1/tenant.go`

- [ ] **Step 1: 编写租户 API 定义**

```go
package v1

import "github.com/gogf/gf/v2/frame/g"

// TenantListReq 租户列表请求
type TenantListReq struct {
	g.Meta      `path:"/list" method:"get" tags:"租户管理" summary:"获取租户列表"`
	Page        int    `json:"page" d:"1" v:"min:1"`
	PageSize    int    `json:"pageSize" d:"10" v:"min:1|max:1000"`
	Name        string `json:"name"`
	Id          string `json:"id"`
	PackageId   string `json:"packageId"`
	Status      int    `json:"status"`
	SchemaMode  string `json:"schemaMode"`
	ContactName string `json:"contactName"`
}

// TenantListRes 租户列表响应
type TenantListRes struct {
	Items []TenantItem `json:"items"`
	Total int          `json:"total"`
}

// TenantItem 租户列表项
type TenantItem struct {
	Id           string `json:"id"`
	Name         string `json:"name"`
	PackageId    string `json:"packageId"`
	PackageName  string `json:"packageName"`
	SchemaMode   string `json:"schemaMode"`
	ContactName  string `json:"contactName"`
	ContactPhone string `json:"contactPhone"`
	Domain       string `json:"domain"`
	ExpireAt     string `json:"expireAt"`
	Status       int    `json:"status"`
	CreatedAt    string `json:"createdAt"`
}

// TenantDetailReq 租户详情请求
type TenantDetailReq struct {
	g.Meta `path:"/detail" method:"get" tags:"租户管理" summary:"获取租户详情"`
	Id     string `json:"id" v:"required#租户ID不能为空"`
}

// TenantDetailRes 租户详情响应
type TenantDetailRes struct {
	Id           string            `json:"id"`
	Name         string            `json:"name"`
	PackageId    string            `json:"packageId"`
	PackageName  string            `json:"packageName"`
	SchemaMode   string            `json:"schemaMode"`
	SchemaName   string            `json:"schemaName"`
	ContactName  string            `json:"contactName"`
	ContactPhone string            `json:"contactPhone"`
	ContactEmail string            `json:"contactEmail"`
	Domain       string            `json:"domain"`
	Logo         string            `json:"logo"`
	Theme        map[string]interface{} `json:"theme"`
	ExpireAt     string            `json:"expireAt"`
	GraceDays    int               `json:"graceDays"`
	Status       int               `json:"status"`
	Sort         int               `json:"sort"`
	Remark       string            `json:"remark"`
	CreatedAt    string            `json:"createdAt"`
	// 配额信息
	Quotas []TenantQuotaInfo `json:"quotas"`
}

// TenantQuotaInfo 租户配额信息
type TenantQuotaInfo struct {
	Key          string `json:"key"`
	PackageValue int64  `json:"packageValue"`
	OverrideVal  *int64 `json:"overrideValue"`
	CurrentUsage int64  `json:"currentUsage"`
}

// TenantEditReq 租户编辑请求（创建/更新）
// 创建时 Id 为空或填写自定义ID；更新时 Id 必须为已存在的租户ID
// 通过查询数据库判断 Id 是否已存在来区分创建和更新
type TenantEditReq struct {
	g.Meta       `path:"/edit" method:"post" tags:"租户管理" summary:"创建或更新租户"`
	Id           string            `json:"id"`
	Name         string            `json:"name" v:"required#租户名称不能为空"`
	PackageId    string            `json:"packageId" v:"required#请选择套餐"`
	SchemaMode   string            `json:"schemaMode" d:"shared"`
	ContactName  string            `json:"contactName" v:"required#联系人姓名不能为空"`
	ContactPhone string            `json:"contactPhone"`
	ContactEmail string            `json:"contactEmail"`
	Domain       string            `json:"domain"`
	Logo         string            `json:"logo"`
	Theme        map[string]interface{} `json:"theme"`
	ExpireAt     string            `json:"expireAt" v:"required#到期时间不能为空"`
	GraceDays    int               `json:"graceDays" d:"7"`
	Status       int               `json:"status" d:"1"`
	Sort         int               `json:"sort" d:"0"`
	Remark       string            `json:"remark"`
}

// TenantEditRes 租户编辑响应
type TenantEditRes struct {
	Id              string `json:"id,omitempty"`
	AdminPassword   string `json:"adminPassword,omitempty"`
}

// TenantDeleteReq 租户删除请求
type TenantDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"租户管理" summary:"删除租户"`
	Ids    []string `json:"ids" v:"required#请选择要删除的租户"`
}

// TenantDeleteRes 租户删除响应
type TenantDeleteRes struct{}

// TenantStatusReq 租户状态修改请求
type TenantStatusReq struct {
	g.Meta `path:"/status" method:"post" tags:"租户管理" summary:"修改租户状态"`
	Id     string `json:"id" v:"required#租户ID不能为空"`
	Status int    `json:"status" v:"required|in:1,2#状态不能为空|状态值无效"`
}

// TenantStatusRes 租户状态修改响应
type TenantStatusRes struct{}

// TenantQuotaEditReq 租户配额覆盖请求
type TenantQuotaEditReq struct {
	g.Meta   `path:"/quota" method:"post" tags:"租户管理" summary:"更新租户配额覆盖"`
	TenantId string              `json:"tenantId" v:"required#租户ID不能为空"`
	Quotas   []TenantQuotaParam  `json:"quotas"`
}

// TenantQuotaParam 配额参数
type TenantQuotaParam struct {
	Key   string `json:"key"`
	Value *int64 `json:"value"` // nil 表示删除覆盖，使用套餐默认值
}

// TenantQuotaEditRes 租户配额覆盖响应
type TenantQuotaEditRes struct{}

// TenantStatsReq 租户统计请求
type TenantStatsReq struct {
	g.Meta `path:"/stats" method:"get" tags:"租户管理" summary:"获取租户统计"`
	Id     string `json:"id" v:"required#租户ID不能为空"`
}

// TenantStatsRes 租户统计响应
type TenantStatsRes struct {
	UserCount    int64 `json:"userCount"`
	StorageUsage int64 `json:"storageUsage"`
	AppCount     int64 `json:"appCount"`
}
```

- [ ] **Step 2: 提交**

```bash
git add apps/server/api/admin/v1/tenant.go
git commit -m "feat: 添加租户管理 API 定义"
```

### Task 6: 租户管理 Service

**Files:**

- Create: `apps/server/internal/service/tenant.go`

- [ ] **Step 1: 编写租户 Service**

这是最复杂的 Service，包含：

- List / Detail / Edit / Delete / SetStatus / QuotaEdit / Stats
- 创建租户时自动创建 schema（isolated）或配置 RLS（shared）
- 创建租户管理员账号

```go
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
```

> **注意**：
>
> - 密码使用 `bcrypt` 加密，与现有 `auth.go` 中的验证方式一致。
> - `initIsolatedSchema` 使用 `CREATE TABLE ... (LIKE ... INCLUDING ALL)` 复制表结构，这是 PostgreSQL 的标准语法。
> - `sys_attachment.size` 字段单位为字节，除以 1048576 转换为 MB。实现时确认实际字段名和单位。

- [ ] **Step 2: 提交**

```bash
git add apps/server/internal/service/tenant.go
git commit -m "feat: 添加租户管理 Service"
```

### Task 7: 租户管理 Controller + 路由注册

**Files:**

- Create: `apps/server/internal/controller/admin/tenant.go`
- Modify: `apps/server/internal/cmd/cmd.go` — 添加路由注册

- [ ] **Step 1: 编写租户 Controller**

```go
package admin

import (
	"context"

	v1 "vogo/api/admin/v1"
	"vogo/internal/service"
)

var Tenant = cTenant{}

type cTenant struct{}

// List 获取租户列表
func (c *cTenant) List(ctx context.Context, req *v1.TenantListReq) (res *v1.TenantListRes, err error) {
	return service.Tenant().List(ctx, req)
}

// Detail 获取租户详情
func (c *cTenant) Detail(ctx context.Context, req *v1.TenantDetailReq) (res *v1.TenantDetailRes, err error) {
	return service.Tenant().Detail(ctx, req.Id)
}

// Edit 创建或更新租户
func (c *cTenant) Edit(ctx context.Context, req *v1.TenantEditReq) (res *v1.TenantEditRes, err error) {
	return service.Tenant().Edit(ctx, req)
}

// Delete 删除租户
func (c *cTenant) Delete(ctx context.Context, req *v1.TenantDeleteReq) (res *v1.TenantDeleteRes, err error) {
	err = service.Tenant().Delete(ctx, req.Ids)
	return &v1.TenantDeleteRes{}, err
}

// SetStatus 修改租户状态
func (c *cTenant) SetStatus(ctx context.Context, req *v1.TenantStatusReq) (res *v1.TenantStatusRes, err error) {
	err = service.Tenant().SetStatus(ctx, req.Id, req.Status)
	return &v1.TenantStatusRes{}, err
}

// QuotaEdit 更新租户配额覆盖
func (c *cTenant) QuotaEdit(ctx context.Context, req *v1.TenantQuotaEditReq) (res *v1.TenantQuotaEditRes, err error) {
	err = service.Tenant().QuotaEdit(ctx, req)
	return &v1.TenantQuotaEditRes{}, err
}

// Stats 获取租户统计
func (c *cTenant) Stats(ctx context.Context, req *v1.TenantStatsReq) (res *v1.TenantStatsRes, err error) {
	return service.Tenant().Stats(ctx, req.Id)
}
```

- [ ] **Step 2: 在 cmd.go 中注册路由**

在 `apps/server/internal/cmd/cmd.go` 的需要登录路由组中，在 `// Dashboard` 之前添加：

```go
					// 租户套餐管理
					group.Group("/tenant/package", func(group *ghttp.RouterGroup) {
						group.Bind(admin.TenantPackage.List)
						group.Bind(admin.TenantPackage.Detail)
						group.Bind(admin.TenantPackage.Edit)
						group.Bind(admin.TenantPackage.Delete)
						group.Bind(admin.TenantPackage.SetStatus)
					})
					// 租户管理
					group.Group("/tenant", func(group *ghttp.RouterGroup) {
						group.Bind(admin.Tenant.List)
						group.Bind(admin.Tenant.Detail)
						group.Bind(admin.Tenant.Edit)
						group.Bind(admin.Tenant.Delete)
						group.Bind(admin.Tenant.SetStatus)
						group.Bind(admin.Tenant.QuotaEdit)
						group.Bind(admin.Tenant.Stats)
					})
```

> **注意**：`/tenant/package` 路由组必须在 `/tenant` 之前注册，否则 GoFrame 路由匹配可能出问题。

- [ ] **Step 3: 验证后端编译**

```bash
cd apps/server && go build ./...
```

Expected: 编译成功，无错误

- [ ] **Step 4: 提交**

```bash
git add apps/server/internal/controller/admin/tenant.go apps/server/internal/cmd/cmd.go
git commit -m "feat: 添加租户管理 Controller 和路由注册"
```

---

## Chunk 4: 前端套餐管理

### Task 8: 前端 API 定义 + 路由

**Files:**

- Create: `apps/web-antd-vogo/src/api/tenant/package.ts`
- Create: `apps/web-antd-vogo/src/api/tenant/tenant.ts`
- Create: `apps/web-antd-vogo/src/router/routes/modules/tenant.ts`

- [ ] **Step 1: 编写套餐 API**

```typescript
// apps/web-antd-vogo/src/api/tenant/package.ts
import { requestClient } from "#/api/request";

export namespace TenantPackageApi {
  export interface Item {
    id: string;
    name: string;
    code: string;
    maxUsers: number;
    maxStorage: number;
    maxApps: number;
    status: number;
    sort: number;
    remark: string;
    tenantCount: number;
    createdAt: string;
  }
  export interface Detail {
    id: string;
    name: string;
    code: string;
    maxUsers: number;
    maxStorage: number;
    maxApps: number;
    menuIds: number[];
    status: number;
    sort: number;
    remark: string;
    createdAt: string;
  }
  export interface ListParams {
    page?: number;
    pageSize?: number;
    name?: string;
    code?: string;
    status?: number;
  }
  export interface EditParams {
    id?: string;
    name: string;
    code: string;
    maxUsers?: number;
    maxStorage?: number;
    maxApps?: number;
    menuIds?: number[];
    status?: number;
    sort?: number;
    remark?: string;
  }
}

/** 获取套餐列表 */
export async function getTenantPackageListApi(params: TenantPackageApi.ListParams) {
  return requestClient.get<{ items: TenantPackageApi.Item[]; total: number }>(
    "/admin/tenant/package/list",
    { params },
  );
}

/** 获取套餐详情 */
export async function getTenantPackageDetailApi(id: string) {
  return requestClient.get<TenantPackageApi.Detail>("/admin/tenant/package/detail", {
    params: { id },
  });
}

/** 编辑套餐 */
export async function editTenantPackageApi(data: TenantPackageApi.EditParams) {
  return requestClient.post("/admin/tenant/package/edit", data);
}

/** 删除套餐 */
export async function deleteTenantPackageApi(ids: string[]) {
  return requestClient.post("/admin/tenant/package/delete", { ids });
}

/** 设置套餐状态 */
export async function setTenantPackageStatusApi(id: string, status: number) {
  return requestClient.post("/admin/tenant/package/status", { id, status });
}
```

- [ ] **Step 2: 编写租户 API**

```typescript
// apps/web-antd-vogo/src/api/tenant/tenant.ts
import { requestClient } from "#/api/request";

export namespace TenantApi {
  export interface Item {
    id: string;
    name: string;
    packageId: string;
    packageName: string;
    schemaMode: string;
    contactName: string;
    contactPhone: string;
    domain: string;
    expireAt: string;
    status: number;
    createdAt: string;
  }
  export interface Detail {
    id: string;
    name: string;
    packageId: string;
    packageName: string;
    schemaMode: string;
    schemaName: string;
    contactName: string;
    contactPhone: string;
    contactEmail: string;
    domain: string;
    logo: string;
    theme: Record<string, string>;
    expireAt: string;
    graceDays: number;
    status: number;
    sort: number;
    remark: string;
    createdAt: string;
    quotas: QuotaInfo[];
  }
  export interface QuotaInfo {
    key: string;
    packageValue: number;
    overrideValue: number | null;
    currentUsage: number;
  }
  export interface ListParams {
    page?: number;
    pageSize?: number;
    name?: string;
    id?: string;
    packageId?: string;
    status?: number;
    schemaMode?: string;
    contactName?: string;
  }
  export interface EditParams {
    id?: string;
    name: string;
    packageId: string;
    schemaMode?: string;
    contactName: string;
    contactPhone?: string;
    contactEmail?: string;
    domain?: string;
    logo?: string;
    theme?: Record<string, string>;
    expireAt: string;
    graceDays?: number;
    status?: number;
    sort?: number;
    remark?: string;
  }
  export interface EditResult {
    id?: string;
    adminPassword?: string;
  }
  export interface QuotaParam {
    key: string;
    value: number | null;
  }
  export interface Stats {
    userCount: number;
    storageUsage: number;
    appCount: number;
  }
}

/** 获取租户列表 */
export async function getTenantListApi(params: TenantApi.ListParams) {
  return requestClient.get<{ items: TenantApi.Item[]; total: number }>("/admin/tenant/list", {
    params,
  });
}

/** 获取租户详情 */
export async function getTenantDetailApi(id: string) {
  return requestClient.get<TenantApi.Detail>("/admin/tenant/detail", {
    params: { id },
  });
}

/** 编辑租户 */
export async function editTenantApi(data: TenantApi.EditParams) {
  return requestClient.post<TenantApi.EditResult>("/admin/tenant/edit", data);
}

/** 删除租户 */
export async function deleteTenantApi(ids: string[]) {
  return requestClient.post("/admin/tenant/delete", { ids });
}

/** 设置租户状态 */
export async function setTenantStatusApi(id: string, status: number) {
  return requestClient.post("/admin/tenant/status", { id, status });
}

/** 更新租户配额覆盖 */
export async function editTenantQuotaApi(tenantId: string, quotas: TenantApi.QuotaParam[]) {
  return requestClient.post("/admin/tenant/quota", { tenantId, quotas });
}

/** 获取租户统计 */
export async function getTenantStatsApi(id: string) {
  return requestClient.get<TenantApi.Stats>("/admin/tenant/stats", {
    params: { id },
  });
}
```

- [ ] **Step 3: 编写前端路由**

```typescript
// apps/web-antd-vogo/src/router/routes/modules/tenant.ts
import type { RouteRecordRaw } from "vue-router";

const routes: RouteRecordRaw[] = [
  {
    meta: {
      icon: "lucide:building-2",
      order: 5,
      title: "租户管理",
    },
    name: "Tenant",
    path: "/tenant",
    children: [
      {
        name: "TenantPackage",
        path: "/tenant/package",
        component: () => import("#/views/tenant/package/index.vue"),
        meta: { icon: "lucide:package", title: "套餐管理" },
      },
      {
        name: "TenantList",
        path: "/tenant/list",
        component: () => import("#/views/tenant/list/index.vue"),
        meta: { icon: "lucide:list", title: "租户列表" },
      },
      {
        name: "TenantDetail",
        path: "/tenant/detail/:id",
        component: () => import("#/views/tenant/detail/index.vue"),
        meta: { hideInMenu: true, title: "租户详情" },
      },
    ],
  },
];

export default routes;
```

- [ ] **Step 4: 提交**

```bash
git add apps/web-antd-vogo/src/api/tenant/ apps/web-antd-vogo/src/router/routes/modules/tenant.ts
git commit -m "feat: 添加租户管理前端 API 和路由"
```

### Task 9: 套餐管理列表页

**Files:**

- Create: `apps/web-antd-vogo/src/views/tenant/package/index.vue`

- [ ] **Step 1: 编写套餐列表页**

参考 `apps/web-antd-vogo/src/views/system/role/index.vue` 的模式，实现套餐列表页。包含：

- 搜索栏：套餐名称、套餐编码、状态
- 表格列：名称、编码、最大用户数、最大存储、最大应用数、关联租户数、状态、排序、操作
- 新增/编辑/删除/启停操作
- 配额值为 0 时显示"不限"

> 完整 Vue 代码较长，实现时严格遵循 role/index.vue 的代码结构，替换数据源和列定义即可。

- [ ] **Step 2: 提交**

```bash
git add apps/web-antd-vogo/src/views/tenant/package/index.vue
git commit -m "feat: 添加套餐管理列表页"
```

### Task 10: 套餐编辑弹窗

**Files:**

- Create: `apps/web-antd-vogo/src/views/tenant/package/edit.vue`

- [ ] **Step 1: 编写套餐编辑弹窗**

参考 `apps/web-antd-vogo/src/views/system/role/edit.vue` 的模式。包含：

- 表单字段：名称、编码、三项配额（InputNumber，placeholder 提示"0表示不限"）、排序、状态
- 菜单树勾选（与角色编辑弹窗中的菜单树完全相同的交互逻辑）
- 备注

> 菜单树的加载和勾选逻辑可直接复用 role/edit.vue 中的 `loadMenuTree` / `buildTreeData` / `getLeafKeys` / `handleCheck` 等方法。

- [ ] **Step 2: 提交**

```bash
git add apps/web-antd-vogo/src/views/tenant/package/edit.vue
git commit -m "feat: 添加套餐编辑弹窗"
```

---

## Chunk 5: 前端租户管理

### Task 11: 租户列表页

**Files:**

- Create: `apps/web-antd-vogo/src/views/tenant/list/index.vue`

- [ ] **Step 1: 编写租户列表页**

参考 role/index.vue 模式，但有以下特殊点：

- 搜索栏 6 个条件：租户名称、租户ID、套餐（Select，调用 `getTenantPackageListApi` 加载选项）、状态、Schema模式（Select: shared/isolated）、联系人
- 租户名称列为三行展示：名称 + 域名 + ID（带复制按钮）
- 到期时间列：7天内到期显示橙色 `Tag`，已过期显示红色 `Tag`
- 状态列：4 种状态（启用/停用/已过期/宽限期）对应不同颜色
- 操作列：详情（router.push 到 /tenant/detail/:id）、编辑、启停/续期（根据状态动态）
- 工具栏：新增、导出

- [ ] **Step 2: 提交**

```bash
git add apps/web-antd-vogo/src/views/tenant/list/index.vue
git commit -m "feat: 添加租户列表页"
```

### Task 12: 租户编辑弹窗

**Files:**

- Create: `apps/web-antd-vogo/src/views/tenant/list/edit.vue`

- [ ] **Step 1: 编写租户编辑弹窗**

多 Tab 弹窗，使用 `a-tabs` 组件：

- **Tab 1 基本信息**：租户名称、租户ID（创建时可输入，编辑时 disabled）、套餐（Select）、Schema模式（Radio，默认 shared，编辑时 disabled）、联系人三字段、到期时间（DatePicker）、宽限天数（InputNumber）、状态、备注
- **Tab 2 域名与主题**：独立域名（Input + DNS 提示 Alert）、Logo（Upload 组件，调用 attachment/upload API）、主题色（预设色块 + 自定义 ColorPicker）、暗色模式（Radio: auto/light/dark）
- **Tab 3 配额设置**：表格展示套餐默认值，每行有 Checkbox"自定义"，勾选后出现 InputNumber 输入覆盖值

创建成功时弹窗提示初始管理员密码。

- [ ] **Step 2: 提交**

```bash
git add apps/web-antd-vogo/src/views/tenant/list/edit.vue
git commit -m "feat: 添加租户编辑弹窗"
```

### Task 13: 租户详情页

**Files:**

- Create: `apps/web-antd-vogo/src/views/tenant/detail/index.vue`

- [ ] **Step 1: 编写租户详情页**

布局参考设计文档第三部分 3.3 节：

- 顶栏：面包屑返回 + 租户名称/ID/状态 + 操作按钮
- 4 列信息卡片：套餐+模式、到期时间+剩余天数、联系人、域名
- 配额进度条：3 列，使用 `a-progress`，颜色阈值：绿 <70%、橙 70-90%、红 >90%
- 底部双栏：左侧主题配置展示、右侧最近操作日志（调用 oper-log API 筛选租户相关操作）

数据加载：`onMounted` 调用 `getTenantDetailApi(route.params.id)`

- [ ] **Step 2: 提交**

```bash
git add apps/web-antd-vogo/src/views/tenant/detail/index.vue
git commit -m "feat: 添加租户详情页"
```

- [ ] **Step 3: 验证前端编译**

```bash
pnpm build:vogo
```

Expected: 编译成功

---

## Chunk 6: 租户中间件更新 + 到期定时任务

### Task 14: 更新租户中间件（已过期只读模式）

**Files:**

- Modify: `apps/server/internal/middleware/tenant.go` — 在状态检查处添加已过期只读逻辑

- [ ] **Step 1: 更新中间件状态检查**

在 `TenantResolver` 函数中，找到 `tenant.Status != consts.StatusEnabled` 的检查，替换为：

```go
	// 检查租户状态
	// 超级管理员（default 租户）操作其他租户的管理接口不受限制
	// 这里 tenantId 是被操作的租户，超级管理员的请求 tenantId 通常是 "default"
	switch tenant.Status {
	case consts.StatusEnabled:
		// 正常通过
	case 3: // 已过期（只读模式）
		if r.Method != "GET" && tenantId != "default" {
			r.SetError(gerror.NewCode(gcode.New(-1, "", nil), "租户已过期，请续费后操作"))
			return
		}
	case 4: // 宽限期（同已过期，只读）
		if r.Method != "GET" && tenantId != "default" {
			r.SetError(gerror.NewCode(gcode.New(-1, "", nil), "租户处于宽限期，请尽快续费"))
			return
		}
	default: // 停用（default 租户除外）
		if tenantId != "default" {
			r.SetError(gerror.NewCode(gcode.New(-1, "", nil), "租户已禁用"))
			return
		}
	}
```

> **注意**：现有中间件的状态检查逻辑是 `if tenant.Status != consts.StatusEnabled`。需要将其改为 switch-case 以支持多种状态。同时需在 `consts/consts.go` 中确认或添加状态常量。

- [ ] **Step 2: 在 consts 中添加租户状态常量**

检查 `apps/server/internal/consts/consts.go`，如果没有以下常量则添加：

```go
// 租户状态
TenantStatusEnabled  = 1 // 启用
TenantStatusDisabled = 2 // 停用
TenantStatusExpired  = 3 // 已过期
TenantStatusGrace    = 4 // 宽限期
```

- [ ] **Step 3: 提交**

```bash
git add apps/server/internal/middleware/tenant.go apps/server/internal/consts/consts.go
git commit -m "feat: 租户中间件支持已过期只读模式"
```

### Task 15: 到期检查定时任务

**Files:**

- Create: `apps/server/internal/service/tenant_cron.go`

- [ ] **Step 1: 编写到期检查服务**

```go
package service

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/utility"
)

type sTenantCron struct{}

var tenantCronService = &sTenantCron{}

func TenantCron() *sTenantCron {
	return tenantCronService
}

// CheckExpire 检查租户到期状态（每天0点执行）
func (s *sTenantCron) CheckExpire(ctx context.Context) error {
	now := gtime.Now()

	// 1. 启用中 + 已到期 → 标记为已过期
	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`UPDATE public.tenant SET status = 3, updated_at = $1
		 WHERE status = 1 AND expire_at IS NOT NULL AND expire_at <= $2 AND deleted_at IS NULL`,
		now, now,
	)
	if err != nil {
		g.Log().Errorf(ctx, "检查租户到期失败: %v", err)
		return err
	}

	// 2. 已过期 + 宽限期结束 → 标记为停用
	_, err = g.DB().Ctx(ctx).Exec(ctx,
		`UPDATE public.tenant SET status = 2, updated_at = $1
		 WHERE status = 3 AND expire_at IS NOT NULL
		   AND expire_at + (grace_days || ' days')::INTERVAL <= $2
		   AND deleted_at IS NULL`,
		now, now,
	)
	if err != nil {
		g.Log().Errorf(ctx, "检查租户宽限期失败: %v", err)
		return err
	}

	return nil
}

// NotifyExpiring 通知即将到期的租户（每天9点执行）
func (s *sTenantCron) NotifyExpiring(ctx context.Context) error {
	now := time.Now()
	sevenDaysLater := now.AddDate(0, 0, 7)

	// 查询7天内到期的启用中租户
	type expiringTenant struct {
		Id           string `json:"id"`
		Name         string `json:"name"`
		ContactEmail string `json:"contactEmail"`
		ExpireAt     string `json:"expireAt"`
	}
	var tenants []expiringTenant
	err := g.DB().Ctx(ctx).Raw(
		`SELECT id, name, contact_email, expire_at FROM public.tenant
		 WHERE status = 1 AND expire_at IS NOT NULL
		   AND expire_at > $1 AND expire_at <= $2
		   AND deleted_at IS NULL`,
		now, sevenDaysLater,
	).Scan(&tenants)
	if err != nil {
		return err
	}

	// 为每个即将到期的租户创建站内通知
	for _, t := range tenants {
		noticeId := utility.GenID()
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`INSERT INTO shared.admin_notice (id, tenant_id, title, content, type, status, created_at)
			 VALUES ($1, 'default', $2, $3, 2, 1, $4)`,
			noticeId,
			"租户到期提醒",
			"租户「"+t.Name+"」("+t.Id+") 将于 "+t.ExpireAt+" 到期，请及时续费。",
			now.Format("2006-01-02 15:04:05"),
		)
		if err != nil {
			g.Log().Errorf(ctx, "创建到期通知失败: tenant=%s, err=%v", t.Id, err)
		}
	}

	return nil
}
```

- [ ] **Step 2: 修改 cron_engine.go 注册租户定时任务**

**Modify:** `apps/server/internal/service/cron_engine.go`

在 `Start()` 方法中现有的 `s.Register(...)` 调用之后添加：

```go
s.Register("tenant_expire_check", func(ctx context.Context) error {
    return TenantCron().CheckExpire(ctx)
})
s.Register("tenant_expire_notify", func(ctx context.Context) error {
    return TenantCron().NotifyExpiring(ctx)
})
```

> **注意**：`Register` 方法的签名需与 cron_engine 中现有调用保持一致。实现时先阅读 `cron_engine.go` 确认 `Register` 的参数类型。

- [ ] **Step 3: 在迁移文件末尾追加定时任务种子数据**

在 `000008_tenant_management.up.sql` 末尾追加（RLS 上下文已在前面设置）：

```sql
-- 注册到期检查定时任务
INSERT INTO shared.sys_cron (id, tenant_id, name, group_name, invoke_target, cron_expression, misfire_policy, concurrent, status, sort, created_at)
VALUES
  (801, 'default', '租户到期检查', 'tenant', 'tenant_expire_check', '0 0 0 * * *', 0, 0, 1, 0, NOW()),
  (802, 'default', '租户到期通知', 'tenant', 'tenant_expire_notify', '0 0 9 * * *', 0, 0, 1, 0, NOW())
ON CONFLICT DO NOTHING;
```

> `misfire_policy=0` 避免每次重启时立即执行。

- [ ] **Step 3: 提交**

```bash
git add apps/server/internal/service/tenant_cron.go
# 如果修改了迁移文件或 cron_engine.go 也一并 add
git commit -m "feat: 添加租户到期检查和通知定时任务"
```

### Task 16: 最终验证

- [ ] **Step 1: 后端编译检查**

```bash
cd apps/server && go build ./...
```

- [ ] **Step 2: 前端编译检查**

```bash
pnpm build:vogo
```

- [ ] **Step 3: 执行数据库迁移**

根据项目的迁移工具执行 000008 迁移。

- [ ] **Step 4: 启动后端并验证 API**

```bash
cd apps/server && gf run main.go
```

验证以下 API 可正常访问：

- GET `/admin/tenant/package/list`
- POST `/admin/tenant/package/edit`
- GET `/admin/tenant/list`
- POST `/admin/tenant/edit`

- [ ] **Step 5: 启动前端并验证页面**

```bash
pnpm dev:vogo
```

验证以下页面可正常渲染：

- `/tenant/package` — 套餐列表
- `/tenant/list` — 租户列表
- 新增套餐 → 新增租户 → 查看详情的完整流程

- [ ] **Step 6: 最终提交**

```bash
git add -A
git commit -m "feat: 完成租户管理模块全部功能"
```
