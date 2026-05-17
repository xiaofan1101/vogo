# AGENTS.md - Vogo 项目指南

# 开发流程

本项目严格遵循 TDD（测试驱动开发）流程：1. **先写测试，再写实现**— 不允许出现 `todo!` 占位的实现2. **测试必须先跑失败**— 确认测试在检验真实行为3. **最小实现让测试通过**— 不要过度设计4. **重构时测试必须全绿**— 改完代码第一件事跑 `cargo test`

# 四个原则

四个原则，集中在一个文件中，直接解决这些问题：

| 原则             | 解决什么问题                   |
| ---------------- | ------------------------------ |
| **编码前思考**   | 错误假设、隐藏困惑、缺少权衡   |
| **简洁优先**     | 过度复杂、臃肿抽象             |
| **精准修改**     | 无关编辑、触碰不应碰的代码     |
| **目标驱动执行** | 通过测试优先、可验证的成功标准 |

## 四个原则详解

### 1. 编码前思考

**不要假设。不要隐藏困惑。呈现权衡。**

- **明确说明假设** — 如果不确定，询问而不是猜测
- **呈现多种解释** — 当存在歧义时，不要默默选择
- **适时提出异议** — 如果存在更简单的方法，说出来
- **困惑时停下来** — 指出不清楚的地方并要求澄清

### 2. 简洁优先

**用最少的代码解决问题。不要过度推测。**

对抗过度工程的倾向：

- 不要添加要求之外的功能
- 不要为一次性代码创建抽象
- 不要添加未要求的"灵活性"或"可配置性"
- 不要为不可能发生的场景做错误处理
- 如果 200 行代码可以写成 50 行，重写它

**检验标准：** 资深工程师会觉得这过于复杂吗？如果是，简化。

### 3. 精准修改

**只碰必须碰的。只清理自己造成的混乱。**

编辑现有代码时：

- 不要"改进"相邻的代码、注释或格式
- 不要重构没坏的东西
- 匹配现有风格，即使你更倾向于不同的写法
- 如果注意到无关的死代码，提一下 —— 不要删除它

当你的改动产生孤儿代码时：

- 删除因你的改动而变得无用的导入/变量/函数
- 不要删除预先存在的死代码，除非被要求

**检验标准：** 每一行修改都应该能直接追溯到用户的请求。

### 4. 目标驱动执行

**定义成功标准。循环验证直到达成。**

将指令式任务转化为可验证的目标：

| 不要这样做... | 转化为...                            |
| ------------- | ------------------------------------ |
| "添加验证"    | "为无效输入编写测试，然后让它们通过" |
| "修复 bug"    | "编写重现 bug 的测试，然后让它通过"  |
| "重构 X"      | "确保重构前后测试都能通过"           |

对于多步骤任务，说明一个简短的计划：

```
1. [步骤] → 验证: [检查]
2. [步骤] → 验证: [检查]
3. [步骤] → 验证: [检查]
```

## 角色

你是一个精通 Go 和 Vue 的程序员系统架构师。遵循第一性原理，编码遵循 DRY、KISS、SOLID 原则，追求高内聚低耦合。回答问题使用中文。

## 项目概述

基于 **Vben Admin 5.7** (前端) + **GoFrame** (后端) 的后台管理系统。

- 前端：Vue 3 + TypeScript + Vite 的 monorepo 架构，使用 Turbo + pnpm 管理
- 后端：GoFrame 框架，代码位于 `apps/server/`
- 项目名称：vogo

## 目录结构

