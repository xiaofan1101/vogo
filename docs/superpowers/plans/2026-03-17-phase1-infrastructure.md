# 第一期：基础设施 + 代码生成器 实施计划

> **For agentic workers:** REQUIRED: Use superpowers:subagent-driven-development (if subagents available) or superpowers:executing-plans to implement this plan. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 搭建 GoFrame 后端骨架，实现多租户基础设施、JWT 认证、统一响应，并完成 vogo-gen 代码生成器 CLI。

**Architecture:** GoFrame v2.10 四层架构（api → controller → service → dao），PostgreSQL 多租户混合隔离（shared RLS + isolated schema），JWT 认证对接前端已有流程。

**Tech Stack:** Go 1.26, GoFrame v2.10, PostgreSQL, Redis, golang-migrate, Casbin, Snowflake ID

**Spec:** `docs/superpowers/specs/2026-03-17-vogo-development-plan-design.md`

---

## Chunk 1: 项目初始化 + 数据库 + 统一响应

### Task 1: GoFrame 项目初始化

**Files:**

- Create: `apps/server/` (via `gf init`)
- Modify: `apps/server/go.mod`
- Modify: `apps/server/hack/config.yaml`
- Modify: `apps/server/manifest/config/config.yaml`

- [ ] **Step 1: 初始化 GoFrame 项目**

```bash
cd /Users/user/Documents/code/GolandProjects/vogo/apps
gf init server
cd server
```

- [ ] **Step 2: 安装核心依赖**

```bash
cd /Users/user/Documents/code/GolandProjects/vogo/apps/server
go get github.com/gogf/gf/contrib/drivers/pgsql/v2
go get github.com/gogf/gf/contrib/nosql/redis/v2
go get github.com/bwmarrin/snowflake
go get github.com/golang-migrate/migrate/v4
go get github.com/golang-migrate/migrate/v4/database/postgres
go get github.com/golang-migrate/migrate/v4/source/file
```

- [ ] **Step 3: 清理默认生成的示例代码**

删除 `gf init` 生成的示例 api、controller、hello 相关文件，保留项目骨架。

- [ ] **Step 4: 配置 config.yaml**

编辑 `apps/server/manifest/config/config.yaml`：

```yaml
server:
  address: ":8000"
  openapiPath: "/api.json"
  swaggerPath: "/swagger"

database:
  default:
    type: "pgsql"
    host: "127.0.0.1"
    port: "5432"
    user: "vogo"
    pass: "vogo_password"
    name: "vogo"
    timezone: "Asia/Shanghai"
    extra: "sslmode=disable"
    createdAt: "created_at"
    updatedAt: "updated_at"
    deletedAt: "deleted_at"
  admin:
    type: "pgsql"
    host: "127.0.0.1"
    port: "5432"
    user: "vogo_admin"
    pass: "vogo_admin_password"
    name: "vogo"

redis:
  default:
    address: "127.0.0.1:6379"
    db: 0

tenant:
  mode: "saas"
  defaultSchema: "shared"
  defaultTenantId: "default"

jwt:
  accessSecret: "vogo-access-secret-key-change-in-production"
  refreshSecret: "vogo-refresh-secret-key-change-in-production"
  accessExpire: 7200
  refreshExpire: 604800

logger:
  path: "./logs"
  level: "info"
  stdout: true
  ctxKeys: ["traceId", "tenantId", "userId"]
```

- [ ] **Step 5: 配置 hack/config.yaml**

编辑 `apps/server/hack/config.yaml` 配置 gf gen 工具：

```yaml
gfcli:
  gen:
    dao:
      - link: "pgsql:host=127.0.0.1 port=5432 user=vogo password=vogo_password dbname=vogo sslmode=disable"
        tables: ""
        descriptionTag: true
        noModelComment: true
        jsonCase: "camelCase"
        gJsonSupport: true
  docker:
    build: "-a -installsuffix cgo"
    tagName: "vogo"
```

- [ ] **Step 6: 确认项目能编译运行**

```bash
cd /Users/user/Documents/code/GolandProjects/vogo/apps/server
go build ./...
```

- [ ] **Step 7: 提交**

```bash
git add apps/server/
git commit -m "feat: 初始化 GoFrame 后端项目骨架"
```

---

### Task 2: 数据库迁移基础设施

**Files:**

- Create: `apps/server/manifest/migrations/000001_init_schemas.up.sql`
- Create: `apps/server/manifest/migrations/000001_init_schemas.down.sql`
- Create: `apps/server/internal/cmd/migrate.go`

- [ ] **Step 1: 创建初始迁移文件 - up**

创建 `apps/server/manifest/migrations/000001_init_schemas.up.sql`：

```sql
-- 创建 shared schema
CREATE SCHEMA IF NOT EXISTS shared;

-- 租户注册表（public schema）
CREATE TABLE IF NOT EXISTS public.tenant (
    id          VARCHAR(32) PRIMARY KEY,
    name        VARCHAR(100) NOT NULL,
    schema_mode VARCHAR(20) DEFAULT 'shared',
    schema_name VARCHAR(64) DEFAULT 'shared',
    db_host     VARCHAR(255),
    status      SMALLINT DEFAULT 1,
    remark      TEXT,
    created_at  TIMESTAMPTZ DEFAULT NOW(),
    updated_at  TIMESTAMPTZ DEFAULT NOW()
);

-- 插入默认租户
INSERT INTO public.tenant (id, name, schema_mode, schema_name, status)
VALUES ('default', '默认租户', 'shared', 'shared', 1)
ON CONFLICT (id) DO NOTHING;

-- 临时用户表（用于第一期认证测试，第二期会被代码生成器重建）
CREATE TABLE IF NOT EXISTS shared.admin_user (
    id          BIGINT PRIMARY KEY,
    tenant_id   VARCHAR(32) NOT NULL DEFAULT 'default',
    username    VARCHAR(64) NOT NULL,
    password    VARCHAR(128) NOT NULL,
    real_name   VARCHAR(64) DEFAULT '',
    avatar      VARCHAR(255) DEFAULT '',
    status      SMALLINT DEFAULT 1,
    remark      TEXT,
    created_by  BIGINT,
    updated_by  BIGINT,
    deleted_by  BIGINT,
    created_at  TIMESTAMPTZ DEFAULT NOW(),
    updated_at  TIMESTAMPTZ DEFAULT NOW(),
    deleted_at  TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_admin_user_username ON shared.admin_user (tenant_id, username) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_admin_user_tenant_id ON shared.admin_user (tenant_id);

-- 启用 RLS
ALTER TABLE shared.admin_user ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_admin_user ON shared.admin_user
    USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);
```

- [ ] **Step 2: 创建初始迁移文件 - down**

创建 `apps/server/manifest/migrations/000001_init_schemas.down.sql`：

```sql
DROP POLICY IF EXISTS tenant_isolation_admin_user ON shared.admin_user;
DROP TABLE IF EXISTS shared.admin_user;
DROP TABLE IF EXISTS public.tenant;
DROP SCHEMA IF EXISTS shared;
```

- [ ] **Step 3: 手动执行迁移验证**

```bash
# 先创建数据库和用户（如果还没有）
psql -U postgres -c "CREATE USER vogo WITH PASSWORD 'vogo_password';"
psql -U postgres -c "CREATE DATABASE vogo OWNER vogo;"
psql -U postgres -c "GRANT ALL PRIVILEGES ON DATABASE vogo TO vogo;"

# 安装 migrate CLI
go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest

# 执行迁移
cd /Users/user/Documents/code/GolandProjects/vogo/apps/server
migrate -path manifest/migrations -database "postgres://vogo:vogo_password@127.0.0.1:5432/vogo?sslmode=disable" up
```

- [ ] **Step 4: 插入测试用户数据**

```bash
psql -U vogo -d vogo -c "
SET app.tenant_id = 'default';
INSERT INTO shared.admin_user (id, tenant_id, username, password, real_name, status)
VALUES
  (1, 'default', 'vben', '\$2a\$10\$placeholder_hash', 'Vben', 1),
  (2, 'default', 'admin', '\$2a\$10\$placeholder_hash', 'Admin', 1)
ON CONFLICT DO NOTHING;
"
```

> 注：密码哈希会在 Task 4（认证）中用 bcrypt 正式生成。

- [ ] **Step 5: 提交**

```bash
git add apps/server/manifest/migrations/
git commit -m "feat: 添加数据库迁移基础设施和初始 schema"
```

---

### Task 3: 常量定义 + Snowflake ID

**Files:**

- Create: `apps/server/internal/consts/consts.go`
- Create: `apps/server/internal/consts/error_code.go`
- Create: `apps/server/utility/snowflake.go`

- [ ] **Step 1: 创建常量定义**

创建 `apps/server/internal/consts/consts.go`：

```go
package consts

// 通用状态
const (
	StatusEnabled  = 1 // 启用
	StatusDisabled = 2 // 禁用
)

// 响应码
const (
	CodeSuccess = 0  // 成功
	CodeError   = -1 // 通用错误
)

// 上下文 key
const (
	CtxKeyTenantId = "tenantId"
	CtxKeyUserId   = "userId"
	CtxKeyUsername  = "username"
	CtxKeyRoleIds  = "roleIds"
	CtxKeyTraceId  = "traceId"
)
```

- [ ] **Step 2: 创建错误码定义**

创建 `apps/server/internal/consts/error_code.go`：

```go
package consts

// 认证/授权错误 10xxx
const (
	CodeNotLoggedIn    = 10001 // 未登录
	CodeTokenExpired   = 10002 // Token 过期
	CodeNoPermission   = 10003 // 无权限
	CodeInvalidToken   = 10004 // 无效 Token
)

// 参数校验错误 20xxx
const (
	CodeParamMissing   = 20001 // 参数缺失
	CodeParamInvalid   = 20002 // 参数格式错误
)

// 业务错误 30xxx
const (
	CodeUserExists     = 30001 // 用户已存在
	CodeUserNotFound   = 30002 // 用户不存在
	CodePasswordWrong  = 30003 // 密码错误
)

// 系统错误 50xxx
const (
	CodeDbError    = 50001 // 数据库异常
	CodeRedisError = 50002 // Redis 异常
)
```

- [ ] **Step 3: 创建 Snowflake ID 工具**

创建 `apps/server/utility/snowflake.go`：

```go
package utility

import (
	"github.com/bwmarrin/snowflake"
)

var node *snowflake.Node

func init() {
	var err error
	node, err = snowflake.NewNode(1)
	if err != nil {
		panic("初始化 Snowflake 失败: " + err.Error())
	}
}

// GenID 生成 Snowflake ID
func GenID() int64 {
	return node.Generate().Int64()
}
```

- [ ] **Step 4: 确认编译通过**

```bash
cd /Users/user/Documents/code/GolandProjects/vogo/apps/server
go build ./...
```

- [ ] **Step 5: 提交**

