# 代码生成器重构实现计划

> **For agentic workers:** REQUIRED: Use superpowers:subagent-driven-development (if subagents available) or superpowers:executing-plans to implement this plan. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 重构代码生成功能，实现 HotGo 级别的字段级配置、智能推断、生成配置独立页面。

**Architecture:** 后端重写 API 层 + 服务层，新增常量定义和字段推断逻辑。前端重写列表页，新增生成配置独立页面（基本信息 Tab + 主表字段 Tab）。模板文件全部适配新的 masterColumns 数据结构。

**Tech Stack:** GoFrame (Go) + Vue 3 + Ant Design Vue + PostgreSQL (JSONB)

**Spec:** `docs/superpowers/specs/2026-03-18-code-generator-redesign.md`

---

## Chunk 1: 后端基础设施（数据库 + 常量 + 解析器增强）

### Task 1: 数据库迁移

**Files:**

- Create: `apps/server/manifest/migrations/000007_gen_codes_v2.up.sql`
- Create: `apps/server/manifest/migrations/000007_gen_codes_v2.down.sql`

- [ ] **Step 1: 创建 up 迁移文件**

```sql
-- 代码生成配置表 v2（重建，对齐 HotGo 数据模型）
DROP TABLE IF EXISTS shared.gen_codes;

CREATE TABLE shared.gen_codes (
    id              BIGINT PRIMARY KEY,
    tenant_id       VARCHAR(32) NOT NULL DEFAULT 'default',
    gen_type        INT NOT NULL DEFAULT 10,
    gen_template    INT DEFAULT 0,
    var_name        VARCHAR(255) NOT NULL,
    options         JSONB DEFAULT '{}',
    db_name         VARCHAR(128) DEFAULT 'default',
    table_name      VARCHAR(255) NOT NULL,
    table_comment   VARCHAR(255) DEFAULT '',
    module_name     VARCHAR(64) NOT NULL,
    business_name   VARCHAR(64) NOT NULL,
    schema_name     VARCHAR(64) DEFAULT 'shared',
    master_columns  JSONB DEFAULT '[]',
    gen_status      SMALLINT DEFAULT 0,
    remark          TEXT,
    created_by      BIGINT,
    updated_by      BIGINT,
    deleted_by      BIGINT,
    created_at      TIMESTAMPTZ DEFAULT NOW(),
    updated_at      TIMESTAMPTZ DEFAULT NOW(),
    deleted_at      TIMESTAMPTZ
);

CREATE UNIQUE INDEX uk_gen_codes_table ON shared.gen_codes (tenant_id, table_name) WHERE deleted_at IS NULL;
CREATE INDEX idx_gen_codes_tenant ON shared.gen_codes (tenant_id);
ALTER TABLE shared.gen_codes ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_gen_codes ON shared.gen_codes USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);

COMMENT ON TABLE shared.gen_codes IS '代码生成配置表';
COMMENT ON COLUMN shared.gen_codes.gen_type IS '生成类型: 10=增删改查列表 11=关系树列表';
COMMENT ON COLUMN shared.gen_codes.gen_template IS '生成模板: 0=default';
COMMENT ON COLUMN shared.gen_codes.var_name IS '实体命名(PascalCase)';
COMMENT ON COLUMN shared.gen_codes.options IS '配置选项JSON';
COMMENT ON COLUMN shared.gen_codes.db_name IS '数据库配置名称';
COMMENT ON COLUMN shared.gen_codes.table_name IS '数据库表名';
COMMENT ON COLUMN shared.gen_codes.table_comment IS '表注释';
COMMENT ON COLUMN shared.gen_codes.module_name IS '模块名称';
COMMENT ON COLUMN shared.gen_codes.business_name IS '业务名称';
COMMENT ON COLUMN shared.gen_codes.schema_name IS 'Schema名称';
COMMENT ON COLUMN shared.gen_codes.master_columns IS '主表字段配置JSON数组';
COMMENT ON COLUMN shared.gen_codes.gen_status IS '生成状态: 0=未生成 1=已生成';
```

- [ ] **Step 2: 创建 down 迁移文件**

```sql
DROP TABLE IF EXISTS shared.gen_codes;
```

- [ ] **Step 3: 提交**

注意：`gen_codes` 的服务层使用原生 SQL 查询（非 GoFrame ORM Model），因此不需要运行 `gf gen dao`。

```bash
git add apps/server/manifest/migrations/000007_gen_codes_v2.up.sql apps/server/manifest/migrations/000007_gen_codes_v2.down.sql
git commit -m "feat(gen): 添加 gen_codes v2 迁移文件"
```

---

### Task 2: 后端常量定义

**Files:**

- Create: `apps/server/internal/consts/gen_codes.go`

- [ ] **Step 1: 创建常量文件**

定义生成类型、表单组件、表单验证、查询方式、表格对齐方式的常量和映射。