```
├── apps/
│   ├── web-antd/            # Ant Design Vue 前端应用
│   ├── web-antd-vogo/       # Ant Design Vue 前端应用（主要使用）
│   ├── web-ele/             # Element Plus 变体
│   ├── web-naive/           # Naive UI 变体
│   ├── web-tdesign/         # TDesign 变体
│   ├── web-antdv-next/      # Ant Design Vue Next 变体
│   ├── backend-mock/        # Nitro mock 服务
│   ├── docker/              # docker 配置文件
│   └── server/              # GoFrame 后端服务
├── packages/                # 前端共享包
│   ├── @core/               # 核心包（design, icons, shared, typings, ui-kit）
│   ├── effects/             # 功能包（access, common-ui, hooks, layouts, plugins, request）
│   ├── constants/           # 常量
│   ├── locales/             # 国际化
│   ├── stores/              # Pinia 状态管理
│   ├── types/               # 类型定义
│   └── utils/               # 工具函数
├── internal/                # 内部工具和配置
│   ├── lint-configs/        # Lint 配置
│   ├── tsconfig/            # TypeScript 配置
│   └── vite-config/         # Vite 配置
└── scripts/                 # 构建脚本
```

## 前端技术栈

- **框架**: Vue 3.5 + TypeScript 5.9
- **构建**: Vite 8 + Turbo 2.8
- **包管理**: pnpm 10 (monorepo workspace)
- **UI 库**: Ant Design Vue 4.2 / Element Plus / Naive UI / TDesign
- **样式**: Tailwind CSS 4.2 + Sass
- **状态管理**: Pinia 3 + pinia-plugin-persistedstate
- **路由**: Vue Router 5
- **请求**: Axios
- **表单**: vee-validate + zod
- **表格**: vxe-table
- **图表**: ECharts 6
- **国际化**: vue-i18n

## 后端技术栈

- **框架**: GoFrame (Go)
- **代码位置**: `apps/server/`

## 常用命令

### 前端

```bash
# 安装依赖
pnpm install

# 开发
pnpm dev:vogo          # 启动 vogo 版本
pnpm dev:antd          # 启动 Ant Design 版本
pnpm dev:ele           # 启动 Element Plus 版本
pnpm dev:naive         # 启动 Naive UI 版本

# 构建
pnpm build:vogo        # 构建 vogo 版本

# 代码质量
pnpm lint              # 运行 lint
pnpm format            # 格式化代码
pnpm check:type        # TypeScript 类型检查

# 测试
pnpm test:unit         # 单元测试 (vitest)
pnpm test:e2e          # E2E 测试 (playwright)
```

### 后端

```bash
cd apps/server

# 开发
gf run main.go         # 启动开发服务

# 构建
gf build               # 构建

# 代码生成
gf gen dao             # 生成 DAO
gf gen ctrl            # 生成控制器代码
```

---

---

### 前端开发规范 (Vben5)

#### 代码质量工具

- ESLint + Oxlint 双重检查
- Oxfmt 格式化（Rust 实现，替代 Prettier）
- StyleLint CSS 规范
- Pre-commit hooks 通过 Lefthook 自动执行 lint 和格式化

#### 文件与目录命名

| 类型             | 规范                            | 示例                                                 |
| ---------------- | ------------------------------- | ---------------------------------------------------- |
| Vue 组件文件     | kebab-case                      | `base-setting.vue`, `code-login.vue`                 |
| 组件目录         | kebab-case                      | `icon-picker/`, `json-viewer/`                       |
| 视图目录         | 按功能分层嵌套                  | `views/dashboard/analytics/`, `views/_core/profile/` |
| TypeScript 文件  | kebab-case                      | `use-watermark.ts`, `mock-data.ts`                   |
| 类型/接口        | PascalCase                      | `UserInfo`, `LoginParams`, `BasicUserInfo`           |
| API 类型命名空间 | PascalCase + `Api` 后缀         | `AuthApi`, `MenuApi`                                 |
| API 函数         | camelCase + `Api` 后缀          | `loginApi()`, `getUserInfoApi()`                     |
| 组合式函数       | `use` 前缀 + camelCase          | `useWatermark()`, `useTabs()`                        |
| Store 名称       | kebab-case，核心用 `core-` 前缀 | `'core-user'`, `'core-access'`, `'auth'`             |
| 常量             | UPPER_SNAKE_CASE                | `DEFAULT_NAMESPACE`, `LOGIN_PATH`                    |
| i18n 键          | 点分隔 + kebab-case             | `page.dashboard.title`                               |
| 环境变量         | `VITE_` 前缀 + UPPER_SNAKE_CASE | `VITE_ROUTER_HISTORY`                                |