```bash
git add apps/server/internal/consts/ apps/server/utility/
git commit -m "feat: 添加常量定义、错误码和 Snowflake ID 生成器"
```

---

### Task 4: 统一响应中间件

**Files:**

- Create: `apps/server/internal/middleware/response.go`

- [ ] **Step 1: 创建统一响应中间件**

创建 `apps/server/internal/middleware/response.go`：

```go
package middleware

import (
	"net/http"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/net/ghttp"
)

// JsonResponse 统一响应结构
type JsonResponse struct {
	Code    int         `json:"code"`
	Data    interface{} `json:"data"`
	Message string      `json:"message"`
	Error   interface{} `json:"error"`
}

// ResponseHandler 统一响应包装中间件
func ResponseHandler(r *ghttp.Request) {
	r.Middleware.Next()

	// 已经有自定义的响应内容，不再包装
	if r.Response.BufferLength() > 0 {
		return
	}

	var (
		code    = 0
		msg     = "ok"
		errData interface{}
		data    = r.GetHandlerResponse()
		err     = r.GetError()
	)

	if err != nil {
		// 从错误中提取 code
		code = gerror.Code(err).Code()
		if code == gcode.CodeNil.Code() {
			code = -1
		}
		msg = err.Error()
		errData = gerror.Current(err).Error()
		data = nil

		// 根据错误码设置 HTTP 状态码
		httpStatus := http.StatusInternalServerError
		switch {
		case code >= 10001 && code <= 10004:
			httpStatus = http.StatusUnauthorized
		case code == 10003:
			httpStatus = http.StatusForbidden
		case code >= 20001 && code <= 20099:
			httpStatus = http.StatusBadRequest
		}
		r.Response.Status = httpStatus
	}

	r.Response.WriteJson(JsonResponse{
		Code:    code,
		Data:    data,
		Message: msg,
		Error:   errData,
	})
}
```

- [ ] **Step 2: 确认编译通过**

```bash
cd /Users/user/Documents/code/GolandProjects/vogo/apps/server
go build ./...
```

- [ ] **Step 3: 提交**

```bash
git add apps/server/internal/middleware/response.go
git commit -m "feat: 添加统一响应包装中间件"
```

---

### Task 5: CORS 中间件

**Files:**

- Create: `apps/server/internal/middleware/cors.go`

- [ ] **Step 1: 创建 CORS 中间件**

创建 `apps/server/internal/middleware/cors.go`：

```go
package middleware

import (
	"github.com/gogf/gf/v2/net/ghttp"
)

// CORS 跨域资源共享中间件
func CORS(r *ghttp.Request) {
	r.Response.CORSDefault()
	r.Middleware.Next()
}
```

- [ ] **Step 2: 提交**

```bash
git add apps/server/internal/middleware/cors.go
git commit -m "feat: 添加 CORS 中间件"
```

---

### Task 6: 多租户中间件

**Files:**

- Create: `apps/server/internal/middleware/tenant.go`

- [ ] **Step 1: 创建多租户解析中间件**

创建 `apps/server/internal/middleware/tenant.go`：

```go
package middleware

import (
	"fmt"
	"regexp"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/consts"
)

var schemaNamePattern = regexp.MustCompile(`^tenant_[a-z0-9_]+$`)

// TenantResolver 租户解析中间件
func TenantResolver(r *ghttp.Request) {
	ctx := r.GetCtx()

	// 读取租户模式
	tenantMode, _ := g.Cfg().Get(ctx, "tenant.mode", "saas")

	var tenantId string

	if tenantMode.String() == "private" {
		// 私有化部署：使用固定租户 ID
		defaultTenantId, _ := g.Cfg().Get(ctx, "tenant.defaultTenantId", "default")
		tenantId = defaultTenantId.String()
	} else {
		// SaaS 模式：从 Header 或 Token 中解析
		tenantId = r.GetHeader("X-Tenant-Id")
		if tenantId == "" {
			// 尝试从上下文获取（AdminAuth 中间件可能已解析 Token 并设置）
			if v := r.GetCtxVar(consts.CtxKeyTenantId); !v.IsEmpty() {
				tenantId = v.String()
			}
		}
		if tenantId == "" {
			defaultTenantId, _ := g.Cfg().Get(ctx, "tenant.defaultTenantId", "default")
			tenantId = defaultTenantId.String()
		}
	}

	// 将 tenantId 存入上下文
	r.SetCtxVar(consts.CtxKeyTenantId, tenantId)

	// 查询租户信息并设置数据库隔离
	var tenant struct {
		SchemaMode string `json:"schema_mode"`
		SchemaName string `json:"schema_name"`
		Status     int    `json:"status"`
	}

	err := g.DB().Ctx(ctx).Raw("SELECT schema_mode, schema_name, status FROM public.tenant WHERE id = ?", tenantId).Scan(&tenant)
	if err != nil {
		r.SetError(gerror.NewCode(gcode.New(-1, "", nil), "租户不存在"))
		return
	}

	if tenant.Status != consts.StatusEnabled {
		r.SetError(gerror.NewCode(gcode.New(-1, "", nil), "租户已禁用"))
		return
	}

	// 设置数据库隔离
	if tenant.SchemaMode == "isolated" {
		// 校验 schema 名称安全性
		if !schemaNamePattern.MatchString(tenant.SchemaName) && tenant.SchemaName != "shared" {
			r.SetError(gerror.NewCode(gcode.New(-1, "", nil), "无效的租户 schema"))
			return
		}
		// isolated 模式：切换 search_path
		_, err = g.DB().Ctx(ctx).Exec(fmt.Sprintf("SET search_path TO %s, public", tenant.SchemaName))
	} else {
		// shared 模式：设置 RLS 变量（事务级别）
		_, err = g.DB().Ctx(ctx).Exec("SET LOCAL app.tenant_id = ?", tenantId)
	}

	if err != nil {
		g.Log().Errorf(ctx, "设置租户隔离失败: %v", err)
		r.SetError(gerror.NewCode(gcode.New(50001, "", nil), "系统内部错误"))
		return
	}

	// 设置默认 search_path 包含 shared
	if tenant.SchemaMode == "shared" {
		g.DB().Ctx(ctx).Exec("SET search_path TO shared, public")
	}

	r.Middleware.Next()
}

// TenantTransaction 带租户隔离的事务包装
func TenantTransaction(ctx interface{ GetCtx() interface{} }, fn func(ctx interface{}, tx gdb.TX) error) error {
	// 预留：后续实现事务级别的租户隔离
	return nil
}
```

- [ ] **Step 2: 确认编译通过**

```bash
cd /Users/user/Documents/code/GolandProjects/vogo/apps/server
go build ./...
```

- [ ] **Step 3: 提交**

```bash
git add apps/server/internal/middleware/tenant.go
git commit -m "feat: 添加多租户解析中间件（支持 shared/isolated 模式）"
```

---

## Chunk 2: JWT 认证 + 路由注册

### Task 7: JWT 工具类

**Files:**

- Create: `apps/server/utility/jwt.go`

- [ ] **Step 1: 创建 JWT 工具**

创建 `apps/server/utility/jwt.go`：

```go
package utility

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/golang-jwt/jwt/v5"
)

// JwtClaims JWT 载荷
type JwtClaims struct {
	UserId   int64    `json:"userId"`
	TenantId string   `json:"tenantId"`
	Username string   `json:"username"`
	RoleIds  []int64  `json:"roleIds"`
	jwt.RegisteredClaims
}

// GenerateAccessToken 生成 AccessToken
func GenerateAccessToken(ctx context.Context, userId int64, tenantId, username string, roleIds []int64) (string, error) {
	secret, _ := g.Cfg().Get(ctx, "jwt.accessSecret")
	expire, _ := g.Cfg().Get(ctx, "jwt.accessExpire", 7200)

	claims := JwtClaims{
		UserId:   userId,
		TenantId: tenantId,
		Username: username,
		RoleIds:  roleIds,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Duration(expire.Int()) * time.Second)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Issuer:    "vogo",
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(secret.String()))
}

// GenerateRefreshToken 生成 RefreshToken
func GenerateRefreshToken(ctx context.Context, userId int64, tenantId string) (string, error) {
	secret, _ := g.Cfg().Get(ctx, "jwt.refreshSecret")
	expire, _ := g.Cfg().Get(ctx, "jwt.refreshExpire", 604800)

	claims := jwt.RegisteredClaims{
		Subject:   fmt.Sprintf("%d", userId),
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Duration(expire.Int()) * time.Second)),
		IssuedAt:  jwt.NewNumericDate(time.Now()),
		Issuer:    "vogo",
		Audience:  jwt.ClaimStrings{tenantId},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(secret.String()))
}

// ParseAccessToken 解析 AccessToken
func ParseAccessToken(ctx context.Context, tokenString string) (*JwtClaims, error) {
	secret, _ := g.Cfg().Get(ctx, "jwt.accessSecret")

	token, err := jwt.ParseWithClaims(tokenString, &JwtClaims{}, func(token *jwt.Token) (interface{}, error) {
		return []byte(secret.String()), nil
	})
	if err != nil {
		return nil, err
	}

	if claims, ok := token.Claims.(*JwtClaims); ok && token.Valid {
		return claims, nil
	}

	return nil, fmt.Errorf("无效的 Token")
}

// ParseRefreshToken 解析 RefreshToken
func ParseRefreshToken(ctx context.Context, tokenString string) (*jwt.RegisteredClaims, error) {
	secret, _ := g.Cfg().Get(ctx, "jwt.refreshSecret")

	token, err := jwt.ParseWithClaims(tokenString, &jwt.RegisteredClaims{}, func(token *jwt.Token) (interface{}, error) {
		return []byte(secret.String()), nil
	})
	if err != nil {
		return nil, err
	}

	if claims, ok := token.Claims.(*jwt.RegisteredClaims); ok && token.Valid {
		return claims, nil
	}

	return nil, fmt.Errorf("无效的 RefreshToken")
}
```

> 注：需要 `go get github.com/golang-jwt/jwt/v5`

- [ ] **Step 2: 安装 jwt 依赖并编译**

```bash
cd /Users/user/Documents/code/GolandProjects/vogo/apps/server
go get github.com/golang-jwt/jwt/v5
go get golang.org/x/crypto/bcrypt
go build ./...
```

- [ ] **Step 3: 提交**

```bash
git add apps/server/utility/jwt.go apps/server/go.mod apps/server/go.sum
git commit -m "feat: 添加 JWT 工具类（签发和解析 Token）"
```

---

### Task 8: AdminAuth 认证中间件

**Files:**

- Create: `apps/server/internal/middleware/auth.go`

- [ ] **Step 1: 创建认证中间件**

创建 `apps/server/internal/middleware/auth.go`：