```go
package consts

// 生成类型
const (
	GenTypeCrud = 10 // 增删改查列表
	GenTypeTree = 11 // 关系树列表
)

var GenTypeNameMap = map[int]string{
	GenTypeCrud: "增删改查列表",
	GenTypeTree: "关系树列表",
}

// 生成模板
const GenTemplateDefault = 0

// 表单组件
const (
	FormModeInput          = "Input"
	FormModeInputNumber    = "InputNumber"
	FormModeInputTextarea  = "InputTextarea"
	FormModeInputEditor    = "InputEditor"
	FormModeDate           = "Date"
	FormModeDateRange      = "DateRange"
	FormModeTime           = "Time"
	FormModeTimeRange      = "TimeRange"
	FormModeRadio          = "Radio"
	FormModeCheckbox       = "Checkbox"
	FormModeSelect         = "Select"
	FormModeSelectMultiple = "SelectMultiple"
	FormModeTreeSelect     = "TreeSelect"
	FormModeCascader       = "Cascader"
	FormModeUploadImage    = "UploadImage"
	FormModeUploadImages   = "UploadImages"
	FormModeUploadFile     = "UploadFile"
	FormModeUploadFiles    = "UploadFiles"
	FormModeSwitch         = "Switch"
	FormModeRate           = "Rate"
	FormModePidTreeSelect  = "PidTreeSelect"
)

var FormModeMap = map[string]string{
	FormModeInput:          "文本输入",
	FormModeInputNumber:    "数字输入",
	FormModeInputTextarea:  "文本域",
	FormModeInputEditor:    "富文本",
	FormModeDate:           "日期选择(Y-M-D)",
	FormModeDateRange:      "日期范围选择",
	FormModeTime:           "时间选择(Y-M-D H:i:s)",
	FormModeTimeRange:      "时间范围选择",
	FormModeRadio:          "单选按钮",
	FormModeCheckbox:       "复选按钮",
	FormModeSelect:         "单选下拉框",
	FormModeSelectMultiple: "多选下拉框",
	FormModeTreeSelect:     "树型选择",
	FormModeCascader:       "级联选择",
	FormModeUploadImage:    "单图上传",
	FormModeUploadImages:   "多图上传",
	FormModeUploadFile:     "单文件上传",
	FormModeUploadFiles:    "多文件上传",
	FormModeSwitch:         "开关",
	FormModeRate:           "评分",
	FormModePidTreeSelect:  "树型上级选择",
}

// 表单验证
const (
	FormRoleNone     = "none"
	FormRolePhone    = "phone"
	FormRoleEmail    = "email"
	FormRoleIp       = "ip"
	FormRoleIdCard   = "idCard"
	FormRoleNum      = "num"
	FormRoleAmount   = "amount"
	FormRolePassword = "password"
)

var FormRoleMap = map[string]string{
	FormRoleNone:     "不验证",
	FormRolePhone:    "手机号",
	FormRoleEmail:    "邮箱",
	FormRoleIp:       "IP地址",
	FormRoleIdCard:   "身份证",
	FormRoleNum:      "非零正整数",
	FormRoleAmount:   "金额",
	FormRolePassword: "密码",
}

// 查询方式
const (
	WhereModeEq      = "="
	WhereModeNeq     = "!="
	WhereModeGt      = ">"
	WhereModeGte     = ">="
	WhereModeLt      = "<"
	WhereModeLte     = "<="
	WhereModeIn      = "IN"
	WhereModeNotIn   = "NOT IN"
	WhereModeBetween = "BETWEEN"
	WhereModeLike    = "LIKE"
	WhereModeLikeAll = "LIKE %...%"
)

var WhereModeMap = map[string]string{
	WhereModeEq:      "=",
	WhereModeNeq:     "!=",
	WhereModeGt:      ">",
	WhereModeGte:     ">=",
	WhereModeLt:      "<",
	WhereModeLte:     "<=",
	WhereModeIn:      "IN",
	WhereModeNotIn:   "NOT IN",
	WhereModeBetween: "BETWEEN",
	WhereModeLike:    "LIKE",
	WhereModeLikeAll: "LIKE %...%",
}

// 表格对齐方式
var TableAlignMap = map[string]string{
	"left":   "居左",
	"center": "居中",
	"right":  "居右",
}
```

- [ ] **Step 2: 提交**

```bash
git add apps/server/internal/consts/gen_codes.go
git commit -m "feat(gen): 添加代码生成常量定义"
```

---

### Task 3: 解析器增强

**Files:**

- Modify: `apps/server/hack/cli/parser/table_parser.go`

当前 `Column` 结构体缺少 `SqlType`、`Length`、`Index`、`Extra` 字段。需要增强以支持 masterColumns 的完整数据。

- [ ] **Step 1: 增强 Column 结构体**

在 `Column` 结构体中添加字段：

```go
type Column struct {
	Name       string
	Type       string // 数据库原生类型（如 "character varying"）
	SqlType    string // SQL 类型表示（如 "varchar(255)"）
	Length     int64  // 字段长度
	GoType     string
	TsType     string
	Comment    string
	IsNullable bool
	IsPrimary  bool
	Default    string
	Index      string // 索引类型（"PRI"/"UNI"/""）
	Extra      string // 额外信息
}
```

- [ ] **Step 2: 修改 ParseTable 函数的 SQL 查询**

增强 SQL 查询以获取 `character_maximum_length` 和完整类型信息：

```sql
SELECT
    c.column_name,
    c.data_type,
    COALESCE(c.character_maximum_length, 0),
    CASE
        WHEN c.data_type = 'character varying' THEN 'varchar(' || COALESCE(c.character_maximum_length::text, '255') || ')'
        WHEN c.data_type = 'character' THEN 'char(' || COALESCE(c.character_maximum_length::text, '1') || ')'
        WHEN c.data_type = 'numeric' THEN 'numeric(' || COALESCE(c.numeric_precision::text, '10') || ',' || COALESCE(c.numeric_scale::text, '0') || ')'
        ELSE c.data_type
    END as sql_type,
    COALESCE(c.column_default, ''),
    c.is_nullable = 'YES',
    COALESCE(pgd.description, ''),
    COALESCE(tc.constraint_type = 'PRIMARY KEY', false),
    COALESCE(tc.constraint_type, '')
FROM information_schema.columns c
LEFT JOIN pg_catalog.pg_statio_all_tables st ON st.schemaname = c.table_schema AND st.relname = c.table_name
LEFT JOIN pg_catalog.pg_description pgd ON pgd.objoid = st.relid AND pgd.objsubid = c.ordinal_position
LEFT JOIN information_schema.key_column_usage kcu ON kcu.table_schema = c.table_schema AND kcu.table_name = c.table_name AND kcu.column_name = c.column_name
LEFT JOIN information_schema.table_constraints tc ON tc.table_schema = kcu.table_schema AND tc.table_name = kcu.table_name AND tc.constraint_name = kcu.constraint_name AND tc.constraint_type IN ('PRIMARY KEY', 'UNIQUE')
WHERE c.table_schema = $1 AND c.table_name = $2
ORDER BY c.ordinal_position
```