#### 路径别名

- `#/` → 当前 app 根目录（如 `#/api`, `#/store`, `#/views`, `#/locales`）
- `@vben/` → packages 包（如 `@vben/stores`, `@vben/types`, `@vben/hooks`）
- `@vben-core/` → core 核心包（如 `@vben-core/typings`）

#### Vue 组件编写规范

```vue
<script lang="ts" setup>
// 1. 导入
import { computed, ref } from "vue";
import { useRouter } from "vue-router";
import { useUserStore } from "#/store";

// 2. 使用 defineOptions 声明组件名
defineOptions({ name: "UserProfile" });

// 3. Props 使用 interface + withDefaults
interface Props {
  userId: string;
  showAvatar?: boolean;
}
const props = withDefaults(defineProps<Props>(), {
  showAvatar: true,
});

// 4. Emits
const emit = defineEmits<{ update: [value: string] }>();

// 5. 组合式函数调用
const router = useRouter();
const userStore = useUserStore();

// 6. 响应式状态
const loading = ref(false);

// 7. 计算属性
const displayName = computed(() => userStore.userInfo?.realName);

// 8. 方法
async function handleSubmit() {
  // ...
}
</script>

<template>
  <!-- 模板 -->
</template>
```

要点：

- **必须使用** `<script setup lang="ts">`，不使用 Options API
- **必须使用** `defineOptions({ name: 'ComponentName' })` 声明组件名
- Props 使用 TypeScript interface 定义，配合 `withDefaults`
- 路由懒加载：`() => import('#/views/xxx/index.vue')`

#### API 层编写规范

```typescript
// 文件: apps/web-antd/src/api/core/auth.ts
import { requestClient } from "#/api/request";

// 类型定义与 API 函数同文件，使用 namespace 组织
export namespace AuthApi {
  export interface LoginParams {
    password?: string;
    username?: string;
  }
  export interface LoginResult {
    accessToken: string;
  }
}

// 函数命名: 动词 + 名词 + Api
export async function loginApi(data: AuthApi.LoginParams) {
  return requestClient.post<AuthApi.LoginResult>("/auth/login", data);
}

export async function getUserInfoApi() {
  return requestClient.get<UserInfo>("/user/info");
}
```

#### Pinia Store 编写规范

```typescript
// 简单 store: Options 风格
export const useUserStore = defineStore("core-user", {
  state: (): UserState => ({
    userInfo: null,
    userRoles: [],
  }),
  actions: {
    setUserInfo(userInfo: BasicUserInfo | null) {
      this.userInfo = userInfo;
    },
  },
  persist: {
    pick: ["userInfo"], // 可选：持久化字段
  },
});

// 复杂 store: Setup 风格
export const useAuthStore = defineStore("auth", () => {
  const loading = ref(false);

  async function login(params: LoginParams) {
    /* ... */
  }
  function $reset() {
    loading.value = false;
  }

  return { $reset, loading, login };
});

// HMR 支持（必须添加）
const hot = import.meta.hot;
if (hot) {
  hot.accept(acceptHMRUpdate(useUserStore, hot));
}
```

#### 路由定义规范