```go
package middleware

import (
	"strings"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/consts"
	"vogo/utility"
)

// AdminAuth 后台管理认证中间件
func AdminAuth(r *ghttp.Request) {
	ctx := r.GetCtx()

	// 从 Authorization header 获取 Token
	authHeader := r.GetHeader("Authorization")
	if authHeader == "" {
		r.SetError(gerror.NewCode(gcode.New(consts.CodeNotLoggedIn, "", nil), "未登录"))
		return
	}

	// 解析 Bearer Token
	parts := strings.SplitN(authHeader, " ", 2)
	if len(parts) != 2 || parts[0] != "Bearer" {
		r.SetError(gerror.NewCode(gcode.New(consts.CodeInvalidToken, "", nil), "无效的 Token 格式"))
		return
	}

	// 验证 Token
	claims, err := utility.ParseAccessToken(ctx, parts[1])
	if err != nil {
		r.SetError(gerror.NewCode(gcode.New(consts.CodeTokenExpired, "", nil), "Token 已过期或无效"))
		return
	}

	// 将用户信息注入上下文
	r.SetCtxVar(consts.CtxKeyUserId, claims.UserId)
	r.SetCtxVar(consts.CtxKeyUsername, claims.Username)
	r.SetCtxVar(consts.CtxKeyTenantId, claims.TenantId)
	r.SetCtxVar(consts.CtxKeyRoleIds, claims.RoleIds)

	r.Middleware.Next()
}
```

- [ ] **Step 2: 确认编译通过**

```bash
cd /Users/user/Documents/code/GolandProjects/vogo/apps/server
go build ./...
```

- [ ] **Step 3: 提交**

```bash
git add apps/server/internal/middleware/auth.go
git commit -m "feat: 添加 AdminAuth 认证中间件"
```

---

### Task 9: Auth API 定义 + Controller

**Files:**

- Create: `apps/server/api/admin/v1/auth.go`
- Create: `apps/server/internal/controller/admin/auth.go`
- Create: `apps/server/internal/service/auth.go`

- [ ] **Step 1: 创建 Auth API 定义**

创建 `apps/server/api/admin/v1/auth.go`：

```go
package v1

import "github.com/gogf/gf/v2/frame/g"

// LoginReq 登录请求
type LoginReq struct {
	g.Meta   `path:"/admin/auth/login" method:"post" tags:"认证" summary:"用户登录"`
	Username string `json:"username" v:"required#用户名不能为空"`
	Password string `json:"password" v:"required#密码不能为空"`
}

// LoginRes 登录响应
type LoginRes struct {
	UserId      int64    `json:"userId"`
	Username    string   `json:"username"`
	RealName    string   `json:"realName"`
	Avatar      string   `json:"avatar"`
	Roles       []string `json:"roles"`
	AccessToken string   `json:"accessToken"`
}

// RefreshTokenReq 刷新 Token 请求
type RefreshTokenReq struct {
	g.Meta `path:"/admin/auth/refresh" method:"post" tags:"认证" summary:"刷新 Token"`
}

// RefreshTokenRes 刷新 Token 响应
type RefreshTokenRes struct {
	Data   string `json:"data"`
	Status int    `json:"status"`
}

// LogoutReq 退出登录请求
type LogoutReq struct {
	g.Meta `path:"/admin/auth/logout" method:"post" tags:"认证" summary:"退出登录"`
}

// LogoutRes 退出登录响应
type LogoutRes struct{}

// GetAccessCodesReq 获取权限码请求
type GetAccessCodesReq struct {
	g.Meta `path:"/admin/auth/codes" method:"get" tags:"认证" summary:"获取权限码"`
}

// GetAccessCodesRes 获取权限码响应
type GetAccessCodesRes struct {
	Codes []string `json:"codes"`
}
```

- [ ] **Step 2: 创建 Auth Service**

创建 `apps/server/internal/service/auth.go`：

```go
package service

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"golang.org/x/crypto/bcrypt"

	v1 "vogo/api/admin/v1"
	"vogo/internal/consts"
	"vogo/utility"
)

type sAuth struct{}

var authService = &sAuth{}

func Auth() *sAuth {
	return authService
}

// Login 用户登录
func (s *sAuth) Login(ctx context.Context, req *v1.LoginReq) (res *v1.LoginRes, err error) {
	// 查询用户
	var user struct {
		Id       int64  `json:"id"`
		Username string `json:"username"`
		Password string `json:"password"`
		RealName string `json:"real_name"`
		Avatar   string `json:"avatar"`
		Status   int    `json:"status"`
		TenantId string `json:"tenant_id"`
	}

	err = g.DB().Ctx(ctx).Raw(
		"SELECT id, username, password, real_name, avatar, status, tenant_id FROM shared.admin_user WHERE username = ? AND deleted_at IS NULL",
		req.Username,
	).Scan(&user)
	if err != nil || user.Id == 0 {
		return nil, gerror.NewCode(gcode.New(consts.CodeUserNotFound, "", nil), "用户名或密码错误")
	}

	if user.Status != consts.StatusEnabled {
		return nil, gerror.NewCode(gcode.New(consts.CodeUserNotFound, "", nil), "用户已被禁用")
	}

	// 验证密码
	if err = bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.Password)); err != nil {
		return nil, gerror.NewCode(gcode.New(consts.CodePasswordWrong, "", nil), "用户名或密码错误")
	}

	// 生成 Token（暂时 roleIds 为空，第二期完善）
	roleIds := []int64{}
	accessToken, err := utility.GenerateAccessToken(ctx, user.Id, user.TenantId, user.Username, roleIds)
	if err != nil {
		return nil, gerror.NewCode(gcode.New(consts.CodeError, "", nil), "生成 Token 失败")
	}

	// 暂时使用硬编码角色，第二期从数据库查询
	roles := []string{"admin"}

	res = &v1.LoginRes{
		UserId:      user.Id,
		Username:    user.Username,
		RealName:    user.RealName,
		Avatar:      user.Avatar,
		Roles:       roles,
		AccessToken: accessToken,
	}

	return
}

// RefreshToken 刷新 Token
func (s *sAuth) RefreshToken(ctx context.Context, refreshTokenStr string) (newAccessToken string, err error) {
	if refreshTokenStr == "" {
		return "", gerror.NewCode(gcode.New(consts.CodeNotLoggedIn, "", nil), "未登录")
	}

	claims, err := utility.ParseRefreshToken(ctx, refreshTokenStr)
	if err != nil {
		return "", gerror.NewCode(gcode.New(consts.CodeTokenExpired, "", nil), "RefreshToken 已过期")
	}

	// 从 claims 中提取用户信息
	userId := claims.Subject
	tenantId := ""
	if len(claims.Audience) > 0 {
		tenantId = claims.Audience[0]
	}

	// 查询用户最新信息
	var user struct {
		Id       int64  `json:"id"`
		Username string `json:"username"`
		Status   int    `json:"status"`
	}

	err = g.DB().Ctx(ctx).Raw(
		"SELECT id, username, status FROM shared.admin_user WHERE id = ? AND deleted_at IS NULL",
		userId,
	).Scan(&user)
	if err != nil || user.Id == 0 {
		return "", gerror.NewCode(gcode.New(consts.CodeUserNotFound, "", nil), "用户不存在")
	}

	if user.Status != consts.StatusEnabled {
		return "", gerror.NewCode(gcode.New(consts.CodeUserNotFound, "", nil), "用户已被禁用")
	}

	roleIds := []int64{}
	newAccessToken, err = utility.GenerateAccessToken(ctx, user.Id, tenantId, user.Username, roleIds)
	return
}

// GetAccessCodes 获取权限码
func (s *sAuth) GetAccessCodes(ctx context.Context) ([]string, error) {
	// 暂时返回硬编码权限码，第二期从 Casbin 查询
	return []string{"AC_100100", "AC_100110", "AC_100120", "AC_100010"}, nil
}

// HashPassword 对密码进行 bcrypt 哈希
func (s *sAuth) HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}
```

- [ ] **Step 3: 创建 Auth Controller**

创建 `apps/server/internal/controller/admin/auth.go`：

```go
package admin

import (
	"context"

	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/admin/v1"
	"vogo/internal/service"
	"vogo/utility"
)

var Auth = cAuth{}

type cAuth struct{}

// Login 用户登录
func (c *cAuth) Login(ctx context.Context, req *v1.LoginReq) (res *v1.LoginRes, err error) {
	res, err = service.Auth().Login(ctx, req)
	if err != nil {
		return
	}

	// 生成 RefreshToken 并设置到 Cookie
	r := ghttp.RequestFromCtx(ctx)
	refreshToken, err := utility.GenerateRefreshToken(ctx, res.UserId, "default")
	if err != nil {
		return nil, err
	}

	r.Cookie.SetHttpCookie(&http.Cookie{
		Name:     "jwt",
		Value:    refreshToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteNoneMode,
		MaxAge:   604800, // 7 天
	})

	return
}

// RefreshToken 刷新 Token
func (c *cAuth) RefreshToken(ctx context.Context, req *v1.RefreshTokenReq) (res *v1.RefreshTokenRes, err error) {
	r := ghttp.RequestFromCtx(ctx)
	refreshTokenStr := r.Cookie.Get("jwt").String()

	newAccessToken, err := service.Auth().RefreshToken(ctx, refreshTokenStr)
	if err != nil {
		return nil, err
	}

	return &v1.RefreshTokenRes{
		Data:   newAccessToken,
		Status: 0,
	}, nil
}

// Logout 退出登录
func (c *cAuth) Logout(ctx context.Context, req *v1.LogoutReq) (res *v1.LogoutRes, err error) {
	r := ghttp.RequestFromCtx(ctx)
	// 清除 RefreshToken Cookie
	r.Cookie.SetHttpCookie(&http.Cookie{
		Name:     "jwt",
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteNoneMode,
		MaxAge:   -1,
	})
	return &v1.LogoutRes{}, nil
}

// GetAccessCodes 获取权限码
func (c *cAuth) GetAccessCodes(ctx context.Context, req *v1.GetAccessCodesReq) (res *v1.GetAccessCodesRes, err error) {
	codes, err := service.Auth().GetAccessCodes(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.GetAccessCodesRes{Codes: codes}, nil
}
```

- [ ] **Step 4: 确认编译通过**

```bash
cd /Users/user/Documents/code/GolandProjects/vogo/apps/server
go build ./...
```

- [ ] **Step 5: 提交**

```bash
git add apps/server/api/ apps/server/internal/controller/ apps/server/internal/service/
git commit -m "feat: 添加认证模块（登录/刷新/退出/权限码）"
```

---

### Task 10: User Info API

**Files:**

- Create: `apps/server/api/admin/v1/user.go`
- Create: `apps/server/internal/controller/admin/user.go`
- Create: `apps/server/internal/service/user.go`

- [ ] **Step 1: 创建 User API 定义**

创建 `apps/server/api/admin/v1/user.go`：