更新 `rows.Scan` 以读取新增字段：`col.Length`, `col.SqlType`, `col.Index`（将 "PRIMARY KEY" → "PRI", "UNIQUE" → "UNI", 其他 → ""）。`Extra` 字段在 PostgreSQL 中无直接对应概念（MySQL 的 auto_increment 等），统一设为空字符串 `""`。

- [ ] **Step 3: 提交**

```bash
git add apps/server/hack/cli/parser/table_parser.go
git commit -m "feat(gen): 增强表解析器，支持 sqlType/length/index"
```

---

### Task 4: 后端 API 定义重写

**Files:**

- Modify: `apps/server/api/admin/v1/gen.go` (全部重写)

- [ ] **Step 1: 重写 API 定义文件**

完整替换 `gen.go`，定义以下结构体（按 spec 中的定义实现）：

- `GenTableListReq/Res` — 保持不变
- `GenColumnListReq/Res` — 保持不变
- `GenCodesListReq` — 增加 `GenType`、`VarName`、`GenStatus` 筛选
- `GenCodesListRes` / `GenCodesItem` — 增加 `VarName`、`DbName`、`GenStatus` 字段
- `GenDetailReq/Res` — 新增，返回含 `Options`/`MasterColumns`（`*gjson.Json`）的完整配置
- `GenCodesEditReq` — 增强，含 `VarName`/`DbName`/`GenType`/`Options`/`MasterColumns`
- `GenCodesEditRes` — 返回 `Id int64`
- `GenCodesDeleteReq/Res` — 保持不变
- `GenSyncColumnsReq` — 新增，包含 `Id int64` 和 `Reset bool`（Reset=true 时重置为默认推断值）
- `GenSyncColumnsRes` — 空结构体
- `GenPreviewReq` — 改为基于 `Id`
- `GenPreviewRes` — 保持不变
- `GenExecuteReq` — 改为基于 `Id`
- `GenExecuteRes` — 保持不变
- `GenSelectsReq/Res` — 新增，含 `GenSelectOption`
- `GenTableItem` / `GenColumnItem` / `GenPreviewFile` — 保持不变

完整代码参考 spec 中的 "API 定义" 部分，需要导入 `github.com/gogf/gf/v2/encoding/gjson`。

- [ ] **Step 2: 提交**

```bash
git add apps/server/api/admin/v1/gen.go
git commit -m "feat(gen): 重写代码生成 API 定义"
```

---

## Chunk 2: 后端服务层（字段推断 + 核心服务 + 控制器 + 路由）

### Task 5: 字段智能推断服务

**Files:**

- Create: `apps/server/internal/service/gen_column.go`

- [ ] **Step 1: 创建字段推断服务**

实现 `InferColumns` 函数，接收 `[]parser.Column` 和 `genType int`，返回 masterColumns JSON 数组。

核心逻辑：遍历每个 Column，根据 spec 中"智能推断逻辑"表格，为每个字段设置默认的 `formMode`、`formGridSpan`、`queryWhere`、`isEdit`、`isList`、`isQuery`、`isSort`、`dictType`、`width`、`align`、`formRole` 等属性。

关键推断规则：

1. 主键 → `InputNumber`, `isList=true`, `isSort=true`, `isEdit=false`
2. `tenant_id` → 全部 false
3. `created_at` → `TimeRange`, `isList=true`, `isQuery=true`, `queryWhere=BETWEEN`, `width=180`
4. `updated_at`/`deleted_at` → `Time`, 全部 false, `width=180`
5. `created_by`/`updated_by`/`deleted_by` → `InputNumber`, 全部 false
6. `sort` → `InputNumber`, `isEdit=true`, `isList=true`, `isSort=true`
7. `remark` → `InputTextarea`, `formGridSpan=2`, `isEdit=true`
8. 名含 `status` + smallint → `Select`, `dictType="sys_status"`, `isList=true`, `isQuery=true`
9. 名含 `image`/`avatar`/`logo` → `UploadImage`
10. 名含 `file`/`attach` → `UploadFile`
11. 名含 `content`/`body` → `InputEditor`, `formGridSpan=2`, `width=300`
12. 名含 `pid`/`parent_id` → `InputNumber`（genType=11 时→`PidTreeSelect`），`formGridSpan=2`
13. boolean → `Switch`
14. timestamp/datetime → `Time`, `queryWhere=BETWEEN`, `width=180`
15. int/bigint → `InputNumber`
16. varchar ≤500 → `Input`, `queryWhere=LIKE %...%`, `isQuery=true`
17. text/varchar >500 → `InputTextarea`, `formGridSpan=2`, `width=300`

同时实现 `SyncColumns` 函数：给定已有的 masterColumns 和新的数据库列，执行合并逻辑。

同时实现 `goName`（SnakeToPascal）和 `tsName`（SnakeToCamel）的转换。

- [ ] **Step 2: 提交**

```bash
git add apps/server/internal/service/gen_column.go
git commit -m "feat(gen): 添加字段智能推断和同步服务"
```

---

### Task 6: 核心服务重写

**Files:**

- Modify: `apps/server/internal/service/gen.go` (全部重写)

- [ ] **Step 1: 重写 gen.go 服务**

保留 `getDSN` 和 `GetTableList`、`GetColumnList` 方法。重写以下方法：

**`List`** — 增强查询：增加 `gen_type`、`var_name`（ILIKE）、`gen_status`（仅 >=0 时过滤）条件。SELECT 增加 `var_name`、`db_name`、`gen_status` 字段。