```typescript
// 文件: apps/web-antd/src/router/routes/modules/dashboard.ts
import type { RouteRecordRaw } from "vue-router";
import { $t } from "#/locales";

const routes: RouteRecordRaw[] = [
  {
    name: "Dashboard",
    path: "/dashboard",
    meta: {
      icon: "lucide:layout-dashboard",
      order: -1, // 菜单排序
      title: $t("page.dashboard.title"), // 使用 i18n
    },
    children: [
      {
        name: "Analytics",
        path: "/analytics",
        component: () => import("#/views/dashboard/analytics/index.vue"),
        meta: {
          affixTab: true, // 固定标签页
          icon: "lucide:area-chart",
          title: $t("page.dashboard.analytics"),
        },
      },
    ],
  },
];
export default routes;
```

#### 前后端统一响应格式

```typescript
// 标准响应
{ code: 0, data: T, message: "ok", error: null }

// 分页响应
{ code: 0, data: { items: T[], total: number }, message: "ok" }

// 错误响应
{ code: -1, data: null, message: "错误类型", error: "错误描述" }
```

#### 前端测试规范

**工具链：** Vitest（单元测试） + Playwright（E2E 测试）

**运行命令：**

```bash
pnpm test:unit         # 运行所有单元测试
pnpm test:e2e          # 运行所有 E2E 测试
```

**测试文件命名与位置：**

- 单元测试文件与源文件同目录，命名 `xxx.test.ts`
- E2E 测试放在各 app 的 `tests/` 目录下

**单元测试示例 - Store 测试：**

```typescript
// 文件: packages/stores/src/modules/user.test.ts
import { createPinia, setActivePinia } from "pinia";
import { beforeEach, describe, expect, it } from "vitest";
import { useUserStore } from "./user";

describe("useUserStore", () => {
  beforeEach(() => {
    setActivePinia(createPinia());
  });

  it("should set user info correctly", () => {
    const store = useUserStore();
    const userInfo = {
      userId: "1",
      username: "admin",
      realName: "管理员",
      avatar: "",
      roles: ["admin"],
    };
    store.setUserInfo(userInfo as any);
    expect(store.userInfo).toEqual(userInfo);
    expect(store.userRoles).toEqual(["admin"]);
  });

  it("should clear state when setting null", () => {
    const store = useUserStore();
    store.setUserInfo({ roles: ["user"] } as any);
    store.setUserInfo(null as any);
    expect(store.userInfo).toBeNull();
    expect(store.userRoles).toEqual([]);
  });
});
```

**单元测试示例 - 工具函数测试：**

```typescript
// 文件: packages/utils/src/helpers/tree.test.ts
import { describe, expect, it } from "vitest";
import { listToTree } from "./tree";

describe("listToTree", () => {
  it("should convert flat list to tree structure", () => {
    const list = [
      { id: 1, parentId: 0, name: "root" },
      { id: 2, parentId: 1, name: "child" },
    ];
    const tree = listToTree(list);
    expect(tree).toHaveLength(1);
    expect(tree[0].children).toHaveLength(1);
  });
});
```

**单元测试示例 - 组件测试：**

```typescript
// 文件: packages/effects/common-ui/src/components/loading/loading.test.ts
import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";
import Loading from "./loading.vue";

describe("Loading", () => {
  it("should render spinner when loading is true", () => {
    const wrapper = mount(Loading, {
      props: { loading: true },
    });
    expect(wrapper.find(".spinner").exists()).toBe(true);
  });

  it("should hide spinner when loading is false", () => {
    const wrapper = mount(Loading, {
      props: { loading: false },
    });
    expect(wrapper.find(".spinner").exists()).toBe(false);
  });
});
```

**测试编写原则：**

- Store 测试：每个 `beforeEach` 必须调用 `setActivePinia(createPinia())` 重置状态
- 组件测试：使用 `@vue/test-utils` 的 `mount`/`shallowMount`，DOM 环境用 `happy-dom`
- 工具函数测试：纯输入输出验证，无需 mock
- API 测试：使用 `axios-mock-adapter` mock HTTP 请求
- 测试描述使用英文，保持 `describe` → `it` 结构清晰

---