```go
package v1

import "github.com/gogf/gf/v2/frame/g"

// GetUserInfoReq 获取用户信息请求
type GetUserInfoReq struct {
	g.Meta `path:"/admin/user/info" method:"get" tags:"用户" summary:"获取当前用户信息"`
}

// GetUserInfoRes 用户信息响应
type GetUserInfoRes struct {
	UserId   int64    `json:"userId"`
	Username string   `json:"username"`
	RealName string   `json:"realName"`
	Avatar   string   `json:"avatar"`
	Roles    []string `json:"roles"`
	HomePath string   `json:"homePath"`
	Desc     string   `json:"desc"`
}
```

- [ ] **Step 2: 创建 User Service**

创建 `apps/server/internal/service/user.go`：

```go
package service

import (
	"context"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	v1 "vogo/api/admin/v1"
	"vogo/internal/consts"
)

type sUser struct{}

var userService = &sUser{}

func User() *sUser {
	return userService
}

// GetUserInfo 获取当前用户信息
func (s *sUser) GetUserInfo(ctx context.Context, userId int64) (res *v1.GetUserInfoRes, err error) {
	var user struct {
		Id       int64  `json:"id"`
		Username string `json:"username"`
		RealName string `json:"real_name"`
		Avatar   string `json:"avatar"`
	}

	err = g.DB().Ctx(ctx).Raw(
		"SELECT id, username, real_name, avatar FROM shared.admin_user WHERE id = ? AND deleted_at IS NULL",
		userId,
	).Scan(&user)
	if err != nil || user.Id == 0 {
		return nil, gerror.NewCode(gcode.New(consts.CodeUserNotFound, "", nil), "用户不存在")
	}

	// 暂时硬编码角色，第二期完善
	roles := []string{"admin"}

	return &v1.GetUserInfoRes{
		UserId:   user.Id,
		Username: user.Username,
		RealName: user.RealName,
		Avatar:   user.Avatar,
		Roles:    roles,
		HomePath: "/dashboard/analytics",
		Desc:     "",
	}, nil
}
```

- [ ] **Step 3: 创建 User Controller**

创建 `apps/server/internal/controller/admin/user.go`：

```go
package admin

import (
	"context"

	v1 "vogo/api/admin/v1"
	"vogo/internal/consts"
	"vogo/internal/service"

	"github.com/gogf/gf/v2/frame/g"
)

var User = cUser{}

type cUser struct{}

// GetUserInfo 获取当前用户信息
func (c *cUser) GetUserInfo(ctx context.Context, req *v1.GetUserInfoReq) (res *v1.GetUserInfoRes, err error) {
	userId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyUserId).Int64()
	return service.User().GetUserInfo(ctx, userId)
}
```

- [ ] **Step 4: 提交**

```bash
git add apps/server/api/admin/v1/user.go apps/server/internal/controller/admin/user.go apps/server/internal/service/user.go
git commit -m "feat: 添加用户信息查询接口"
```

---

### Task 11: Menu API（临时）

**Files:**

- Create: `apps/server/api/admin/v1/menu.go`
- Create: `apps/server/internal/controller/admin/menu.go`

- [ ] **Step 1: 创建 Menu API 定义和 Controller**

创建 `apps/server/api/admin/v1/menu.go`：

```go
package v1

import "github.com/gogf/gf/v2/frame/g"

// GetAllMenusReq 获取所有菜单请求
type GetAllMenusReq struct {
	g.Meta `path:"/admin/menu/all" method:"get" tags:"菜单" summary:"获取用户菜单树"`
}

// GetAllMenusRes 菜单列表响应（第二期完善，暂时返回空数组）
type GetAllMenusRes struct {
	Menus []interface{} `json:"menus"`
}
```

创建 `apps/server/internal/controller/admin/menu.go`：

```go
package admin

import (
	"context"

	v1 "vogo/api/admin/v1"
)

var Menu = cMenu{}

type cMenu struct{}

// GetAllMenus 获取用户菜单树（第二期完善）
func (c *cMenu) GetAllMenus(ctx context.Context, req *v1.GetAllMenusReq) (res *v1.GetAllMenusRes, err error) {
	// 暂时返回空数组，第二期从数据库查询
	return &v1.GetAllMenusRes{Menus: []interface{}{}}, nil
}
```

- [ ] **Step 2: 提交**

```bash
git add apps/server/api/admin/v1/menu.go apps/server/internal/controller/admin/menu.go
git commit -m "feat: 添加菜单接口（临时空实现，第二期完善）"
```

---

### Task 12: 路由注册 + 启动入口

**Files:**

- Modify: `apps/server/internal/cmd/cmd.go`
- Modify: `apps/server/main.go`

- [ ] **Step 1: 编写路由注册**

重写 `apps/server/internal/cmd/cmd.go`：

```go
package cmd

import (
	"context"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gcmd"

	admin "vogo/internal/controller/admin"
	"vogo/internal/middleware"
)

var (
	Main = gcmd.Command{
		Name:  "main",
		Usage: "main",
		Brief: "Vogo 后台管理系统",
		Func: func(ctx context.Context, parser *gcmd.Parser) (err error) {
			s := g.Server()

			// 全局中间件
			s.Use(middleware.CORS)
			s.Use(middleware.ResponseHandler)

			// 公共路由（无需认证）
			s.Group("/common", func(group *ghttp.RouterGroup) {
				group.GET("/health", func(r *ghttp.Request) {
					r.Response.WriteJson(g.Map{"status": "ok"})
				})
			})

			// 后台管理路由
			s.Group("/admin", func(group *ghttp.RouterGroup) {
				// 认证相关路由（无需登录）
				group.Group("/auth", func(group *ghttp.RouterGroup) {
					group.Bind(admin.Auth.Login)
					group.Bind(admin.Auth.RefreshToken)
				})

				// 需要登录的路由
				group.Group("/", func(group *ghttp.RouterGroup) {
					group.Middleware(middleware.AdminAuth)
					group.Middleware(middleware.TenantResolver)

					// 认证（需登录）
					group.Group("/auth", func(group *ghttp.RouterGroup) {
						group.Bind(admin.Auth.Logout)
						group.Bind(admin.Auth.GetAccessCodes)
					})

					// 用户
					group.Bind(admin.User.GetUserInfo)

					// 菜单
					group.Bind(admin.Menu.GetAllMenus)
				})
			})

			s.Run()
			return nil
		},
	}
)
```

- [ ] **Step 2: 确保 main.go 正确引入 pgsql 驱动**

修改 `apps/server/main.go`：

```go
package main

import (
	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	_ "github.com/gogf/gf/contrib/nosql/redis/v2"

	"github.com/gogf/gf/v2/os/gctx"

	"vogo/internal/cmd"
)

func main() {
	cmd.Main.Run(gctx.GetInitCtx())
}
```

- [ ] **Step 3: 编译并测试启动**

```bash
cd /Users/user/Documents/code/GolandProjects/vogo/apps/server
go build -o server .
# 测试健康检查
./server &
sleep 2
curl http://127.0.0.1:8000/common/health
kill %1
```

预期输出：`{"status":"ok"}`

- [ ] **Step 4: 提交**

```bash
git add apps/server/internal/cmd/ apps/server/main.go
git commit -m "feat: 完成路由注册和启动入口（认证+用户+菜单）"
```

---

## Chunk 3: 代码生成器 CLI

### Task 13: vogo-gen CLI 骨架

**Files:**

- Create: `apps/server/hack/cli/main.go`
- Create: `apps/server/hack/cli/cmd/root.go`
- Create: `apps/server/hack/cli/cmd/gen_all.go`
- Create: `apps/server/hack/cli/parser/table_parser.go`

- [ ] **Step 1: 创建 CLI 入口**

创建 `apps/server/hack/cli/main.go`：

```go
package main

import (
	"os"

	"vogo/hack/cli/cmd"
)

func main() {
	if err := cmd.Execute(); err != nil {
		os.Exit(1)
	}
}
```

创建 `apps/server/hack/cli/cmd/root.go`：

```go
package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "vogo-gen",
	Short: "Vogo 代码生成器",
}

var genCmd = &cobra.Command{
	Use:   "gen",
	Short: "生成代码",
}

func init() {
	rootCmd.AddCommand(genCmd)
}

func Execute() error {
	return rootCmd.Execute()
}
```

> 注：需要 `go get github.com/spf13/cobra`

- [ ] **Step 2: 创建表解析器**

创建 `apps/server/hack/cli/parser/table_parser.go`：

```go
package parser

import (
	"database/sql"
	"fmt"
	"strings"

	_ "github.com/lib/pq"
)

// Column 数据库列信息
type Column struct {
	Name       string // 列名
	Type       string // 数据库类型（如 varchar, bigint）
	GoType     string // Go 类型
	TsType     string // TypeScript 类型
	Comment    string // 列注释
	IsNullable bool   // 是否可为空
	IsPrimary  bool   // 是否主键
	Default    string // 默认值
}

// TableInfo 表信息
type TableInfo struct {
	Name    string   // 表名（如 admin_user）
	Comment string   // 表注释
	Columns []Column // 列列表
}

// ParseTable 解析数据库表结构
func ParseTable(dsn, schema, tableName string) (*TableInfo, error) {
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, fmt.Errorf("连接数据库失败: %w", err)
	}
	defer db.Close()

	info := &TableInfo{Name: tableName}

	// 获取表注释
	err = db.QueryRow(
		"SELECT COALESCE(obj_description(c.oid), '') FROM pg_class c JOIN pg_namespace n ON c.relnamespace = n.oid WHERE c.relname = $1 AND n.nspname = $2",
		tableName, schema,
	).Scan(&info.Comment)
	if err != nil {
		info.Comment = tableName
	}

	// 获取列信息
	rows, err := db.Query(`
		SELECT
			c.column_name,
			c.data_type,
			COALESCE(c.column_default, ''),
			c.is_nullable = 'YES',
			COALESCE(pgd.description, ''),
			COALESCE(tc.constraint_type = 'PRIMARY KEY', false)
		FROM information_schema.columns c
		LEFT JOIN pg_catalog.pg_statio_all_tables st ON st.schemaname = c.table_schema AND st.relname = c.table_name
		LEFT JOIN pg_catalog.pg_description pgd ON pgd.objoid = st.relid AND pgd.objsubid = c.ordinal_position
		LEFT JOIN information_schema.key_column_usage kcu ON kcu.table_schema = c.table_schema AND kcu.table_name = c.table_name AND kcu.column_name = c.column_name
		LEFT JOIN information_schema.table_constraints tc ON tc.table_schema = kcu.table_schema AND tc.table_name = kcu.table_name AND tc.constraint_name = kcu.constraint_name AND tc.constraint_type = 'PRIMARY KEY'
		WHERE c.table_schema = $1 AND c.table_name = $2
		ORDER BY c.ordinal_position
	`, schema, tableName)
	if err != nil {
		return nil, fmt.Errorf("查询列信息失败: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var col Column
		err = rows.Scan(&col.Name, &col.Type, &col.Default, &col.IsNullable, &col.Comment, &col.IsPrimary)
		if err != nil {
			return nil, err
		}
		col.GoType = pgTypeToGoType(col.Type)
		col.TsType = pgTypeToTsType(col.Type)
		info.Columns = append(info.Columns, col)
	}

	return info, nil
}

// pgTypeToGoType PostgreSQL 类型转 Go 类型
func pgTypeToGoType(pgType string) string {
	switch strings.ToLower(pgType) {
	case "bigint", "integer", "int", "int4", "int8":
		return "int64"
	case "smallint", "int2":
		return "int"
	case "boolean", "bool":
		return "bool"
	case "character varying", "varchar", "text", "char", "character":
		return "string"
	case "timestamp with time zone", "timestamptz":
		return "*gtime.Time"
	case "timestamp without time zone", "timestamp":
		return "*gtime.Time"
	case "date":
		return "*gtime.Time"
	case "numeric", "decimal", "real", "double precision", "float4", "float8":
		return "float64"
	case "jsonb", "json":
		return "*gjson.Json"
	default:
		return "string"
	}
}

// pgTypeToTsType PostgreSQL 类型转 TypeScript 类型
func pgTypeToTsType(pgType string) string {
	switch strings.ToLower(pgType) {
	case "bigint", "integer", "int", "int4", "int8", "smallint", "int2",
		"numeric", "decimal", "real", "double precision", "float4", "float8":
		return "number"
	case "boolean", "bool":
		return "boolean"
	case "jsonb", "json":
		return "Record<string, any>"
	default:
		return "string"
	}
}
```