**`Detail`** — 新方法：按 ID 查询单条记录，返回含 `options`、`master_columns` 的完整数据。需校验 `tenant_id` 和 `deleted_at IS NULL`。

**`Edit`** — 增强：

- 新建（Id=0）时：如果 `MasterColumns` 为空，调用 `parser.ParseTable` + `InferColumns` 自动推断
- 如果 `VarName` 为空，根据 `TableName` 自动 SnakeToPascal
- 校验 Options/MasterColumns 为合法 JSON
- 新建返回生成的 ID
- 更新时 UPDATE 所有配置字段

**`Delete`** — 保持不变

**`SyncColumns`** — 新方法：

1. 读取配置记录
2. 调用 `parser.ParseTable` 获取最新列
3. 如果 `req.Reset=true`，全部重新推断；否则调用 `SyncColumns` 合并
4. 更新 `master_columns` 字段

**`Preview`** — 改为基于 ID：

1. 按 ID 查询配置
2. 从配置中获取 `options` 和 `master_columns`
3. 用配置数据构建模板数据
4. 渲染模板

**`Execute`** — 改为基于 ID：同 Preview 逻辑但写入文件，执行后更新 `gen_status=1`。

**`Selects`** — 新方法：

1. 从常量 map 构建 `genTypes`、`formModes`、`formRoles`、`queryWheres`、`tableAligns`
2. 查询 `shared.sys_dict_type` 表获取 `dictTypes`（`SELECT dict_type, dict_name FROM shared.sys_dict_type WHERE deleted_at IS NULL AND status=1`）

- [ ] **Step 2: 提交**

```bash
git add apps/server/internal/service/gen.go
git commit -m "feat(gen): 重写代码生成核心服务"
```

---

### Task 7: 控制器重写 + 路由注册

**Files:**

- Modify: `apps/server/internal/controller/admin/gen.go` (全部重写)
- Modify: `apps/server/internal/cmd/cmd.go` (修改 gen 路由组)

- [ ] **Step 1: 重写控制器**

新增方法：`Detail`、`SyncColumns`、`Selects`。修改 `Edit` 返回值为 `*v1.GenCodesEditRes`（含 ID）。

```go
package admin

import (
	"context"
	v1 "vogo/api/admin/v1"
	"vogo/internal/service"
)

var Gen = cGen{}
type cGen struct{}

func (c *cGen) TableList(ctx context.Context, req *v1.GenTableListReq) (res v1.GenTableListRes, err error) {
	return service.Gen().GetTableList(ctx, req)
}

func (c *cGen) ColumnList(ctx context.Context, req *v1.GenColumnListReq) (res v1.GenColumnListRes, err error) {
	return service.Gen().GetColumnList(ctx, req)
}

func (c *cGen) List(ctx context.Context, req *v1.GenCodesListReq) (res *v1.GenCodesListRes, err error) {
	return service.Gen().List(ctx, req)
}

func (c *cGen) Detail(ctx context.Context, req *v1.GenDetailReq) (res *v1.GenDetailRes, err error) {
	return service.Gen().Detail(ctx, req)
}

func (c *cGen) Edit(ctx context.Context, req *v1.GenCodesEditReq) (res *v1.GenCodesEditRes, err error) {
	return service.Gen().Edit(ctx, req)
}

func (c *cGen) Delete(ctx context.Context, req *v1.GenCodesDeleteReq) (res *v1.GenCodesDeleteRes, err error) {
	err = service.Gen().Delete(ctx, req.Ids)
	return &v1.GenCodesDeleteRes{}, err
}

func (c *cGen) SyncColumns(ctx context.Context, req *v1.GenSyncColumnsReq) (res *v1.GenSyncColumnsRes, err error) {
	err = service.Gen().SyncColumns(ctx, req)
	return &v1.GenSyncColumnsRes{}, err
}

func (c *cGen) Preview(ctx context.Context, req *v1.GenPreviewReq) (res *v1.GenPreviewRes, err error) {
	return service.Gen().Preview(ctx, req)
}

func (c *cGen) Execute(ctx context.Context, req *v1.GenExecuteReq) (res *v1.GenExecuteRes, err error) {
	return service.Gen().Execute(ctx, req)
}

func (c *cGen) Selects(ctx context.Context, req *v1.GenSelectsReq) (res *v1.GenSelectsRes, err error) {
	return service.Gen().Selects(ctx, req)
}
```

- [ ] **Step 2: 更新路由注册**

在 `cmd.go` 的 gen 路由组中添加新路由绑定：

```go
group.Group("/gen", func(group *ghttp.RouterGroup) {
    group.Bind(admin.Gen.TableList)
    group.Bind(admin.Gen.ColumnList)
    group.Bind(admin.Gen.List)
    group.Bind(admin.Gen.Detail)
    group.Bind(admin.Gen.Edit)
    group.Bind(admin.Gen.Delete)
    group.Bind(admin.Gen.SyncColumns)
    group.Bind(admin.Gen.Preview)
    group.Bind(admin.Gen.Execute)
    group.Bind(admin.Gen.Selects)
})
```

- [ ] **Step 3: 验证编译**

Run: `cd apps/server && go build ./...`
Expected: 编译通过

- [ ] **Step 4: 提交**

```bash
git add apps/server/internal/controller/admin/gen.go apps/server/internal/cmd/cmd.go
git commit -m "feat(gen): 重写控制器并注册新路由"
```

---

## Chunk 3: 后端模板引擎增强

### Task 8: Generator 适配新数据结构

**Files:**

- Modify: `apps/server/hack/cli/generator/generator.go`

- [ ] **Step 1: 更新 TplData 结构体和 BuildTplData**

新的 `TplData` 需要接收 masterColumns 配置数据：