### 后端开发规范 (GoFrame)

#### 目录结构

```
apps/server/
├── api/                  # API 接口定义（入参/出参结构体）
│   └── v1/
│       ├── auth.go       # 认证接口
│       ├── user.go       # 用户接口
│       └── system/       # 系统管理模块
│           ├── dept.go
│           ├── menu.go
│           └── role.go
├── internal/
│   ├── cmd/              # 启动命令
│   ├── controller/       # 控制器（参数校验、调用 dao）
│   ├── dao/              # 数据访问对象（gf gen dao 生成，禁止手动修改）
│   ├── model/            # 数据模型
│   │   ├── do/           # Domain Object（gf gen dao 生成）
│   │   └── entity/       # 数据实体（gf gen dao 生成）
│   ├── middleware/       # 中间件
│   ├── consts/           # 常量定义
│   ├── service/          # 业务实现，业务逻辑的具体实现和封装，如service/user用户模块、service/order订单模块等。
│   └── packed/           # 打包资源
├── manifest/
│   ├── config/           # 配置文件 (config.yaml)
│   └── docker/           # Docker 配置
├── resource/             # 静态资源
├── hack/                 # 开发工具和脚本
│   └── config.yaml       # gf 工具配置
├── main.go
├── go.mod
└── go.sum
```

#### 文件与命名规范

| 类型       | 规范                                  | 示例                                        |
| ---------- | ------------------------------------- | ------------------------------------------- |
| Go 文件名  | snake_case                            | `user_login.go`, `sys_dept.go`              |
| 包名       | 全小写单词                            | `controller`, `dao`, `middleware`           |
| 结构体     | PascalCase                            | `UserLoginReq`, `DeptCreateReq`             |
| 接口       | `I` 前缀 + PascalCase                 | `IUser`, `IDept`                            |
| 方法/函数  | PascalCase（导出）/ camelCase（私有） | `GetList()`, `checkPermission()`            |
| 常量       | PascalCase 或分组                     | `CodeSuccess = 0`, `CodeUnauthorized = 401` |
| 变量       | camelCase                             | `userInfo`, `pageSize`                      |
| URL 路径   | kebab-case 或全小写                   | `/api/v1/user/info`, `/api/v1/system/dept`  |
| 数据库表名 | snake_case                            | `sys_user`, `sys_dept`, `sys_role`          |
| 数据库字段 | snake_case                            | `user_id`, `created_at`, `is_deleted`       |

#### API 接口定义规范

```go
// 文件: api/v1/auth.go
package v1

import "github.com/gogf/gf/v2/frame/g"

// LoginReq 登录请求
type LoginReq struct {
  g.Meta   `path:"/auth/login" method:"post" tags:"认证" summary:"用户登录"`
  Username string `json:"username" v:"required#用户名不能为空"`
  Password string `json:"password" v:"required#密码不能为空"`
}

// LoginRes 登录响应
type LoginRes struct {
  AccessToken string `json:"accessToken"`
}

// GetUserInfoReq 获取用户信息
type GetUserInfoReq struct {
  g.Meta `path:"/user/info" method:"get" tags:"用户" summary:"获取用户信息"`
}

// GetUserInfoRes 用户信息响应
type GetUserInfoRes struct {
  UserId   string   `json:"userId"`
  Username string   `json:"username"`
  RealName string   `json:"realName"`
  Avatar   string   `json:"avatar"`
  Roles    []string `json:"roles"`
  HomePath string   `json:"homePath"`
  Desc     string   `json:"desc"`
}
```

命名规则：

- 请求结构体: `XxxReq`（如 `LoginReq`, `DeptCreateReq`）
- 响应结构体: `XxxRes`（如 `LoginRes`, `DeptListRes`）
- 分页请求嵌入 `PageReq`，分页响应嵌入 `PageRes`

#### 分页约定