- [ ] **Step 3: 安装依赖并确认编译**

```bash
cd /Users/user/Documents/code/GolandProjects/vogo/apps/server
go get github.com/spf13/cobra
go get github.com/lib/pq
go build ./hack/cli/...
```

- [ ] **Step 4: 提交**

```bash
git add apps/server/hack/cli/
git commit -m "feat: 创建 vogo-gen CLI 骨架和表解析器"
```

---

### Task 14: API + Service 代码生成器

**Files:**

- Create: `apps/server/hack/cli/cmd/gen_api.go`
- Create: `apps/server/hack/cli/cmd/gen_service.go`
- Create: `apps/server/hack/cli/generator/generator.go`
- Create: `apps/server/hack/cli/tpl/go/api.tpl`
- Create: `apps/server/hack/cli/tpl/go/service.tpl`

- [ ] **Step 1: 创建通用生成器工具**

创建 `apps/server/hack/cli/generator/generator.go`：

```go
package generator

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/template"
	"unicode"

	"vogo/hack/cli/parser"
)

// Config 生成器配置
type Config struct {
	Table      string          // 表名（如 admin_user）
	Module     string          // 模块名（如 admin）
	Comment    string          // 中文注释（如 用户管理）
	Schema     string          // schema 名
	TableInfo  *parser.TableInfo
}

// TplData 模板数据
type TplData struct {
	Config
	EntityName   string           // PascalCase 实体名（如 AdminUser）
	VarName      string           // camelCase 变量名（如 adminUser）
	ModulePath   string           // 模块路径（如 admin）
	ShortTable   string           // 去掉模块前缀的表名（如 user）
	Columns      []parser.Column  // 所有列
	BizColumns   []parser.Column  // 业务列（排除通用字段）
}

// 通用字段列表
var commonFields = map[string]bool{
	"id": true, "tenant_id": true, "status": true, "sort": true,
	"remark": true, "created_by": true, "updated_by": true, "deleted_by": true,
	"created_at": true, "updated_at": true, "deleted_at": true,
}

// 树形字段列表
var treeFields = map[string]bool{
	"pid": true, "level": true, "tree_path": true,
}

// BuildTplData 构建模板数据
func BuildTplData(cfg Config) TplData {
	entityName := SnakeToPascal(cfg.Table)
	shortTable := cfg.Table
	if strings.HasPrefix(cfg.Table, cfg.Module+"_") {
		shortTable = strings.TrimPrefix(cfg.Table, cfg.Module+"_")
	}

	var bizColumns []parser.Column
	if cfg.TableInfo != nil {
		for _, col := range cfg.TableInfo.Columns {
			if !commonFields[col.Name] && !treeFields[col.Name] {
				bizColumns = append(bizColumns, col)
			}
		}
	}

	return TplData{
		Config:     cfg,
		EntityName: entityName,
		VarName:    PascalToCamel(entityName),
		ModulePath: cfg.Module,
		ShortTable: shortTable,
		Columns:    cfg.TableInfo.Columns,
		BizColumns: bizColumns,
	}
}

// RenderTemplate 渲染模板到文件
func RenderTemplate(tplPath, outputPath string, data interface{}) error {
	// 读取模板
	tplContent, err := os.ReadFile(tplPath)
	if err != nil {
		return fmt.Errorf("读取模板失败 %s: %w", tplPath, err)
	}

	funcMap := template.FuncMap{
		"toPascal":  SnakeToPascal,
		"toCamel":   func(s string) string { return PascalToCamel(SnakeToPascal(s)) },
		"toSnake":   func(s string) string { return s },
		"trimPrefix": strings.TrimPrefix,
		"title":     strings.Title,
		"lower":     strings.ToLower,
		"upper":     strings.ToUpper,
	}

	tmpl, err := template.New(filepath.Base(tplPath)).Funcs(funcMap).Parse(string(tplContent))
	if err != nil {
		return fmt.Errorf("解析模板失败: %w", err)
	}

	var buf bytes.Buffer
	if err = tmpl.Execute(&buf, data); err != nil {
		return fmt.Errorf("渲染模板失败: %w", err)
	}

	// 确保输出目录存在
	if err = os.MkdirAll(filepath.Dir(outputPath), 0755); err != nil {
		return err
	}

	return os.WriteFile(outputPath, buf.Bytes(), 0644)
}

// SnakeToPascal 蛇形转大驼峰（admin_user -> AdminUser）
func SnakeToPascal(s string) string {
	parts := strings.Split(s, "_")
	for i, part := range parts {
		if len(part) > 0 {
			runes := []rune(part)
			runes[0] = unicode.ToUpper(runes[0])
			parts[i] = string(runes)
		}
	}
	return strings.Join(parts, "")
}

// PascalToCamel 大驼峰转小驼峰（AdminUser -> adminUser）
func PascalToCamel(s string) string {
	if len(s) == 0 {
		return s
	}
	runes := []rune(s)
	runes[0] = unicode.ToLower(runes[0])
	return string(runes)
}
```

- [ ] **Step 2: 创建 API 模板**

创建 `apps/server/hack/cli/tpl/go/api.tpl`：

```
package v1

import "github.com/gogf/gf/v2/frame/g"

// {{.EntityName}}ListReq {{.Comment}}列表请求
type {{.EntityName}}ListReq struct {
	g.Meta   `+"`"+`path:"/admin/{{.ModulePath}}/{{.ShortTable}}/list" method:"get" tags:"{{.Comment}}" summary:"{{.Comment}}列表"`+"`"+`
	Page     int    `+"`"+`json:"page" d:"1" v:"min:1"`+"`"+`
	PageSize int    `+"`"+`json:"pageSize" d:"10" v:"min:1|max:100"`+"`"+`
	Status   int    `+"`"+`json:"status"`+"`"+`
}

// {{.EntityName}}ListRes {{.Comment}}列表响应
type {{.EntityName}}ListRes struct {
	Items []{{.EntityName}}Item `+"`"+`json:"items"`+"`"+`
	Total int                   `+"`"+`json:"total"`+"`"+`
}

// {{.EntityName}}Item {{.Comment}}列表项
type {{.EntityName}}Item struct {
{{- range .Columns}}
	{{toPascal .Name}} {{.GoType}} `+"`"+`json:"{{toCamel .Name}}"`+"`"+` // {{.Comment}}
{{- end}}
}

// {{.EntityName}}ViewReq {{.Comment}}详情请求
type {{.EntityName}}ViewReq struct {
	g.Meta `+"`"+`path:"/admin/{{.ModulePath}}/{{.ShortTable}}/view" method:"get" tags:"{{.Comment}}" summary:"{{.Comment}}详情"`+"`"+`
	Id     int64 `+"`"+`json:"id" v:"required"`+"`"+`
}

// {{.EntityName}}ViewRes {{.Comment}}详情响应
type {{.EntityName}}ViewRes struct {
	{{.EntityName}}Item
}

// {{.EntityName}}EditReq {{.Comment}}新增/编辑请求
type {{.EntityName}}EditReq struct {
	g.Meta `+"`"+`path:"/admin/{{.ModulePath}}/{{.ShortTable}}/edit" method:"post" tags:"{{.Comment}}" summary:"{{.Comment}}新增/编辑"`+"`"+`
	Id     int64 `+"`"+`json:"id"`+"`"+`
{{- range .BizColumns}}
	{{toPascal .Name}} {{.GoType}} `+"`"+`json:"{{toCamel .Name}}"`+"`"+` // {{.Comment}}
{{- end}}
	Status int    `+"`"+`json:"status"`+"`"+`
	Remark string `+"`"+`json:"remark"`+"`"+`
}

// {{.EntityName}}EditRes {{.Comment}}新增/编辑响应
type {{.EntityName}}EditRes struct{}

// {{.EntityName}}DeleteReq {{.Comment}}删除请求
type {{.EntityName}}DeleteReq struct {
	g.Meta `+"`"+`path:"/admin/{{.ModulePath}}/{{.ShortTable}}/delete" method:"post" tags:"{{.Comment}}" summary:"{{.Comment}}删除"`+"`"+`
	Ids    []int64 `+"`"+`json:"ids" v:"required"`+"`"+`
}

// {{.EntityName}}DeleteRes {{.Comment}}删除响应
type {{.EntityName}}DeleteRes struct{}

// {{.EntityName}}StatusReq {{.Comment}}状态变更请求
type {{.EntityName}}StatusReq struct {
	g.Meta `+"`"+`path:"/admin/{{.ModulePath}}/{{.ShortTable}}/status" method:"post" tags:"{{.Comment}}" summary:"{{.Comment}}状态变更"`+"`"+`
	Id     int64 `+"`"+`json:"id" v:"required"`+"`"+`
	Status int   `+"`"+`json:"status" v:"required|in:1,2"`+"`"+`
}

// {{.EntityName}}StatusRes {{.Comment}}状态变更响应
type {{.EntityName}}StatusRes struct{}
```

- [ ] **Step 3: 创建 Service 模板**

创建 `apps/server/hack/cli/tpl/go/service.tpl`：

