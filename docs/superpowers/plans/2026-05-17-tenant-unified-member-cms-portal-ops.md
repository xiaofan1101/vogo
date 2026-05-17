# Tenant Unified Member CMS Portal Ops Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build unified tenant-scoped members, CMS-driven SaaS portal, and ops management on top of the existing Vogo SaaS backend.

**Architecture:** Keep `admin_user` as the backend operator identity and add `tenant_member` as the frontend/business member identity scoped by `tenant_id`. CMS tables are tenant-scoped and drive both the platform portal and tenant portals. Ops management reuses existing monitor, cron log, tenant migration, and storage primitives with admin permission checks.

**Tech Stack:** GoFrame v2 backend, PostgreSQL migrations with RLS, Vue 3 + TypeScript + Vite, Ant Design Vue admin, a new lightweight Vue portal app.

---

## File Structure

- Create backend API contracts:
  - `apps/server/api/admin/v1/member.go`
  - `apps/server/api/admin/v1/cms.go`
  - `apps/server/api/admin/v1/ops.go`
  - `apps/server/api/admin/v1/portal.go`
- Create backend controllers:
  - `apps/server/internal/controller/admin/member.go`
  - `apps/server/internal/controller/admin/cms.go`
  - `apps/server/internal/controller/admin/ops.go`
  - `apps/server/internal/controller/admin/portal.go`
- Create backend services:
  - `apps/server/internal/service/member.go`
  - `apps/server/internal/service/cms.go`
  - `apps/server/internal/service/ops.go`
- Modify shared backend infrastructure:
  - `apps/server/utility/jwt.go`
  - `apps/server/internal/cmd/cmd.go`
  - `apps/server/internal/middleware/permission.go`
  - `apps/server/internal/service/tenant_scope.go`
- Create migrations:
  - `apps/server/manifest/migrations/000028_member_cms_ops.up.sql`
  - `apps/server/manifest/migrations/000028_member_cms_ops.down.sql`
  - `apps/server/manifest/tenant_migrations/000005_member_cms_ops.up.sql`
- Create backend tests:
  - `apps/server/utility/jwt_test.go`
  - `apps/server/internal/service/member_test.go`
  - `apps/server/internal/service/cms_test.go`
  - `apps/server/internal/service/ops_test.go`
  - `apps/server/internal/middleware/permission_test.go`
- Create admin frontend API and pages:
  - `apps/web-antd-vogo/src/api/member/member.ts`
  - `apps/web-antd-vogo/src/api/cms/cms.ts`
  - `apps/web-antd-vogo/src/api/ops/ops.ts`
  - `apps/web-antd-vogo/src/router/routes/modules/member.ts`
  - `apps/web-antd-vogo/src/router/routes/modules/cms.ts`
  - `apps/web-antd-vogo/src/router/routes/modules/ops.ts`
  - `apps/web-antd-vogo/src/views/member/list/index.vue`
  - `apps/web-antd-vogo/src/views/member/level/index.vue`
  - `apps/web-antd-vogo/src/views/member/points-log/index.vue`
  - `apps/web-antd-vogo/src/views/member/login-log/index.vue`
  - `apps/web-antd-vogo/src/views/cms/category/index.vue`
  - `apps/web-antd-vogo/src/views/cms/article/index.vue`
  - `apps/web-antd-vogo/src/views/cms/block/index.vue`
  - `apps/web-antd-vogo/src/views/ops/overview/index.vue`
  - `apps/web-antd-vogo/src/views/ops/cron-log/index.vue`
  - `apps/web-antd-vogo/src/views/ops/migration/index.vue`
  - `apps/web-antd-vogo/src/views/ops/storage/index.vue`
- Create portal app:
  - `apps/portal/package.json`
  - `apps/portal/index.html`
  - `apps/portal/tsconfig.json`
  - `apps/portal/vite.config.ts`
  - `apps/portal/src/main.ts`
  - `apps/portal/src/App.vue`
  - `apps/portal/src/api.ts`
  - `apps/portal/src/styles.css`
- Modify root package scripts:
  - `package.json`

## Task 1: Member Token And Tenant Helper Tests

**Files:**

- Modify: `apps/server/utility/jwt_test.go`
- Create: `apps/server/internal/service/member_test.go`
- Modify: `apps/server/utility/jwt.go`
- Create: `apps/server/internal/service/member.go`

- [ ] **Step 1: Write failing tests**

Add tests proving frontend member tokens are distinct from admin tokens and member identity normalization is tenant-scoped:

```go
func TestMemberAccessTokenRoundTrip(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		ctx := gctx.New()
		token, err := GenerateMemberAccessToken(ctx, 11, "default", "alice", "s1")
		t.AssertNil(err)
		t.AssertNE(token, "")
		claims, err := ParseMemberAccessToken(ctx, token)
		t.AssertNil(err)
		t.Assert(claims.MemberId, int64(11))
		t.Assert(claims.TenantId, "default")
		t.Assert(claims.Purpose, "member")
	})
}
```

```go
func TestNormalizeMemberIdentity(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(normalizeMemberIdentity("  Alice "), "alice")
		t.Assert(normalizeMemberIdentity("13800138000"), "13800138000")
		t.Assert(isValidMemberIdentity(""), false)
		t.Assert(isValidMemberIdentity("alice"), true)
	})
}
```

- [ ] **Step 2: Run failing tests**

Run: `cd apps/server && go test ./utility ./internal/service -run 'TestMemberAccessTokenRoundTrip|TestNormalizeMemberIdentity'`

Expected: FAIL because member token helpers and member identity helpers do not exist yet.

- [ ] **Step 3: Implement minimal helpers**

Add member JWT claims/helpers in `utility/jwt.go` and member normalization helpers in `internal/service/member.go`.

- [ ] **Step 4: Verify tests pass**

Run: `cd apps/server && go test ./utility ./internal/service -run 'TestMemberAccessTokenRoundTrip|TestNormalizeMemberIdentity'`

Expected: PASS.

## Task 2: Database Migrations And Tenant Scope

**Files:**

- Create: `apps/server/manifest/migrations/000028_member_cms_ops.up.sql`
- Create: `apps/server/manifest/migrations/000028_member_cms_ops.down.sql`
- Create: `apps/server/manifest/tenant_migrations/000005_member_cms_ops.up.sql`
- Modify: `apps/server/internal/service/tenant_scope.go`

- [ ] **Step 1: Write migration content**

Create tenant-scoped tables for `tenant_member_level`, `tenant_member`, `tenant_member_points_log`, `tenant_member_login_log`, `cms_category`, `cms_article`, `cms_page`, and `cms_block`, plus menu seed data and permission buttons.

- [ ] **Step 2: Add tenant scoped table names**

Add the new table names to `tenantScopedTables` so isolated schema tenants can resolve qualified table names.

- [ ] **Step 3: Verify migration hygiene**

Run: `git diff --check apps/server/manifest/migrations/000028_member_cms_ops.up.sql apps/server/manifest/migrations/000028_member_cms_ops.down.sql apps/server/manifest/tenant_migrations/000005_member_cms_ops.up.sql apps/server/internal/service/tenant_scope.go`

Expected: no output.

## Task 3: Backend Member APIs

**Files:**

- Create: `apps/server/api/admin/v1/member.go`
- Create: `apps/server/internal/controller/admin/member.go`
- Modify: `apps/server/internal/service/member.go`
- Modify: `apps/server/internal/cmd/cmd.go`
- Modify: `apps/server/internal/middleware/permission.go`
- Modify: `apps/server/internal/middleware/permission_test.go`

- [ ] **Step 1: Write failing permission tests**

Extend `TestPermissionCodesForExtendedRoutes` with member routes:

```go
codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/member/list", false)
t.Assert(ok, true)
t.Assert(codes, []string{"member:tenant-member:list"})
codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/member/edit", false)
t.Assert(ok, true)
t.Assert(codes, []string{"member:tenant-member:add"})
codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/member/edit", true)
t.Assert(ok, true)
t.Assert(codes, []string{"member:tenant-member:edit"})
```

- [ ] **Step 2: Run failing permission tests**

Run: `cd apps/server && go test ./internal/middleware -run TestPermissionCodesForExtendedRoutes`

Expected: FAIL because member route rules do not exist yet.

- [ ] **Step 3: Implement member contracts, controller, service, routes, permissions**

Implement list/edit/delete/status/reset-password, level list/edit/delete/status, points adjust/list, and member login log list.

- [ ] **Step 4: Verify backend member tests**

Run: `cd apps/server && go test ./internal/middleware ./internal/service -run 'TestPermissionCodesForExtendedRoutes|TestNormalizeMemberIdentity'`

Expected: PASS.

## Task 4: CMS And Portal Public APIs

**Files:**

- Create: `apps/server/api/admin/v1/cms.go`
- Create: `apps/server/api/admin/v1/portal.go`
- Create: `apps/server/internal/controller/admin/cms.go`
- Create: `apps/server/internal/controller/admin/portal.go`
- Create: `apps/server/internal/service/cms.go`
- Modify: `apps/server/internal/cmd/cmd.go`
- Modify: `apps/server/internal/middleware/permission.go`
- Create: `apps/server/internal/service/cms_test.go`