```go
// GenColumn 模板中使用的列配置（从 masterColumns JSON 解析）
type GenColumn struct {
	Name         string      `json:"name"`
	Dc           string      `json:"dc"`
	DataType     string      `json:"dataType"`
	SqlType      string      `json:"sqlType"`
	Length       int64        `json:"length"`
	IsAllowNull  string      `json:"isAllowNull"`
	DefaultValue interface{} `json:"defaultValue"`
	GoName       string      `json:"goName"`
	GoType       string      `json:"goType"`
	TsName       string      `json:"tsName"`
	TsType       string      `json:"tsType"`
	IsEdit       bool        `json:"isEdit"`
	Required     bool        `json:"required"`
	Unique       bool        `json:"unique"`
	FormMode     string      `json:"formMode"`
	FormRole     string      `json:"formRole"`
	FormGridSpan int         `json:"formGridSpan"`
	DictType     interface{} `json:"dictType"`
	IsList       bool        `json:"isList"`
	IsExport     bool        `json:"isExport"`
	IsSort       bool        `json:"isSort"`
	IsQuery      bool        `json:"isQuery"`
	QueryWhere   string      `json:"queryWhere"`
	Align        string      `json:"align"`
	Width        int64       `json:"width"`
	IsPrimary    bool        `json:"isPrimary"`
}

// TplData 模板数据
type TplData struct {
	Table        string
	Module       string
	Comment      string
	Schema       string
	EntityName   string
	VarName      string
	ModulePath   string
	ShortTable   string
	GenType      int
	Options      map[string]interface{}
	AllColumns   []GenColumn // 所有列
	EditColumns  []GenColumn // isEdit=true 的列
	ListColumns  []GenColumn // isList=true 的列
	QueryColumns []GenColumn // isQuery=true 的列
	SortColumns  []GenColumn // isSort=true 的列
}
```

新增 `BuildTplDataFromConfig` 函数，从保存的配置构建 TplData：解析 masterColumns JSON，按 `isEdit`/`isList`/`isQuery`/`isSort` 分组。

新增模板函数：

- `hasDictType`：检查 DictType 是否非空非零
- `isSelectFormMode`：判断是否是选择器组件
- `hasColumn`：检查列名是否存在

- [ ] **Step 2: 提交**

```bash
git add apps/server/hack/cli/generator/generator.go
git commit -m "feat(gen): 适配 generator 到新 masterColumns 数据结构"
```

---

### Task 9: 重写模板文件（Go 后端模板）

**Files:**

- Modify: `apps/server/hack/cli/tpl/go/api.tpl`
- Modify: `apps/server/hack/cli/tpl/go/service.tpl`

- [ ] **Step 1: 重写 api.tpl**

关键改动：

- `ListReq` 中的查询字段从 `QueryColumns` 生成（根据 `queryWhere` 类型决定字段类型）
- `ListRes.Item` 从 `ListColumns` 生成
- `EditReq` 从 `EditColumns` 生成，`required` 的字段添加 `v:"required"` 标签
- 根据 `options.columnOps` 是否包含 `"status"` 决定是否生成 StatusReq

- [ ] **Step 2: 重写 service.tpl**

关键改动：

- `List` 方法中的查询条件从 `QueryColumns` + `queryWhere` 生成（`=` → `Where(name, val)`, `LIKE %...%` → `WhereLike(name, val)`, `BETWEEN` → `WhereBetween(name, val1, val2)` 等）
- `Edit` 方法中的 data map 从 `EditColumns` 生成
- 根据 `SortColumns` 生成 `OrderAsc`/`OrderDesc`

- [ ] **Step 3: 提交**

```bash
git add apps/server/hack/cli/tpl/go/api.tpl apps/server/hack/cli/tpl/go/service.tpl
git commit -m "feat(gen): 重写 Go 后端模板适配 masterColumns"
```

---

### Task 10: 重写模板文件（Antd 前端模板）

**Files:**

- Modify: `apps/server/hack/cli/tpl/frontend/antd/api.ts.tpl`
- Modify: `apps/server/hack/cli/tpl/frontend/antd/index.vue.tpl`
- Modify: `apps/server/hack/cli/tpl/frontend/antd/edit.vue.tpl`

- [ ] **Step 1: 重写 api.ts.tpl**

- `ListParams` 从 `QueryColumns` 生成查询参数
- `Item` 从 `ListColumns` 生成字段
- `EditParams` 从 `EditColumns` 生成字段

- [ ] **Step 2: 重写 index.vue.tpl**

关键改动：

- 搜索表单从 `QueryColumns` 生成，根据 `formMode` 使用不同组件（Input/Select/DatePicker 等）
- 绑定了字典的字段用 `a-select` + 字典数据
- 表格列从 `ListColumns` 生成，设置 `width` 和 `align`
- 操作列根据 `options.columnOps` 决定显示哪些按钮
- 头部按钮根据 `options.headOps` 决定显示

- [ ] **Step 3: 重写 edit.vue.tpl**

关键改动：

- 表单字段从 `EditColumns` 生成
- 根据 `formMode` 使用对应的 Ant Design 组件
- 绑定了字典的 Select 字段自动加载字典数据
- 根据 `formGridSpan` 控制栅格布局（使用 `a-row` + `a-col`）
- `required` 的字段添加必填校验规则

- [ ] **Step 4: 提交**

```bash
git add apps/server/hack/cli/tpl/frontend/antd/
git commit -m "feat(gen): 重写 Antd 前端模板适配 masterColumns"
```

---

### Task 11: 更新其他前端变体模板（ele/naive/tdesign）

**Files:**

- Modify: `apps/server/hack/cli/tpl/frontend/ele/*.tpl`
- Modify: `apps/server/hack/cli/tpl/frontend/naive/*.tpl`
- Modify: `apps/server/hack/cli/tpl/frontend/tdesign/*.tpl`

- [ ] **Step 1: 同步更新 Element Plus 模板**

参考 antd 模板的逻辑，使用 Element Plus 的对应组件（`el-input`、`el-select`、`el-table-column` 等）。