```
package service

import (
	"context"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	v1 "vogo/api/admin/v1"
	"vogo/internal/consts"
	"vogo/utility"
)

type s{{.EntityName}} struct{}

var {{.VarName}}Service = &s{{.EntityName}}{}

func {{.EntityName}}() *s{{.EntityName}} {
	return {{.VarName}}Service
}

// List {{.Comment}}列表
func (s *s{{.EntityName}}) List(ctx context.Context, req *v1.{{.EntityName}}ListReq) (res *v1.{{.EntityName}}ListRes, err error) {
	res = &v1.{{.EntityName}}ListRes{}

	query := g.DB().Ctx(ctx).Model("{{.Schema}}.{{.Table}}")
	query = query.Where("deleted_at IS NULL")

	if req.Status > 0 {
		query = query.Where("status", req.Status)
	}

	res.Total, err = query.Count()
	if err != nil {
		return nil, err
	}

	err = query.Page(req.Page, req.PageSize).
		OrderDesc("id").
		Scan(&res.Items)
	return
}

// View {{.Comment}}详情
func (s *s{{.EntityName}}) View(ctx context.Context, id int64) (res *v1.{{.EntityName}}ViewRes, err error) {
	res = &v1.{{.EntityName}}ViewRes{}
	err = g.DB().Ctx(ctx).Model("{{.Schema}}.{{.Table}}").
		Where("id", id).
		Where("deleted_at IS NULL").
		Scan(&res.{{.EntityName}}Item)
	return
}

// Edit {{.Comment}}新增/编辑
func (s *s{{.EntityName}}) Edit(ctx context.Context, req *v1.{{.EntityName}}EditReq) error {
	data := g.Map{
{{- range .BizColumns}}
		"{{.Name}}": req.{{toPascal .Name}},
{{- end}}
		"status": req.Status,
		"remark": req.Remark,
	}

	if req.Id > 0 {
		// 编辑
		_, err := g.DB().Ctx(ctx).Model("{{.Schema}}.{{.Table}}").
			Where("id", req.Id).
			Data(data).
			Update()
		return err
	}

	// 新增
	data["id"] = utility.GenID()
	data["tenant_id"] = g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()
	_, err := g.DB().Ctx(ctx).Model("{{.Schema}}.{{.Table}}").Data(data).Insert()
	return err
}

// Delete {{.Comment}}删除
func (s *s{{.EntityName}}) Delete(ctx context.Context, ids []int64) error {
	_, err := g.DB().Ctx(ctx).Model("{{.Schema}}.{{.Table}}").
		WhereIn("id", ids).
		Data(g.Map{
			"deleted_at": gtime.Now(),
			"deleted_by": g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyUserId).Int64(),
		}).
		Update()
	return err
}

// SetStatus {{.Comment}}状态变更
func (s *s{{.EntityName}}) SetStatus(ctx context.Context, id int64, status int) error {
	_, err := g.DB().Ctx(ctx).Model("{{.Schema}}.{{.Table}}").
		Where("id", id).
		Data(g.Map{"status": status}).
		Update()
	return err
}
```

- [ ] **Step 4: 创建 gen api 和 gen service 命令**

创建 `apps/server/hack/cli/cmd/gen_api.go`：

```go
package cmd

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"vogo/hack/cli/generator"
	"vogo/hack/cli/parser"
)

var (
	flagTable   string
	flagModule  string
	flagComment string
	flagSchema  string
	flagDsn     string
)

func init() {
	// 公共 flags
	genCmd.PersistentFlags().StringVar(&flagTable, "table", "", "表名")
	genCmd.PersistentFlags().StringVar(&flagModule, "module", "", "模块名")
	genCmd.PersistentFlags().StringVar(&flagComment, "comment", "", "中文注释")
	genCmd.PersistentFlags().StringVar(&flagSchema, "schema", "shared", "schema 名")
	genCmd.PersistentFlags().StringVar(&flagDsn, "dsn", "host=127.0.0.1 port=5432 user=vogo password=vogo_password dbname=vogo sslmode=disable", "数据库连接")

	genCmd.AddCommand(genApiCmd)
	genCmd.AddCommand(genServiceCmd)
	genCmd.AddCommand(genAllCmd)
}

var genApiCmd = &cobra.Command{
	Use:   "api",
	Short: "生成 API 定义",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runGenApi()
	},
}

func runGenApi() error {
	tableInfo, err := parser.ParseTable(flagDsn, flagSchema, flagTable)
	if err != nil {
		return err
	}

	cfg := generator.Config{
		Table:     flagTable,
		Module:    flagModule,
		Comment:   flagComment,
		Schema:    flagSchema,
		TableInfo: tableInfo,
	}

	data := generator.BuildTplData(cfg)
	outputPath := filepath.Join("api", "admin", "v1", flagTable+".go")
	tplPath := filepath.Join("hack", "cli", "tpl", "go", "api.tpl")

	fmt.Printf("生成 API: %s\n", outputPath)
	return generator.RenderTemplate(tplPath, outputPath, data)
}

var genServiceCmd = &cobra.Command{
	Use:   "service",
	Short: "生成 Service",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runGenService()
	},
}

func runGenService() error {
	tableInfo, err := parser.ParseTable(flagDsn, flagSchema, flagTable)
	if err != nil {
		return err
	}

	cfg := generator.Config{
		Table:     flagTable,
		Module:    flagModule,
		Comment:   flagComment,
		Schema:    flagSchema,
		TableInfo: tableInfo,
	}

	data := generator.BuildTplData(cfg)
	outputPath := filepath.Join("internal", "service", flagTable+".go")
	tplPath := filepath.Join("hack", "cli", "tpl", "go", "service.tpl")

	fmt.Printf("生成 Service: %s\n", outputPath)
	return generator.RenderTemplate(tplPath, outputPath, data)
}
```

- [ ] **Step 5: 创建 gen all 命令**

创建 `apps/server/hack/cli/cmd/gen_all.go`：

```go
package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

var genAllCmd = &cobra.Command{
	Use:   "all",
	Short: "一键生成所有代码",
	RunE: func(cmd *cobra.Command, args []string) error {
		fmt.Println("=== 开始生成代码 ===")
		fmt.Printf("表: %s, 模块: %s, 注释: %s, Schema: %s\n", flagTable, flagModule, flagComment, flagSchema)

		// 1. 生成 API
		fmt.Println("\n--- 生成 API ---")
		if err := runGenApi(); err != nil {
			return fmt.Errorf("生成 API 失败: %w", err)
		}

		// 2. 生成 Service
		fmt.Println("\n--- 生成 Service ---")
		if err := runGenService(); err != nil {
			return fmt.Errorf("生成 Service 失败: %w", err)
		}

		// 3. 生成前端代码
		fmt.Println("\n--- 生成前端代码 ---")
		if err := runGenFrontend(); err != nil {
			return fmt.Errorf("生成前端代码失败: %w", err)
		}

		// 4. 生成 SQL
		fmt.Println("\n--- 生成 SQL ---")
		if err := runGenSql(); err != nil {
			return fmt.Errorf("生成 SQL 失败: %w", err)
		}

		fmt.Println("\n=== 代码生成完成 ===")
		fmt.Println("后续步骤:")
		fmt.Println("  1. cd apps/server && gf gen dao  # 生成 DAO")
		fmt.Println("  2. 将路由注册到 internal/cmd/cmd.go")
		fmt.Println("  3. 根据业务需求修改生成的 Service 代码")
		return nil
	},
}
```

- [ ] **Step 6: 确认编译通过**

```bash
cd /Users/user/Documents/code/GolandProjects/vogo/apps/server
go build ./hack/cli/...
```

- [ ] **Step 7: 提交**

```bash
git add apps/server/hack/cli/
git commit -m "feat: 添加 vogo-gen API 和 Service 代码生成器"
```

---

### Task 15: 前端代码生成器

**Files:**

- Create: `apps/server/hack/cli/cmd/gen_frontend.go`
- Create: `apps/server/hack/cli/tpl/frontend/antd/api.ts.tpl`
- Create: `apps/server/hack/cli/tpl/frontend/antd/index.vue.tpl`
- Create: `apps/server/hack/cli/tpl/frontend/antd/edit.vue.tpl`
- Create: `apps/server/hack/cli/tpl/frontend/ele/api.ts.tpl`
- Create: `apps/server/hack/cli/tpl/frontend/ele/index.vue.tpl`
- Create: `apps/server/hack/cli/tpl/frontend/ele/edit.vue.tpl`
- Create: `apps/server/hack/cli/tpl/frontend/naive/api.ts.tpl`
- Create: `apps/server/hack/cli/tpl/frontend/naive/index.vue.tpl`
- Create: `apps/server/hack/cli/tpl/frontend/naive/edit.vue.tpl`
- Create: `apps/server/hack/cli/tpl/frontend/tdesign/api.ts.tpl`
- Create: `apps/server/hack/cli/tpl/frontend/tdesign/index.vue.tpl`
- Create: `apps/server/hack/cli/tpl/frontend/tdesign/edit.vue.tpl`

- [ ] **Step 1: 创建前端生成命令**

创建 `apps/server/hack/cli/cmd/gen_frontend.go`：

```go
package cmd

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"vogo/hack/cli/generator"
	"vogo/hack/cli/parser"
)

var variants = []string{"antd", "ele", "naive", "tdesign"}

func init() {
	genCmd.AddCommand(genFrontendCmd)
}

var genFrontendCmd = &cobra.Command{
	Use:   "frontend",
	Short: "生成前端代码（4 个 UI 变体）",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runGenFrontend()
	},
}

func runGenFrontend() error {
	tableInfo, err := parser.ParseTable(flagDsn, flagSchema, flagTable)
	if err != nil {
		return err
	}

	cfg := generator.Config{
		Table:     flagTable,
		Module:    flagModule,
		Comment:   flagComment,
		Schema:    flagSchema,
		TableInfo: tableInfo,
	}

	data := generator.BuildTplData(cfg)
	tplBase := filepath.Join("hack", "cli", "tpl", "frontend")

	for _, variant := range variants {
		appDir := fmt.Sprintf("../../apps/web-%s/src", variant)
		if variant == "antd" {
			appDir = "../../apps/web-antd/src"
		}

		templates := []struct {
			tpl    string
			output string
		}{
			{
				tpl:    filepath.Join(tplBase, variant, "api.ts.tpl"),
				output: filepath.Join(appDir, "api", flagModule, data.ShortTable+".ts"),
			},
			{
				tpl:    filepath.Join(tplBase, variant, "index.vue.tpl"),
				output: filepath.Join(appDir, "views", flagModule, data.ShortTable, "index.vue"),
			},
			{
				tpl:    filepath.Join(tplBase, variant, "edit.vue.tpl"),
				output: filepath.Join(appDir, "views", flagModule, data.ShortTable, "edit.vue"),
			},
		}

		for _, t := range templates {
			fmt.Printf("生成 [%s]: %s\n", variant, t.output)
			if err := generator.RenderTemplate(t.tpl, t.output, data); err != nil {
				fmt.Printf("  跳过（模板不存在）: %v\n", err)
			}
		}
	}

	return nil
}
```

- [ ] **Step 2: 创建 Antd 前端模板（API）**

创建 `apps/server/hack/cli/tpl/frontend/antd/api.ts.tpl`：