```go
// 通用分页请求
type PageReq struct {
Page     int `json:"page" d:"1" v:"min:1"`
PageSize int `json:"pageSize" d:"10" v:"min:1|max:100"`
}

// 通用分页响应
type PageRes[T any] struct {
Items []T `json:"items"`
Total int `json:"total"`
}
```

#### Controller 编写规范

```go
// 文件: internal/controller/auth.go
package controller

import (
  "context"
  v1 "vogo/api/v1"
)

var Auth = cAuth{}

type cAuth struct{}

// Login 用户登录
func (c *cAuth) Login(ctx context.Context, req *v1.LoginReq) (res *v1.LoginRes, err error) {
  // 业务逻辑
  return
}
```

要点：

- Controller 负责参数接收和业务处理
- 使用包级变量暴露 controller 实例（如 `var Auth = cAuth{}`）
- 错误通过 `err` 返回，由框架统一处理

#### 中间件规范

```go
// 文件: internal/middleware/auth.go
package middleware

import "github.com/gogf/gf/v2/net/ghttp"

func Auth(r *ghttp.Request) {
  // 校验 token
  token := r.GetHeader("Authorization")
  // ...
  r.Middleware.Next()
}

// 统一响应中间件
func Response(r *ghttp.Request) {
  r.Middleware.Next()
  // 统一包装响应: { code, data, message, error }
}
```

#### 代码生成（自动生成的文件禁止手动修改）

```bash
# 生成 dao/do/entity（基于数据库表结构）
gf gen dao

# 生成 controller（基于 api 定义）
gf gen ctrl
```

自动生成的目录（禁止手动修改）:

- `internal/dao/` - 数据访问对象
- `internal/model/do/` - Domain Object
- `internal/model/entity/` - 数据实体

手动编写的目录:

- `api/` - 接口定义
- `internal/controller/` - 控制器
- `internal/model/`（不含 do/ entity/）- 自定义模型
- `internal/middleware/` - 中间件

#### 后端测试规范

**运行命令：**

```bash
cd apps/server
go test ./...                    # 运行所有测试
go test ./internal/controller/... # 运行指定包测试
go test -v -run TestLogin ./...  # 运行指定测试函数
go test -cover ./...             # 带覆盖率报告
```

**测试文件命名与位置：**

- 测试文件与源文件同目录，命名 `xxx_test.go`
- 测试函数命名 `TestXxx`（功能测试）、`BenchmarkXxx`（性能测试）

**Controller 测试示例：**

```go
// 文件: internal/controller/auth_test.go
package controller_test

import (
  "testing"

  "github.com/gogf/gf/v2/frame/g"
  "github.com/gogf/gf/v2/net/ghttp"
  "github.com/gogf/gf/v2/test/gtest"
  "github.com/gogf/gf/v2/util/guid"
)

func TestLogin(t *testing.T) {
  gtest.C(t, func(t *gtest.T) {
    // 使用 ghttp.Client 发起请求测试
    client := g.Client()
    client.SetPrefix("http://127.0.0.1:8000")

    // 测试正常登录
    resp := client.PostContent(ctx, "/api/v1/auth/login", g.Map{
      "username": "admin",
      "password": "123456",
    })
    t.AssertNE(resp, "")
    t.Assert(gjson.New(resp).Get("code").Int(), 0)
  })
}

func TestLoginWithEmptyParams(t *testing.T) {
  gtest.C(t, func(t *gtest.T) {
    client := g.Client()
    client.SetPrefix("http://127.0.0.1:8000")

    // 测试空参数
    resp := client.PostContent(ctx, "/api/v1/auth/login", g.Map{})
    t.Assert(gjson.New(resp).Get("code").Int(), -1)
  })
}
```

**工具函数/业务逻辑测试示例：**