- [ ] **Step 2: 同步更新 Naive UI 模板**

使用 Naive UI 的对应组件（`n-input`、`n-select`、`n-data-table` 等）。

- [ ] **Step 3: 同步更新 TDesign 模板**

使用 TDesign 的对应组件（`t-input`、`t-select`、`t-table` 等）。

- [ ] **Step 4: 提交**

```bash
git add apps/server/hack/cli/tpl/frontend/
git commit -m "feat(gen): 更新 ele/naive/tdesign 模板适配 masterColumns"
```

---

### Task 12: 后端编译验证

- [ ] **Step 1: 编译验证**

Run: `cd apps/server && go build ./...`
Expected: 编译通过，无错误

- [ ] **Step 2: 提交（如有修复）**

```bash
git add -A apps/server/
git commit -m "fix(gen): 修复编译问题"
```

---

## Chunk 4: 前端 API 层 + 列表页重写

### Task 13: 前端 API 层重写

**Files:**

- Modify: `apps/web-antd/src/api/dev/gen.ts` (全部重写)

- [ ] **Step 1: 重写 API 类型和函数**

```typescript
import { requestClient } from "#/api/request";

export namespace GenApi {
  // 数据库表
  export interface TableItem {
    tableName: string;
    tableComment: string;
  }

  // 列信息
  export interface ColumnItem {
    name: string;
    type: string;
    sqlType: string;
    length: number;
    goType: string;
    tsType: string;
    comment: string;
    isNullable: boolean;
    isPrimary: boolean;
    index: string;
  }

  // 配置列表项
  export interface CodesItem {
    id: number;
    genType: number;
    genTemplate: number;
    varName: string;
    dbName: string;
    tableName: string;
    tableComment: string;
    moduleName: string;
    businessName: string;
    genStatus: number;
    createdAt: string;
  }

  // 配置详情
  export interface CodesDetail {
    id: number;
    genType: number;
    genTemplate: number;
    varName: string;
    options: GenOptions;
    dbName: string;
    tableName: string;
    tableComment: string;
    moduleName: string;
    businessName: string;
    schemaName: string;
    masterColumns: MasterColumn[];
    genStatus: number;
    createdAt: string;
  }

  // Options 结构
  export interface GenOptions {
    tree?: { titleColumn?: string; styleType?: number };
    headOps?: string[];
    columnOps?: string[];
    autoOps?: string[];
    menu?: { pid?: number; icon?: string; name?: string; sort?: number };
    presetStep?: { formGridCols?: number };
  }

  // 字段配置
  export interface MasterColumn {
    id: number;
    name: string;
    dc: string;
    dataType: string;
    sqlType: string;
    length: number;
    isAllowNull: string;
    defaultValue: any;
    index: string;
    extra: string;
    goName: string;
    goType: string;
    tsName: string;
    tsType: string;
    isEdit: boolean;
    required: boolean;
    unique: boolean;
    formMode: string;
    formRole: string;
    formGridSpan: number;
    dictType: any;
    isList: boolean;
    isExport: boolean;
    isSort: boolean;
    isQuery: boolean;
    queryWhere: string;
    align: string;
    width: number;
  }

  // 编辑参数
  export interface EditParams {
    id?: number;
    genType: number;
    genTemplate?: number;
    varName: string;
    dbName?: string;
    tableName: string;
    tableComment?: string;
    moduleName: string;
    businessName: string;
    schemaName?: string;
    options?: string;
    masterColumns?: string;
    remark?: string;
  }

  // 选项数据
  export interface SelectOption {
    value: any;
    label: string;
  }

  export interface SelectsData {
    genTypes: SelectOption[];
    formModes: SelectOption[];
    formRoles: SelectOption[];
    queryWheres: SelectOption[];
    tableAligns: SelectOption[];
    dictTypes: SelectOption[];
  }

  // 预览文件
  export interface PreviewFile {
    name: string;
    path: string;
    content: string;
  }

  // 列表查询参数
  export interface ListParams {
    page?: number;
    pageSize?: number;
    genType?: number;
    varName?: string;
    genStatus?: number;
  }
}

// 获取未导入的数据库表
export async function getGenTableListApi(tableName?: string) {
  return requestClient.get<GenApi.TableItem[]>("/admin/platform/gen/table/list", {
    params: { tableName },
  });
}

// 获取表列信息
export async function getGenColumnListApi(tableName: string, schema = "shared") {
  return requestClient.get<GenApi.ColumnItem[]>("/admin/platform/gen/column/list", {
    params: { tableName, schema },
  });
}

// 获取配置列表
export async function getGenCodesListApi(params: GenApi.ListParams) {
  return requestClient.get<{ items: GenApi.CodesItem[]; total: number }>("/admin/platform/gen/list", {
    params,
  });
}

// 获取配置详情
export async function getGenDetailApi(id: number) {
  return requestClient.get<GenApi.CodesDetail>("/admin/platform/gen/detail", {
    params: { id },
  });
}

// 保存配置
export async function editGenCodesApi(data: GenApi.EditParams) {
  return requestClient.post<{ id: number }>("/admin/platform/gen/edit", data);
}

// 删除配置
export async function deleteGenCodesApi(ids: number[]) {
  return requestClient.post("/admin/platform/gen/delete", { ids });
}

// 同步字段
export async function syncGenColumnsApi(id: number, reset = false) {
  return requestClient.post("/admin/platform/gen/sync-columns", { id, reset });
}

// 预览代码
export async function previewGenCodeApi(id: number) {
  return requestClient.get<{ files: GenApi.PreviewFile[] }>("/admin/platform/gen/preview", {
    params: { id },
  });
}

// 执行生成
export async function executeGenCodeApi(id: number) {
  return requestClient.post<{ files: string[] }>("/admin/platform/gen/execute", { id });
}

// 获取选项数据
export async function getGenSelectsApi() {
  return requestClient.get<GenApi.SelectsData>("/admin/platform/gen/selects");
}
```