```
import { requestClient } from '#/api/request';

export namespace {{.EntityName}}Api {
  export interface ListParams {
    page?: number;
    pageSize?: number;
    status?: number;
  }

  export interface Item {
{{- range .Columns}}
    {{toCamel .Name}}{{if .IsNullable}}?{{end}}: {{.TsType}};
{{- end}}
  }

  export interface EditParams {
    id?: number;
{{- range .BizColumns}}
    {{toCamel .Name}}?: {{.TsType}};
{{- end}}
    status?: number;
    remark?: string;
  }

  export interface ListResult {
    items: Item[];
    total: number;
  }
}

// {{.Comment}}列表
export async function get{{.EntityName}}ListApi(params: {{.EntityName}}Api.ListParams) {
  return requestClient.get<{{.EntityName}}Api.ListResult>('/admin/{{.ModulePath}}/{{.ShortTable}}/list', { params });
}

// {{.Comment}}详情
export async function get{{.EntityName}}ViewApi(id: number) {
  return requestClient.get<{{.EntityName}}Api.Item>('/admin/{{.ModulePath}}/{{.ShortTable}}/view', { params: { id } });
}

// {{.Comment}}新增/编辑
export async function edit{{.EntityName}}Api(data: {{.EntityName}}Api.EditParams) {
  return requestClient.post('/admin/{{.ModulePath}}/{{.ShortTable}}/edit', data);
}

// {{.Comment}}删除
export async function delete{{.EntityName}}Api(ids: number[]) {
  return requestClient.post('/admin/{{.ModulePath}}/{{.ShortTable}}/delete', { ids });
}

// {{.Comment}}状态变更
export async function set{{.EntityName}}StatusApi(id: number, status: number) {
  return requestClient.post('/admin/{{.ModulePath}}/{{.ShortTable}}/status', { id, status });
}
```

- [ ] **Step 3: 创建 Antd 前端模板（列表页）**

创建 `apps/server/hack/cli/tpl/frontend/antd/index.vue.tpl`：

```
<script lang="ts" setup>
import { ref, onMounted } from 'vue';
import { message, Modal } from 'ant-design-vue';
import {
  get{{.EntityName}}ListApi,
  delete{{.EntityName}}Api,
  set{{.EntityName}}StatusApi,
} from '#/api/{{.ModulePath}}/{{.ShortTable}}';
import type { {{.EntityName}}Api } from '#/api/{{.ModulePath}}/{{.ShortTable}}';
import EditModal from './edit.vue';

defineOptions({ name: '{{.EntityName}}' });

const loading = ref(false);
const dataSource = ref<{{.EntityName}}Api.Item[]>([]);
const total = ref(0);
const queryParams = ref<{{.EntityName}}Api.ListParams>({
  page: 1,
  pageSize: 10,
});
const editModalVisible = ref(false);
const editRecord = ref<{{.EntityName}}Api.Item | null>(null);

// 加载数据
async function loadData() {
  loading.value = true;
  try {
    const res = await get{{.EntityName}}ListApi(queryParams.value);
    dataSource.value = res.items || [];
    total.value = res.total || 0;
  } finally {
    loading.value = false;
  }
}

// 搜索
function handleSearch() {
  queryParams.value.page = 1;
  loadData();
}

// 重置
function handleReset() {
  queryParams.value = { page: 1, pageSize: 10 };
  loadData();
}

// 新增
function handleAdd() {
  editRecord.value = null;
  editModalVisible.value = true;
}

// 编辑
function handleEdit(record: {{.EntityName}}Api.Item) {
  editRecord.value = record;
  editModalVisible.value = true;
}

// 删除
function handleDelete(ids: number[]) {
  Modal.confirm({
    title: '确认删除？',
    content: `即将删除 ${ids.length} 条记录`,
    async onOk() {
      await delete{{.EntityName}}Api(ids);
      message.success('删除成功');
      loadData();
    },
  });
}

// 状态变更
async function handleStatusChange(id: number, status: number) {
  await set{{.EntityName}}StatusApi(id, status);
  message.success('状态变更成功');
  loadData();
}

// 分页变更
function handlePageChange(page: number, pageSize: number) {
  queryParams.value.page = page;
  queryParams.value.pageSize = pageSize;
  loadData();
}

// 编辑成功回调
function handleEditSuccess() {
  editModalVisible.value = false;
  loadData();
}

onMounted(() => {
  loadData();
});
</script>

<template>
  <div class="p-4">
    <!-- 搜索栏 -->
    <a-card class="mb-4">
      <a-form layout="inline">
        <a-form-item label="状态">
          <a-select
            v-model:value="queryParams.status"
            allow-clear
            placeholder="请选择状态"
            style="width: 120px"
          >
            <a-select-option :value="1">启用</a-select-option>
            <a-select-option :value="2">禁用</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item>
          <a-button type="primary" @click="handleSearch">查询</a-button>
          <a-button class="ml-2" @click="handleReset">重置</a-button>
        </a-form-item>
      </a-form>
    </a-card>

    <!-- 工具栏 -->
    <a-card>
      <div class="mb-4">
        <a-button type="primary" @click="handleAdd">新增</a-button>
      </div>

      <!-- 表格 -->
      <a-table
        :columns="columns"
        :data-source="dataSource"
        :loading="loading"
        :pagination="{
          current: queryParams.page,
          pageSize: queryParams.pageSize,
          total,
          showSizeChanger: true,
          onChange: handlePageChange,
        }"
        row-key="id"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'status'">
            <a-switch
              :checked="record.status === 1"
              @change="handleStatusChange(record.id, record.status === 1 ? 2 : 1)"
            />
          </template>
          <template v-if="column.key === 'action'">
            <a-button type="link" size="small" @click="handleEdit(record)">编辑</a-button>
            <a-button type="link" size="small" danger @click="handleDelete([record.id])">删除</a-button>
          </template>
        </template>
      </a-table>
    </a-card>

    <!-- 编辑弹窗 -->
    <EditModal
      v-model:visible="editModalVisible"
      :record="editRecord"
      @success="handleEditSuccess"
    />
  </div>
</template>

<script lang="ts">
const columns = [
{{- range .BizColumns}}
  { title: '{{if .Comment}}{{.Comment}}{{else}}{{toPascal .Name}}{{end}}', dataIndex: '{{toCamel .Name}}', key: '{{toCamel .Name}}' },
{{- end}}
  { title: '状态', dataIndex: 'status', key: 'status' },
  { title: '创建时间', dataIndex: 'createdAt', key: 'createdAt' },
  { title: '操作', key: 'action', width: 150 },
];
</script>
```

- [ ] **Step 4: 创建 Antd 前端模板（编辑弹窗）**

创建 `apps/server/hack/cli/tpl/frontend/antd/edit.vue.tpl`：

```
<script lang="ts" setup>
import { ref, watch } from 'vue';
import { message } from 'ant-design-vue';
import { edit{{.EntityName}}Api } from '#/api/{{.ModulePath}}/{{.ShortTable}}';
import type { {{.EntityName}}Api } from '#/api/{{.ModulePath}}/{{.ShortTable}}';

defineOptions({ name: '{{.EntityName}}Edit' });

const props = defineProps<{
  visible: boolean;
  record: {{.EntityName}}Api.Item | null;
}>();

const emit = defineEmits<{
  'update:visible': [value: boolean];
  success: [];
}>();

const loading = ref(false);
const formData = ref<{{.EntityName}}Api.EditParams>({});

watch(
  () => props.visible,
  (val) => {
    if (val) {
      if (props.record) {
        formData.value = { ...props.record };
      } else {
        formData.value = { status: 1 };
      }
    }
  },
);

async function handleSubmit() {
  loading.value = true;
  try {
    await edit{{.EntityName}}Api(formData.value);
    message.success(props.record ? '编辑成功' : '新增成功');
    emit('update:visible', false);
    emit('success');
  } finally {
    loading.value = false;
  }
}

function handleCancel() {
  emit('update:visible', false);
}
</script>

<template>
  <a-modal
    :open="visible"
    :title="record ? '编辑{{.Comment}}' : '新增{{.Comment}}'"
    :confirm-loading="loading"
    @ok="handleSubmit"
    @cancel="handleCancel"
  >
    <a-form :model="formData" layout="vertical">
{{- range .BizColumns}}
      <a-form-item label="{{if .Comment}}{{.Comment}}{{else}}{{toPascal .Name}}{{end}}">
{{- if eq .TsType "number"}}
        <a-input-number v-model:value="formData.{{toCamel .Name}}" style="width: 100%" />
{{- else if eq .TsType "boolean"}}
        <a-switch v-model:checked="formData.{{toCamel .Name}}" />
{{- else}}
        <a-input v-model:value="formData.{{toCamel .Name}}" />
{{- end}}
      </a-form-item>
{{- end}}
      <a-form-item label="状态">
        <a-select v-model:value="formData.status">
          <a-select-option :value="1">启用</a-select-option>
          <a-select-option :value="2">禁用</a-select-option>
        </a-select>
      </a-form-item>
      <a-form-item label="备注">
        <a-textarea v-model:value="formData.remark" />
      </a-form-item>
    </a-form>
  </a-modal>
</template>
```

- [ ] **Step 5: 创建其他 3 个变体的模板（ele/naive/tdesign）**

为 Element Plus、Naive UI、TDesign 各创建 api.ts.tpl、index.vue.tpl、edit.vue.tpl。模板结构与 Antd 版本相同，组件替换为对应 UI 库组件。

具体替换规则：

- **Element Plus**：`a-table` → `el-table`，`a-form` → `el-form`，`a-modal` → `el-dialog`，`message` → `ElMessage`
- **Naive UI**：`a-table` → `n-data-table`，`a-form` → `n-form`，`a-modal` → `n-modal`，`message` → `useMessage()`
- **TDesign**：`a-table` → `t-table`，`a-form` → `t-form`，`a-modal` → `t-dialog`，`message` → `MessagePlugin`

> 每个变体 3 个文件，共 9 个文件。内容篇幅较大，实施时参照 Antd 模板进行组件替换即可。

- [ ] **Step 6: 确认编译通过**

```bash
cd /Users/user/Documents/code/GolandProjects/vogo/apps/server
go build ./hack/cli/...
```

- [ ] **Step 7: 提交**

```bash
git add apps/server/hack/cli/
git commit -m "feat: 添加前端代码生成器（支持 4 个 UI 变体）"
```

---

### Task 16: SQL 迁移生成器

**Files:**

- Create: `apps/server/hack/cli/cmd/gen_sql.go`
- Create: `apps/server/hack/cli/tpl/sql/create_table.sql.tpl`

- [ ] **Step 1: 创建 SQL 生成命令**

创建 `apps/server/hack/cli/cmd/gen_sql.go`：