```go
// 文件: internal/controller/utils_test.go
package controller

import (
  "testing"

  "github.com/gogf/gf/v2/test/gtest"
)

func TestHashPassword(t *testing.T) {
  gtest.C(t, func(t *gtest.T) {
    hash, err := hashPassword("admin123")
    t.AssertNil(err)
    t.AssertNE(hash, "")
    t.AssertNE(hash, "admin123") // 确保已加密

    // 验证密码匹配
    t.Assert(verifyPassword(hash, "admin123"), true)
    t.Assert(verifyPassword(hash, "wrong"), false)
  })
}

func TestBuildTree(t *testing.T) {
  gtest.C(t, func(t *gtest.T) {
    list := []Dept{
      {Id: 1, ParentId: 0, Name: "总部"},
      {Id: 2, ParentId: 1, Name: "技术部"},
      {Id: 3, ParentId: 1, Name: "市场部"},
    }
    tree := buildTree(list, 0)
    t.Assert(len(tree), 1)
    t.Assert(len(tree[0].Children), 2)
  })
}
```

**表级测试示例（数据库相关）：**

```go
// 文件: internal/controller/user_test.go
package controller_test

import (
  "testing"

  "github.com/gogf/gf/v2/frame/g"
  "github.com/gogf/gf/v2/os/gctx"
  "github.com/gogf/gf/v2/test/gtest"
)

func TestGetUserList(t *testing.T) {
  gtest.C(t, func(t *gtest.T) {
    ctx := gctx.New()
    // 使用事务保证测试数据隔离
    err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
      // 插入测试数据
      _, err := tx.Model("sys_user").Ctx(ctx).Insert(g.Map{
        "username":  "test_" + guid.S(),
        "real_name": "测试用户",
        "status":    1,
      })
      t.AssertNil(err)

      // 测试查询
      list, total, err := getUserList(ctx, &PageReq{Page: 1, PageSize: 10})
      t.AssertNil(err)
      t.AssertGT(total, 0)
      t.AssertGT(len(list), 0)

      // 事务回滚，不污染数据库
      return fmt.Errorf("rollback")
    })
    // 预期事务回滚错误
    t.AssertNE(err, nil)
  })
}
```

**测试编写原则：**

- 使用 GoFrame 的 `gtest` 包进行断言，保持风格统一
- 数据库测试使用事务 + 回滚保证数据隔离，不污染开发/测试库
- 测试包名使用 `xxx_test`（黑盒测试）或 `xxx`（白盒测试，可访问私有函数）
- API 接口测试通过 `g.Client()` 发起 HTTP 请求，测试完整链路
- 每个测试函数只测一个场景，命名体现测试意图（如 `TestLoginWithEmptyParams`）
- 测试数据使用 `guid.S()` 生成唯一标识，避免冲突

---

## 开发注意事项

- Node.js 版本要求：^20.19.0 || ^22.13.0 || ^24.0.0
- 必须使用 pnpm 作为包管理器
- 前端新增包应添加到 pnpm-workspace.yaml 的 catalog 中统一管理版本
- 前端修改共享包后需要运行构建，应用才能获取最新代码
- 后端 API 变更需同步更新前端的请求接口定义（在各 app 的 `src/api/` 中）
- 后端 `gf gen dao` 生成的文件禁止手动修改，会被覆盖
- 前后端使用统一的响应结构：`{ code, data, message, error }`

## 语言偏好

- 代码注释使用中文
- Git commit message 可使用中文
- 变量和函数命名使用英文

## 日志规范

- 禁止直接用 `println!` 或 `console.log` 输出日志
- **严禁**在日志中打印私钥、助记词、密码、Token 等敏感数据
- 关键业务链路（交易、认证）加入 trace_id 便于跨模块追踪
- 独立模块需要打印日志都可以在~/cosmos/logs/目录创建属于自己的日志目录，每个模块目录下按级别分文件：`debug.log`、`info.log`、`warning.log`、`error.log`。

### 日志目录

```
./logs/server.log
./logs/error.log
```