- [ ] **Step 2: 提交**

```bash
git add apps/web-antd/src/api/dev/gen.ts
git commit -m "feat(gen): 重写前端代码生成 API 层"
```

---

### Task 14: 列表页重写

**Files:**

- Modify: `apps/web-antd/src/views/dev/gen/index.vue` (全部重写)

- [ ] **Step 1: 重写 index.vue**

实现以下功能：

**搜索区域**：

- 生成类型下拉（从 selects API 获取 genTypes）
- 实体命名输入框
- 生成状态下拉（全部/-1, 未生成/0, 已生成/1）
- 查询/重置按钮

**表格**：

- 列：ID、生成类型（用 Tag 显示类型名）、数据库表（tableName）、实体命名（varName）、生成名称（businessName）、生成状态（Tag：蓝色=未生成、绿色=已生成）、创建时间、操作
- 操作列：生成配置（跳转 `/dev/gen/config/${record.id}`）、删除

**立即生成弹窗**（Modal）：

- 生成类型下拉
- 数据库表下拉（调用 getGenTableListApi，显示 `tableName (tableComment)`）
- 选择表后自动推断：模块名称（取表名前缀，如 `sys_user` → `system`）、业务名称（取表注释）、实体命名（SnakeToPascal(tableName)）
- 模块名称输入框
- 业务名称输入框
- 实体命名输入框
- 「生成配置」按钮：调用 editGenCodesApi → 用返回的 ID 跳转到 config 页

**操作按钮**：

- 「立即生成」主按钮
- 「批量删除」按钮

页面加载时调用 `getGenSelectsApi` 获取选项数据缓存。

- [ ] **Step 2: 删除旧 edit.vue**

删除 `apps/web-antd/src/views/dev/gen/edit.vue`。

- [ ] **Step 3: 提交**

```bash
git add apps/web-antd/src/views/dev/gen/index.vue
git rm apps/web-antd/src/views/dev/gen/edit.vue
git commit -m "feat(gen): 重写代码生成列表页"
```

---

## Chunk 5: 前端生成配置页 + 路由

### Task 15: 添加路由

**Files:**

- Modify: `apps/web-antd/src/router/routes/modules/dev.ts`

- [ ] **Step 1: 添加 config 路由**

```typescript
import type { RouteRecordRaw } from "vue-router";

const routes: RouteRecordRaw[] = [
  {
    meta: {
      icon: "lucide:code",
      order: 30,
      title: "开发工具",
    },
    name: "DevTools",
    path: "/dev",
    children: [
      {
        name: "CodeGenerator",
        path: "/dev/gen",
        component: () => import("#/views/dev/gen/index.vue"),
        meta: { icon: "lucide:file-code", title: "代码生成" },
      },
      {
        name: "GenConfig",
        path: "/dev/gen/config/:id",
        component: () => import("#/views/dev/gen/config.vue"),
        meta: {
          activePath: "/dev/gen",
          hideInMenu: true,
          title: "生成配置",
        },
      },
    ],
  },
];

export default routes;
```

- [ ] **Step 2: 提交**

```bash
git add apps/web-antd/src/router/routes/modules/dev.ts
git commit -m "feat(gen): 添加生成配置页路由"
```

---

### Task 16: 生成配置页 — 基本框架

**Files:**

- Create: `apps/web-antd/src/views/dev/gen/config.vue`

- [ ] **Step 1: 创建 config.vue 基本框架**

页面结构：

```
顶部操作栏：
  左侧：返回列表按钮
  右侧：预览代码 | 提交生成 | 仅保存配置

Tabs：
  Tab 1: 基本信息
  Tab 2: 主表字段
```

实现：

- `onMounted` 时根据路由 `:id` 调用 `getGenDetailApi` 加载配置
- 同时调用 `getGenSelectsApi` 加载下拉选项
- 保存配置调用 `editGenCodesApi`
- 预览代码调用 `previewGenCodeApi` 并在 Modal（宽 900px）中用 `a-tabs` 展示各文件，代码展示使用 `<pre><code>` 标签（与现有实现一致，不引入额外高亮库）
- 提交生成调用 `executeGenCodeApi`

- [ ] **Step 2: 提交**

```bash
git add apps/web-antd/src/views/dev/gen/config.vue
git commit -m "feat(gen): 创建生成配置页基本框架"
```

---

### Task 17: 生成配置页 — Tab 1 基本信息

**Files:**

- Modify: `apps/web-antd/src/views/dev/gen/config.vue`

- [ ] **Step 1: 实现基本信息 Tab**

**基本设置**（`a-row` + `a-col :span="6"` 四列布局）：

- 生成类型：`a-select`，选项从 selects.genTypes
- 实体命名：`a-input`
- 数据库：`a-input` disabled，显示 dbName
- 数据库表：`a-input` disabled，显示 `tableName (tableComment)`

**树表配置**（`v-if="formData.genType === 11"`）：

- 树名称字段：`a-select`，选项从 masterColumns 的 name 列表生成
- 树表格样式：`a-radio-group`，1=普通树表格 2=选项式树表

**表格头部按钮组**（`a-checkbox-group`）：

- 选项 value: `["add", "batchDel", "export"]`

**表格列操作**（`a-checkbox-group`）：

- 选项 value: `["edit", "status", "del", "detail", "check", "skipAuth"]`

**高级设置**（`a-checkbox-group`）：

- 选项 value: `["genMenuPermissions", "runDao", "runService", "genFuncDict", "forcedCover"]`

**表单布局**（`a-row` + `a-col :span="12"` 两列布局）：

- 表单栅格列数：`a-select`，选项 1/2/3/4，对应 `options.presetStep.formGridCols`，控制生成代码中编辑表单的列数