```go
package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"vogo/hack/cli/generator"
	"vogo/hack/cli/parser"
)

func init() {
	genCmd.AddCommand(genSqlCmd)
}

var genSqlCmd = &cobra.Command{
	Use:   "sql",
	Short: "生成 SQL 迁移文件",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runGenSql()
	},
}

func runGenSql() error {
	tableInfo, err := parser.ParseTable(flagDsn, flagSchema, flagTable)
	if err != nil {
		// 表可能还不存在，使用空表信息
		tableInfo = &parser.TableInfo{Name: flagTable}
	}

	cfg := generator.Config{
		Table:     flagTable,
		Module:    flagModule,
		Comment:   flagComment,
		Schema:    flagSchema,
		TableInfo: tableInfo,
	}

	data := generator.BuildTplData(cfg)

	// 获取下一个迁移编号
	nextNum := getNextMigrationNumber()

	upPath := filepath.Join("manifest", "migrations", fmt.Sprintf("%06d_%s.up.sql", nextNum, flagTable))
	downPath := filepath.Join("manifest", "migrations", fmt.Sprintf("%06d_%s.down.sql", nextNum, flagTable))
	tplPath := filepath.Join("hack", "cli", "tpl", "sql", "create_table.sql.tpl")

	fmt.Printf("生成 SQL: %s\n", upPath)
	if err := generator.RenderTemplate(tplPath, upPath, data); err != nil {
		return err
	}

	// 生成 down 文件
	downContent := fmt.Sprintf("DROP POLICY IF EXISTS tenant_isolation_%s ON %s.%s;\nDROP TABLE IF EXISTS %s.%s;\n",
		flagTable, flagSchema, flagTable, flagSchema, flagTable)
	os.MkdirAll(filepath.Dir(downPath), 0755)
	os.WriteFile(downPath, []byte(downContent), 0644)
	fmt.Printf("生成 SQL: %s\n", downPath)

	return nil
}

func getNextMigrationNumber() int {
	entries, err := os.ReadDir(filepath.Join("manifest", "migrations"))
	if err != nil {
		return 2 // 从 2 开始（1 已被 init 使用）
	}

	maxNum := 1
	for _, e := range entries {
		name := e.Name()
		parts := strings.SplitN(name, "_", 2)
		if len(parts) >= 1 {
			if num, err := strconv.Atoi(parts[0]); err == nil && num > maxNum {
				maxNum = num
			}
		}
	}
	return maxNum + 1
}
```

- [ ] **Step 2: 创建 SQL 模板**

创建 `apps/server/hack/cli/tpl/sql/create_table.sql.tpl`：

```
-- {{.Comment}}表
CREATE TABLE IF NOT EXISTS {{.Schema}}.{{.Table}} (
    id          BIGINT PRIMARY KEY,
    tenant_id   VARCHAR(32) NOT NULL DEFAULT 'default',
{{- range .BizColumns}}
    {{.Name}}   {{.Type}}{{if not .IsNullable}} NOT NULL{{end}}{{if .Default}} DEFAULT {{.Default}}{{end}},
{{- end}}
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

-- 索引
CREATE INDEX IF NOT EXISTS idx_{{.Table}}_tenant_id ON {{.Schema}}.{{.Table}} (tenant_id);
CREATE INDEX IF NOT EXISTS idx_{{.Table}}_status ON {{.Schema}}.{{.Table}} (status);
CREATE INDEX IF NOT EXISTS idx_{{.Table}}_created_at ON {{.Schema}}.{{.Table}} (created_at);

-- RLS 策略
ALTER TABLE {{.Schema}}.{{.Table}} ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_{{.Table}} ON {{.Schema}}.{{.Table}}
    USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);

-- 表注释
COMMENT ON TABLE {{.Schema}}.{{.Table}} IS '{{.Comment}}';
```

- [ ] **Step 3: 确认编译通过**

```bash
cd /Users/user/Documents/code/GolandProjects/vogo/apps/server
go build ./hack/cli/...
```

- [ ] **Step 4: 提交**

```bash
git add apps/server/hack/cli/
git commit -m "feat: 添加 SQL 迁移文件生成器"
```

---

## Chunk 4: 验证 + 前端对接

### Task 17: 代码生成器端到端验证

- [ ] **Step 1: 创建测试表**

```sql
-- 在 PostgreSQL 中手动创建一张测试表
psql -U vogo -d vogo -c "
CREATE TABLE IF NOT EXISTS shared.sys_demo (
    id          BIGINT PRIMARY KEY,
    tenant_id   VARCHAR(32) NOT NULL DEFAULT 'default',
    title       VARCHAR(200) NOT NULL,
    content     TEXT,
    type        SMALLINT DEFAULT 1,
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
COMMENT ON TABLE shared.sys_demo IS '演示表';
COMMENT ON COLUMN shared.sys_demo.title IS '标题';
COMMENT ON COLUMN shared.sys_demo.content IS '内容';
COMMENT ON COLUMN shared.sys_demo.type IS '类型';
"
```

- [ ] **Step 2: 运行代码生成器**

```bash
cd /Users/user/Documents/code/GolandProjects/vogo/apps/server
go run hack/cli/main.go gen all \
  --table=sys_demo \
  --module=system \
  --comment="演示" \
  --schema=shared
```

- [ ] **Step 3: 检查生成的文件**

确认以下文件已生成：

- `api/admin/v1/sys_demo.go`
- `internal/service/sys_demo.go`
- `apps/web-antd/src/api/system/demo.ts`
- `apps/web-antd/src/views/system/demo/index.vue`
- `apps/web-antd/src/views/system/demo/edit.vue`
- 其他 3 个 UI 变体的对应文件
- `manifest/migrations/000002_sys_demo.up.sql`
- `manifest/migrations/000002_sys_demo.down.sql`

- [ ] **Step 4: 确认后端编译通过**

```bash
cd /Users/user/Documents/code/GolandProjects/vogo/apps/server
go build ./...
```

- [ ] **Step 5: 清理测试生成的代码**

```bash
# 清理生成的测试代码（保留生成器本身）
rm -f apps/server/api/admin/v1/sys_demo.go
rm -f apps/server/internal/service/sys_demo.go
rm -rf apps/web-*/src/api/system/demo.ts
rm -rf apps/web-*/src/views/system/demo/
rm -f apps/server/manifest/migrations/000002_*
psql -U vogo -d vogo -c "DROP TABLE IF EXISTS shared.sys_demo;"
```

- [ ] **Step 6: 提交验证通过状态**

```bash
git add -A
git commit -m "chore: 验证代码生成器端到端流程通过"
```

---

### Task 18: 前端 API 路径适配

**Files:**

- Modify: `apps/web-antd/src/api/core/auth.ts`
- Modify: `apps/web-antd/src/api/core/user.ts`
- Modify: `apps/web-antd/src/api/core/menu.ts`
- Modify: `apps/web-antd/vite.config.mts` (或 `vite.config.ts`)

- [ ] **Step 1: 修改认证 API 路径**

将 `apps/web-antd/src/api/core/auth.ts` 中的路径从 `/auth/*` 改为 `/admin/auth/*`：

```typescript
export async function loginApi(data: AuthApi.LoginParams) {
  return requestClient.post<AuthApi.LoginResult>("/admin/auth/login", data);
}

export async function refreshTokenApi() {
  return requestClient.post<AuthApi.RefreshTokenResult>(
    "/admin/auth/refresh",
    {},
    { withCredentials: true },
  );
}

export async function logoutApi() {
  return requestClient.post("/admin/auth/logout", {}, { withCredentials: true });
}

export async function getAccessCodesApi() {
  return requestClient.get<string[]>("/admin/auth/codes");
}
```

- [ ] **Step 2: 修改用户和菜单 API 路径**

`apps/web-antd/src/api/core/user.ts`：

```typescript
export async function getUserInfoApi() {
  return requestClient.get<UserInfo>("/admin/user/info");
}
```

`apps/web-antd/src/api/core/menu.ts`：

```typescript
export async function getAllMenusApi() {
  return requestClient.get<RouteRecordStringComponent[]>("/admin/menu/all");
}
```

- [ ] **Step 3: 修改 Vite 代理**

修改 `apps/web-antd/vite.config.mts`（或 `.ts`）中的代理配置：

```typescript
proxy: {
  '/admin': {
    target: 'http://127.0.0.1:8000',
    changeOrigin: true,
    ws: true,
  },
  // 保留 mock 作为 fallback
  '/api': {
    target: 'http://localhost:5320/api',
    changeOrigin: true,
    rewrite: (path) => path.replace(/^\/api/, ''),
    ws: true,
  },
},
```

- [ ] **Step 4: 对其他 3 个前端变体做相同修改**

对 `web-ele`、`web-naive`、`web-tdesign` 执行相同的 API 路径和 Vite 代理修改。

- [ ] **Step 5: 提交**

```bash
git add apps/web-*/src/api/ apps/web-*/vite.config.*
git commit -m "feat: 前端 API 路径适配 GoFrame 后端（/api → /admin）"
```

---

### Task 19: 初始化测试用户数据 + 端到端测试

- [ ] **Step 1: 生成 bcrypt 密码哈希并插入用户**

```bash
cd /Users/user/Documents/code/GolandProjects/vogo/apps/server
# 写一个临时脚本生成密码哈希
go run -modfile go.mod - <<'EOF'
package main

import (
	"fmt"
	"golang.org/x/crypto/bcrypt"
)

func main() {
	hash, _ := bcrypt.GenerateFromPassword([]byte("123456"), bcrypt.DefaultCost)
	fmt.Println(string(hash))
}
EOF
```

用输出的哈希值更新数据库中的用户密码。

- [ ] **Step 2: 启动后端服务**

```bash
cd /Users/user/Documents/code/GolandProjects/vogo/apps/server
go run main.go
```

- [ ] **Step 3: 测试 API 接口**

```bash
# 健康检查
curl http://127.0.0.1:8000/common/health

# 登录
curl -X POST http://127.0.0.1:8000/admin/auth/login \
  -H "Content-Type: application/json" \
  -d '{"username":"vben","password":"123456"}'

# 用返回的 accessToken 请求用户信息
curl http://127.0.0.1:8000/admin/user/info \
  -H "Authorization: Bearer <accessToken>"

# 获取权限码
curl http://127.0.0.1:8000/admin/auth/codes \
  -H "Authorization: Bearer <accessToken>"
```

- [ ] **Step 4: 启动前端验证前后端联调**

```bash
cd /Users/user/Documents/code/GolandProjects/vogo
pnpm dev:antd
```

打开浏览器访问前端，用 vben/123456 登录，验证整个流程。

- [ ] **Step 5: 最终提交**

```bash
git add -A
git commit -m "feat: 完成第一期基础设施和代码生成器"
```

---

## 完成标准

第一期完成后应具备：

1. ✅ GoFrame 后端服务可启动，连接 PostgreSQL
2. ✅ 多租户中间件工作正常（shared 模式 RLS 隔离）
3. ✅ JWT 认证对接前端（登录/刷新/退出/权限码）
4. ✅ 统一响应格式 `{ code, data, message, error }`
5. ✅ vogo-gen CLI 可从数据库表一键生成：后端 API + Service + 前端 4 变体 + SQL 迁移
6. ✅ 前端 web-antd 可通过 GoFrame 后端正常登录和操作