- [ ] **Step 1: Write failing CMS helper tests**

Test slug normalization and public content filtering:

```go
func TestNormalizeCmsSlug(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(normalizeCmsSlug(" Product News "), "product-news")
		t.Assert(normalizeCmsSlug(""), "")
	})
}
```

- [ ] **Step 2: Run failing CMS tests**

Run: `cd apps/server && go test ./internal/service -run TestNormalizeCmsSlug`

Expected: FAIL because CMS helpers do not exist yet.

- [ ] **Step 3: Implement CMS contracts, controller, service, routes, permissions**

Implement category/article/block/page management and public portal content endpoints for site config, home content, article list, and article detail.

- [ ] **Step 4: Verify CMS tests**

Run: `cd apps/server && go test ./internal/service ./internal/middleware -run 'TestNormalizeCmsSlug|TestPermissionCodesForExtendedRoutes'`

Expected: PASS.

## Task 5: Ops Backend APIs

**Files:**

- Create: `apps/server/api/admin/v1/ops.go`
- Create: `apps/server/internal/controller/admin/ops.go`
- Create: `apps/server/internal/service/ops.go`
- Create: `apps/server/internal/service/ops_test.go`
- Modify: `apps/server/internal/cmd/cmd.go`
- Modify: `apps/server/internal/middleware/permission.go`

- [ ] **Step 1: Write failing ops status test**

```go
func TestBuildOpsStatus(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		item := buildOpsStatus("database", true, "")
		t.Assert(item.Name, "database")
		t.Assert(item.Status, "ok")
		item = buildOpsStatus("redis", false, "dial failed")
		t.Assert(item.Status, "error")
		t.Assert(item.Message, "dial failed")
	})
}
```

- [ ] **Step 2: Run failing ops test**

Run: `cd apps/server && go test ./internal/service -run TestBuildOpsStatus`

Expected: FAIL because ops status helpers do not exist.

- [ ] **Step 3: Implement ops contracts, controller, service, routes, permissions**

Implement overview, health, cron-log, migration, and storage endpoints.

- [ ] **Step 4: Verify ops tests**

Run: `cd apps/server && go test ./internal/service ./internal/middleware -run 'TestBuildOpsStatus|TestPermissionCodesForExtendedRoutes'`

Expected: PASS.

## Task 6: Admin Frontend

**Files:**

- Create all admin API/page/router files listed in File Structure.

- [ ] **Step 1: Create API clients**

Create typed request wrappers for member, CMS, and ops endpoints.

- [ ] **Step 2: Create route modules**

Add member, CMS, and ops route modules using lazy-loaded Vben routes.

- [ ] **Step 3: Create list-oriented Ant Design Vue pages**

Build dense management pages for member list, levels, points logs, login logs, categories, articles, blocks, ops overview, cron logs, migration state, and storage status.

- [ ] **Step 4: Verify admin app typecheck**

Run: `pnpm -F @vben/web-antd-vogo run typecheck`

Expected: PASS.

## Task 7: Portal Frontend

**Files:**

- Create all portal files listed in File Structure.
- Modify: `package.json`

- [ ] **Step 1: Create lightweight Vue portal app**

Create `apps/portal` with homepage, product sections, solutions, pricing, cases, article list, login/register, and member center.

- [ ] **Step 2: Wire CMS and member APIs**

Fetch `/portal/site/config`, `/portal/cms/home`, `/portal/cms/articles`, and member auth/profile endpoints.

- [ ] **Step 3: Add root scripts**

Add `dev:portal` and `build:portal`.

- [ ] **Step 4: Verify portal build**

Run: `pnpm -F @vben/portal run typecheck` and `pnpm -F @vben/portal run build`

Expected: PASS.

## Task 8: Full Verification And Commit

**Files:**

- All changed files.

- [ ] **Step 1: Run backend tests**

Run: `cd apps/server && go test ./...`

Expected: PASS.

- [ ] **Step 2: Run frontend type checks**

Run: `pnpm -F @vben/web-antd-vogo run typecheck` and `pnpm -F @vben/portal run typecheck`

Expected: PASS.

- [ ] **Step 3: Run portal build**

Run: `pnpm -F @vben/portal run build`

Expected: PASS.

- [ ] **Step 4: Commit implementation**

Run:

```bash
git add apps/server apps/web-antd-vogo apps/portal package.json docs/superpowers/plans/2026-05-17-tenant-unified-member-cms-portal-ops.md
git commit -m "feat: 增加租户会员CMS官网运维模块"
```