**菜单配置**（`a-row` + `a-col :span="6"` 四列布局）：

- 上级菜单：`a-tree-select`，数据从菜单 API 获取（`getMenuListApi`）
- 菜单名称：`a-input`
- 菜单图标：`a-input`（简化版，后续可换图标选择器）
- 菜单排序：`a-input-number`

- [ ] **Step 2: 提交**

```bash
git add apps/web-antd/src/views/dev/gen/config.vue
git commit -m "feat(gen): 实现生成配置页基本信息 Tab"
```

---

### Task 18: 生成配置页 — Tab 2 主表字段

**Files:**

- Modify: `apps/web-antd/src/views/dev/gen/config.vue`

- [ ] **Step 1: 实现主表字段 Tab**

**顶部按钮**：

- 重置字段：`a-button` danger，确认后调用 `syncGenColumnsApi(id, true)`，刷新数据
- 同步字段：`a-button`，调用 `syncGenColumnsApi(id, false)`，刷新数据
- 移动字段：通过表格行上下移动按钮实现排序（在操作列添加上移/下移按钮，交换 masterColumns 数组中的元素位置和 id 序号）

**可编辑表格**（`a-table` + `:data-source="formData.masterColumns"`）：

每列使用 `bodyCell` 插槽渲染编辑组件：

| 列           | 渲染方式                                                                                                             |
| ------------ | -------------------------------------------------------------------------------------------------------------------- |
| name         | 纯文本 `{{ record.name }}`                                                                                           |
| dc           | `<a-input v-model:value="record.dc" size="small" />`                                                                 |
| isEdit       | `<a-checkbox v-model:checked="record.isEdit" />`                                                                     |
| required     | `<a-checkbox v-model:checked="record.required" />`                                                                   |
| unique       | `<a-checkbox v-model:checked="record.unique" />`                                                                     |
| formMode     | `<a-select v-model:value="record.formMode" :options="selects.formModes" size="small" style="width:100%" />`          |
| dictType     | `<a-select v-model:value="record.dictType" :options="dictTypeOptions" size="small" style="width:100%" allowClear />` |
| formRole     | `<a-select v-model:value="record.formRole" :options="selects.formRoles" size="small" style="width:100%" />`          |
| formGridSpan | `<a-select v-model:value="record.formGridSpan" size="small">` 选项 1/2                                               |
| isList       | `<a-checkbox v-model:checked="record.isList" />`                                                                     |
| isExport     | `<a-checkbox v-model:checked="record.isExport" />`                                                                   |
| isSort       | `<a-checkbox v-model:checked="record.isSort" />`                                                                     |
| isQuery      | `<a-checkbox v-model:checked="record.isQuery" />`                                                                    |
| queryWhere   | `<a-select v-model:value="record.queryWhere" :options="selects.queryWheres" size="small" style="width:100%" />`      |
| align        | `<a-select v-model:value="record.align" :options="selects.tableAligns" size="small" />`                              |
| width        | `<a-input-number v-model:value="record.width" size="small" :min="0" :max="2000" />`                                  |

dictTypeOptions 从 `selects.dictTypes` 构建，每项的 `value` 是字典类型字符串，`label` 是字典名称。添加一个空选项 `{value: '', label: '不绑定'}` 在最前面。

表格设置 `:scroll="{ x: 1800 }"` 支持横向滚动，`:pagination="false"` 不分页。

- [ ] **Step 2: 提交**

```bash
git add apps/web-antd/src/views/dev/gen/config.vue
git commit -m "feat(gen): 实现生成配置页主表字段 Tab"
```

---

## Chunk 6: 集成验证 + 清理

### Task 19: 前端编译验证

- [ ] **Step 1: TypeScript 类型检查**

Run: `pnpm check:type`
Expected: 无类型错误

- [ ] **Step 2: Lint 检查**

Run: `pnpm lint`
Expected: 无 lint 错误（或仅有无关警告）

- [ ] **Step 3: 修复问题（如有）并提交**

```bash
git add -A apps/web-antd/
git commit -m "fix(gen): 修复前端编译和 lint 问题"
```

---

### Task 20: 后端最终编译验证

- [ ] **Step 1: 编译验证**

Run: `cd apps/server && go build ./...`
Expected: 编译通过

- [ ] **Step 2: 检查未使用的导入和变量**

Run: `cd apps/server && go vet ./...`
Expected: 无问题

- [ ] **Step 3: 修复问题（如有）并提交**

```bash
git add -A apps/server/
git commit -m "fix(gen): 修复后端编译问题"
```

---

### Task 21: 最终提交

- [ ] **Step 1: 验证所有改动**

Run: `git status` 确认无遗漏文件。

- [ ] **Step 2: 确认文件清单**

后端改动文件：

- `apps/server/manifest/migrations/000007_gen_codes_v2.up.sql` — 新增
- `apps/server/manifest/migrations/000007_gen_codes_v2.down.sql` — 新增
- `apps/server/internal/consts/gen_codes.go` — 新增
- `apps/server/api/admin/v1/gen.go` — 重写
- `apps/server/internal/controller/admin/gen.go` — 重写
- `apps/server/internal/service/gen.go` — 重写
- `apps/server/internal/service/gen_column.go` — 新增
- `apps/server/hack/cli/parser/table_parser.go` — 增强
- `apps/server/hack/cli/generator/generator.go` — 增强
- `apps/server/hack/cli/tpl/` — 所有模板重写
- `apps/server/internal/cmd/cmd.go` — 修改

前端改动文件：

- `apps/web-antd/src/api/dev/gen.ts` — 重写
- `apps/web-antd/src/views/dev/gen/index.vue` — 重写
- `apps/web-antd/src/views/dev/gen/edit.vue` — 删除
- `apps/web-antd/src/views/dev/gen/config.vue` — 新增
- `apps/web-antd/src/router/routes/modules/dev.ts` — 修改
