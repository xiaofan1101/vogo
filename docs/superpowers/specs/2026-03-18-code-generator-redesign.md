# 代码生成器重构设计文档

## 概述

重构代码生成功能，对标 HotGo 的代码生成器体验。核心能力：选择数据库表 → 智能推断字段配置 → 可视化配置每个字段的表单组件/查询方式/列表展示 → 预览/生成前后端 CRUD 代码。

**破坏性变更说明**：本次重构将 DROP 并重建 `shared.gen_codes` 表，现有的代码生成配置数据将丢失。由于现有功能基本未使用（前端页面仅为骨架），这是可接受的。`gen_type` 从 `1=单表 2=树表` 改为 `10=增删改查 11=关系树`（对齐 HotGo）。

## 数据模型

### gen_codes 表（PostgreSQL，重建）

迁移文件：`apps/server/manifest/migrations/000007_gen_codes_v2.up.sql`

```sql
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
COMMENT ON COLUMN shared.gen_codes.gen_template IS '生成模板: 0=default（预留扩展，当前仅使用 0）';
COMMENT ON COLUMN shared.gen_codes.var_name IS '实体命名(PascalCase)';
COMMENT ON COLUMN shared.gen_codes.options IS '配置选项JSON(按钮组/列操作/高级设置/菜单)';
COMMENT ON COLUMN shared.gen_codes.db_name IS '数据库配置名称';
COMMENT ON COLUMN shared.gen_codes.table_name IS '数据库表名';
COMMENT ON COLUMN shared.gen_codes.table_comment IS '表注释';
COMMENT ON COLUMN shared.gen_codes.module_name IS '模块名称';
COMMENT ON COLUMN shared.gen_codes.business_name IS '业务名称(中文)';
COMMENT ON COLUMN shared.gen_codes.schema_name IS 'Schema名称';
COMMENT ON COLUMN shared.gen_codes.master_columns IS '主表字段配置JSON数组';
COMMENT ON COLUMN shared.gen_codes.gen_status IS '生成状态: 0=未生成 1=已生成';
```

回滚文件：`apps/server/manifest/migrations/000007_gen_codes_v2.down.sql`

```sql
DROP TABLE IF EXISTS shared.gen_codes;
-- 旧表结构在 000006 中，回滚需重新运行 000006
```

### 常量定义

```go
// 生成类型
const (
    GenTypeCrud = 10 // 增删改查列表
    GenTypeTree = 11 // 关系树列表
)

// 生成模板（预留，当前仅 default）
const (
    GenTemplateDefault = 0
)
```

### options JSONB 结构

```json
{
  "tree": {
    "titleColumn": "title",
    "styleType": 1
  },
  "headOps": ["add", "batchDel", "export"],
  "columnOps": ["edit", "del", "status", "check", "detail"],
  "autoOps": ["genMenuPermissions", "runDao", "runService", "genFuncDict", "forcedCover"],
  "menu": {
    "pid": 0,
    "icon": "",
    "name": "",
    "sort": 100
  },
  "presetStep": {
    "formGridCols": 2
  }
}
```

### master_columns JSONB 结构（对齐 HotGo GenCodesColumn）

每个元素：

```json
{
  "id": 1,
  "name": "title",
  "dc": "标题",
  "dataType": "varchar",
  "sqlType": "varchar(255)",
  "length": 255,
  "isAllowNull": "YES",
  "defaultValue": "",
  "index": "",
  "extra": "",
  "goName": "Title",
  "goType": "string",
  "tsName": "title",
  "tsType": "string",
  "isEdit": true,
  "required": true,
  "unique": false,
  "formMode": "Input",
  "formRole": "none",
  "formGridSpan": 2,
  "dictType": 0,
  "isList": true,
  "isExport": true,
  "isSort": false,
  "isQuery": true,
  "queryWhere": "LIKE %...%",
  "align": "left",
  "width": 100
}
```

**`dictType` 字段说明**：值为 0 表示不绑定字典。非零值为字典类型的字符串标识（如 `"sys_common_status"`），前端在 selects API 中获取所有可用的字典类型列表。实际上 `dictType` 在 JSON 中存储为字符串（字典类型的 `dictType` 字段值），显示时使用字典标签。值为 `0` 或空字符串 `""` 均表示不绑定。

## 后端 API

### 接口清单

| 接口     | 方法 | 路径                      | 说明                                                   |
| -------- | ---- | ------------------------- | ------------------------------------------------------ |
| 表列表   | GET  | `/admin/platform/gen/table/list`   | 获取未导入的数据库表（已有，保持不变）                 |
| 列信息   | GET  | `/admin/platform/gen/column/list`  | 获取表的列信息（已有，保持不变）                       |
| 配置列表 | GET  | `/admin/platform/gen/list`         | 分页查询（增强：增加 genType/genStatus 筛选）          |
| 配置详情 | GET  | `/admin/platform/gen/detail`       | **新增**：按 ID 获取完整配置含 options + masterColumns |
| 保存配置 | POST | `/admin/platform/gen/edit`         | 增强：接收完整 options/masterColumns，返回 ID          |
| 删除配置 | POST | `/admin/platform/gen/delete`       | 已有，保持不变                                         |
| 同步字段 | POST | `/admin/platform/gen/sync-columns` | **新增**：重新读取表结构合并到已有配置                 |
| 预览代码 | GET  | `/admin/platform/gen/preview`      | 增强：基于配置 ID 预览                                 |
| 执行生成 | POST | `/admin/platform/gen/execute`      | 增强：基于配置 ID 生成                                 |
| 选项数据 | GET  | `/admin/platform/gen/selects`      | **新增**：返回所有下拉选项                             |

### API 定义

#### GenDetailReq/Res

```go
type GenDetailReq struct {
    g.Meta `path:"/detail" method:"get" tags:"代码生成" summary:"获取生成配置详情"`
    Id     int64 `json:"id" v:"required#ID不能为空"`
}

type GenDetailRes struct {
    Id            int64       `json:"id"`
    GenType       int         `json:"genType"`
    GenTemplate   int         `json:"genTemplate"`
    VarName       string      `json:"varName"`
    Options       *gjson.Json `json:"options"`
    DbName        string      `json:"dbName"`
    TableName     string      `json:"tableName"`
    TableComment  string      `json:"tableComment"`
    ModuleName    string      `json:"moduleName"`
    BusinessName  string      `json:"businessName"`
    SchemaName    string      `json:"schemaName"`
    MasterColumns *gjson.Json `json:"masterColumns"`
    GenStatus     int         `json:"genStatus"`
    CreatedAt     string      `json:"createdAt"`
}
```

#### GenSyncColumnsReq/Res

```go
type GenSyncColumnsReq struct {
    g.Meta `path:"/sync-columns" method:"post" tags:"代码生成" summary:"同步表字段"`
    Id     int64 `json:"id" v:"required#ID不能为空"`
}

type GenSyncColumnsRes struct{}
```

#### GenSelectsReq/Res

```go
type GenSelectsReq struct {
    g.Meta `path:"/selects" method:"get" tags:"代码生成" summary:"获取选项数据"`
}

type GenSelectOption struct {
    Value interface{} `json:"value"`
    Label string      `json:"label"`
}

type GenSelectsRes struct {
    GenTypes    []GenSelectOption `json:"genTypes"`
    FormModes   []GenSelectOption `json:"formModes"`
    FormRoles   []GenSelectOption `json:"formRoles"`
    QueryWheres []GenSelectOption `json:"queryWheres"`
    TableAligns []GenSelectOption `json:"tableAligns"`
    DictTypes   []GenSelectOption `json:"dictTypes"`
}
```

`DictTypes` 的 `Value` 为字典类型的 `dict_type` 字符串值（如 `"sys_common_status"`），`Label` 为字典类型名称（如 `"通用状态"`）。数据从 `shared.sys_dict_type` 表实时查询。

#### GenCodesEditReq/Res（增强）

```go
type GenCodesEditReq struct {
    g.Meta        `path:"/edit" method:"post" tags:"代码生成" summary:"保存生成配置"`
    Id            int64  `json:"id"`
    GenType       int    `json:"genType" v:"required#生成类型不能为空"`
    GenTemplate   int    `json:"genTemplate"`
    VarName       string `json:"varName" v:"required#实体命名不能为空"`
    DbName        string `json:"dbName" d:"default"`
    TableName     string `json:"tableName" v:"required#表名不能为空"`
    TableComment  string `json:"tableComment"`
    ModuleName    string `json:"moduleName" v:"required#模块名不能为空"`
    BusinessName  string `json:"businessName" v:"required#业务名称不能为空"`
    SchemaName    string `json:"schemaName" d:"shared"`
    Options       string `json:"options"`
    MasterColumns string `json:"masterColumns"`
    Remark        string `json:"remark"`
}

// GenCodesEditRes 返回记录 ID，新建时前端需要此 ID 跳转到配置页
type GenCodesEditRes struct {
    Id int64 `json:"id"`
}
```

**Options/MasterColumns 类型说明**：输入为 `string`（JSON 字符串），输出（在 DetailRes 中）为 `*gjson.Json`。后端在保存前会校验 JSON 格式合法性，非法 JSON 返回错误。

**创建时自动推断**：当 `Id=0`（新建）且 `MasterColumns` 为空时，后端自动读取数据库表结构并运行智能推断逻辑填充 `masterColumns`。

**VarName 后端兜底**：如果前端未传 `VarName`，后端根据 `TableName` 自动转换为 PascalCase（如 `sys_user` → `SysUser`）。

#### GenCodesListReq（增强）

```go
type GenCodesListReq struct {
    g.Meta    `path:"/list" method:"get" tags:"代码生成" summary:"生成配置列表"`
    Page      int    `json:"page" d:"1" v:"min:1"`
    PageSize  int    `json:"pageSize" d:"10" v:"min:1|max:100"`
    GenType   int    `json:"genType"`
    VarName   string `json:"varName"`
    GenStatus int    `json:"genStatus" d:"-1"`
}
```

`GenStatus` 默认 `-1` 表示不过滤（查询所有状态）。`0`=未生成，`1`=已生成。后端仅当 `GenStatus >= 0` 时才加入 WHERE 条件。

#### GenCodesItem（增强）

```go
type GenCodesItem struct {
    Id           int64  `json:"id"`
    GenType      int    `json:"genType"`
    GenTemplate  int    `json:"genTemplate"`
    VarName      string `json:"varName"`
    DbName       string `json:"dbName"`
    TableName    string `json:"tableName"`
    TableComment string `json:"tableComment"`
    ModuleName   string `json:"moduleName"`
    BusinessName string `json:"businessName"`
    GenStatus    int    `json:"genStatus"`
    CreatedAt    string `json:"createdAt"`
}
```

#### GenPreviewReq/GenExecuteReq（改为基于 ID）

```go
type GenPreviewReq struct {
    g.Meta `path:"/preview" method:"get" tags:"代码生成" summary:"预览生成代码"`
    Id     int64 `json:"id" v:"required#ID不能为空"`
}

type GenExecuteReq struct {
    g.Meta `path:"/execute" method:"post" tags:"代码生成" summary:"执行代码生成"`
    Id     int64 `json:"id" v:"required#ID不能为空"`
}
```

### 智能推断逻辑

导入表时后端自动推断字段配置默认值：

| 条件                             | formMode                            | formGridSpan | queryWhere | isEdit | isList | isQuery | isSort |
| -------------------------------- | ----------------------------------- | ------------ | ---------- | ------ | ------ | ------- | ------ |
| 主键 (id)                        | InputNumber                         | 1            | =          | false  | true   | false   | true   |
| varchar/text 短 (≤500)           | Input                               | 2            | LIKE %...% | true   | true   | true    | false  |
| text 长 (>500)                   | InputTextarea                       | 2            | —          | true   | false  | false   | false  |
| int/bigint                       | InputNumber                         | 1            | =          | true   | true   | false   | false  |
| smallint + 名含 status           | Select + dictType="sys_common_status" | 1            | =          | false  | true   | true    | false  |
| boolean                          | Switch                              | 1            | =          | true   | true   | false   | false  |
| timestamp/datetime               | Time                                | 1            | BETWEEN    | false  | true   | false   | false  |
| 名含 image/avatar/logo           | UploadImage                         | 1            | —          | true   | true   | false   | false  |
| 名含 file/attach                 | UploadFile                          | 1            | —          | true   | false  | false   | false  |
| 名含 content/body                | InputEditor                         | 2            | —          | true   | false  | false   | false  |
| 名含 pid/parent_id               | InputNumber（树表时→PidTreeSelect） | 2            | =          | true   | false  | false   | false  |
| created_at                       | TimeRange                           | 1            | BETWEEN    | false  | true   | true    | false  |
| updated_at                       | Time                                | 1            | —          | false  | false  | false   | false  |
| deleted_at                       | Time                                | 1            | —          | false  | false  | false   | false  |
| created_by/updated_by/deleted_by | InputNumber                         | 1            | —          | false  | false  | false   | false  |
| tenant_id                        | —                                   | 1            | —          | false  | false  | false   | false  |
| sort                             | InputNumber                         | 1            | =          | true   | true   | false   | true   |
| remark                           | InputTextarea                       | 2            | —          | true   | false  | false   | false  |

**默认值规则**：

- `formRole`：默认 `"none"`
- `align`：默认 `"left"`
- `width`：默认 `100`，`InputTextarea`/`InputEditor` 类型默认 `300`，时间类型默认 `180`
- `isExport`：与 `isList` 默认值一致
- `dictType`：默认 `0`（不绑定），仅 status 字段自动绑定 `"sys_common_status"`
- `unique`：默认 `false`

### 同步字段逻辑

`sync-columns` 接口的合并规则：

1. 重新读取数据库表结构获取最新列信息
2. **新增的列**：按智能推断规则生成默认配置，追加到 masterColumns 末尾
3. **已删除的列**：从 masterColumns 中移除
4. **已有的列**：保留用户已配置的自定义属性不变，但更新数据库元信息（dataType/sqlType/length/isAllowNull/defaultValue）
5. **表不存在时**：返回错误 "数据库表不存在，无法同步字段"

### 重置字段逻辑

"重置字段"操作由后端处理：调用 `sync-columns` 接口，但传入 `reset=true` 参数，后端会清空已有 masterColumns 并重新运行完整的智能推断逻辑。

```go
type GenSyncColumnsReq struct {
    g.Meta `path:"/sync-columns" method:"post" tags:"代码生成" summary:"同步表字段"`
    Id     int64 `json:"id" v:"required#ID不能为空"`
    Reset  bool  `json:"reset"` // true=重置为默认推断值，false=合并同步
}
```

## 前端页面

### 路由

```
/dev/gen                    → 列表页 (index.vue)
/dev/gen/config/:id         → 生成配置页 (config.vue)
```

### 列表页 (index.vue) 改造

**搜索区域**：

- 生成类型（下拉：全部/增删改查/关系树）
- 实体命名（输入框）
- 生成状态（下拉：全部/未生成/已生成）
- 查询 + 重置按钮

**操作按钮**：

- 「立即生成」按钮 → 打开弹窗
- 「批量删除」按钮

**表格列**：

- ID
- 生成类型（标签显示类型名+模板名）
- 数据库表（dbName + tableName）
- 实体命名（varName）
- 生成名称（businessName）
- 生成状态（标签：未生成/已生成）
- 创建时间
- 操作：生成配置（跳转 config 页）| 删除

**立即生成弹窗**：

- 生成类型（下拉）
- 数据库表（下拉，从 table/list 获取，显示 tableName + tableComment）
- 模块名称（输入框）
- 业务名称（输入框）
- 实体命名（输入框，根据表名自动推断 PascalCase，用户可修改）
- 「生成配置」按钮 → 调用 edit API 创建配置（后端自动推断字段，返回 ID）→ 使用返回的 ID 跳转到 `/dev/gen/config/:id`

**db_name 处理**：当前仅支持单数据库，"立即生成"弹窗不显示数据库选择，默认传 `"default"`。后续扩展多数据库时再添加选择器。

### 生成配置页 (config.vue) — 新页面

**顶部按钮栏**：返回列表 | 预览代码 | 提交生成 | 仅保存配置

#### Tab 1: 基本信息

**基本设置**（一行四列布局）：

- 生成类型（下拉）
- 实体命名（输入框）
- 数据库（只读，显示 dbName）
- 数据库表（只读，显示 tableName + tableComment）

**树表配置**（仅 genType=11 时显示）：

- 树名称字段（下拉，从 masterColumns 中选择列）
- 树表格样式（单选：普通树表格 / 选项式树表）

**表格头部按钮组**（勾选框组）：

- 新增表单按钮 (add)
- 批量删除按钮 (batchDel)
- 导出按钮 (export)

**表格列操作**（勾选框组）：

- 编辑 (edit)
- 状态修改 (status)
- 删除 (del)
- 详情页 (detail)
- 开启勾选列 (check)
- 不过滤权限 (skipAuth)

**高级设置**（勾选框组）：

- 生成菜单权限 (genMenuPermissions)
- 生成前运行 gf gen dao (runDao)
- 生成后运行 gf gen service (runService)
- 生成字典选项 (genFuncDict)
- 强制覆盖 (forcedCover)

**菜单配置**（一行四列布局）：

- 上级菜单（树型下拉，从菜单 API 获取）
- 菜单名称（输入框，默认=businessName）
- 菜单图标（图标选择器或输入框）
- 菜单排序（数字输入）

#### Tab 2: 主表字段

**顶部按钮**：

- 重置字段（调用 sync-columns API，reset=true，恢复到初始推断值）
- 同步字段（调用 sync-columns API，reset=false，从数据库重新读取并合并）
- 移动字段（拖拽排序）

**可编辑表格**（每行一个字段）：

| 列       | 组件类型     | 字段                                     | 宽度 |
| -------- | ------------ | ---------------------------------------- | ---- |
| 字段列名 | 文本（只读） | name                                     | 120  |
| 字段描述 | 输入框       | dc                                       | 100  |
| 编辑     | 勾选框       | isEdit                                   | 50   |
| 必填     | 勾选框       | required                                 | 50   |
| 唯一     | 勾选框       | unique                                   | 50   |
| 表单组件 | 下拉框       | formMode                                 | 140  |
| 绑定字典 | 下拉框       | dictType（从 selects API 获取字典类型）  | 120  |
| 验证规则 | 下拉框       | formRole                                 | 100  |
| 栅格     | 下拉框       | formGridSpan (1=占一列位置 2=占两列位置) | 80   |
| 列表     | 勾选框       | isList                                   | 50   |
| 导出     | 勾选框       | isExport                                 | 50   |
| 排序     | 勾选框       | isSort                                   | 50   |
| 查询     | 勾选框       | isQuery                                  | 50   |
| 查询条件 | 下拉框       | queryWhere                               | 120  |
| 排列方式 | 下拉框       | align                                    | 80   |
| 列宽     | 数字输入     | width                                    | 80   |

所有下拉选项从 `/admin/platform/gen/selects` API 获取，字典类型从后端实时查询。

### 代码预览弹窗

与现有实现类似，但改为基于配置 ID 请求。使用 Tabs 展示各生成文件，支持代码高亮。

## 后端代码改动清单

### 文件改动

| 文件                                                           | 改动类型 | 说明                                 |
| -------------------------------------------------------------- | -------- | ------------------------------------ |
| `apps/server/manifest/migrations/000007_gen_codes_v2.up.sql`   | 新增     | 重建 gen_codes 表（含 RLS 策略）     |
| `apps/server/manifest/migrations/000007_gen_codes_v2.down.sql` | 新增     | 回滚脚本                             |
| `apps/server/api/admin/v1/gen.go`                              | 重写     | 新的 API 定义                        |
| `apps/server/internal/controller/admin/gen.go`                 | 重写     | 新增 Detail/SyncColumns/Selects 方法 |
| `apps/server/internal/service/gen.go`                          | 重写     | 完整业务逻辑                         |
| `apps/server/internal/consts/gen_codes.go`                     | 新增     | 生成类型/表单组件/查询方式等常量     |
| `apps/server/hack/cli/parser/table_parser.go`                  | 增强     | 返回 sqlType/length/index/extra      |
| `apps/server/hack/cli/generator/generator.go`                  | 增强     | 支持从 masterColumns 构建模板数据    |
| `apps/server/hack/cli/tpl/`                                    | 重写     | 所有模板文件适配新的数据结构         |
| `apps/server/internal/cmd/cmd.go`                              | 修改     | 注册新路由                           |

### 新增文件

| 文件                                         | 说明               |
| -------------------------------------------- | ------------------ |
| `apps/server/internal/service/gen_column.go` | 字段推断和同步逻辑 |

### 模板文件改动说明

现有模板 (`hack/cli/tpl/`) 使用简单的 `Columns`/`BizColumns` 列表。重构后模板将使用 `masterColumns` 中的丰富配置：

- **go/api.tpl**：根据每个字段的 `isEdit`/`isQuery`/`isList` 生成对应的 Req/Res 结构体字段
- **go/service.tpl**：根据 `queryWhere` 生成查询条件，根据 `isSort` 生成排序字段
- **frontend/antd/api.ts.tpl**：根据字段配置生成 TypeScript 类型定义
- **frontend/antd/index.vue.tpl**：根据 `isList`/`isQuery`/`formMode`/`dictType` 生成列表页
- **frontend/antd/edit.vue.tpl**：根据 `isEdit`/`formMode`/`required`/`dictType`/`formGridSpan` 生成表单

## 前端代码改动清单

### 文件改动

| 文件                                             | 改动类型 | 说明                  |
| ------------------------------------------------ | -------- | --------------------- |
| `apps/web-antd/src/api/dev/gen.ts`               | 重写     | 新的 API 类型和函数   |
| `apps/web-antd/src/views/dev/gen/index.vue`      | 重写     | 列表页 + 立即生成弹窗 |
| `apps/web-antd/src/views/dev/gen/edit.vue`       | 删除     | 由 config.vue 替代    |
| `apps/web-antd/src/router/routes/modules/dev.ts` | 修改     | 添加 config 路由      |

### 新增文件

| 文件                                         | 说明                              |
| -------------------------------------------- | --------------------------------- |
| `apps/web-antd/src/views/dev/gen/config.vue` | 生成配置页（基本信息 + 主表字段） |

## 关键设计决策

1. **字段配置存 JSON 而非独立表**：参考 HotGo 做法，master_columns 存为 JSONB 数组，避免额外关联查询，一次读取完整配置
2. **预览/生成基于 ID**：不再基于 tableName+module 参数，改为基于配置 ID，确保使用用户保存的配置
3. **智能推断在后端**：字段类型→表单组件的推断逻辑放在后端 service 层，便于复用
4. **选项数据 API 化**：表单组件列表、查询方式列表、字典类型列表全部通过 selects API 返回，前端不硬编码
5. **同步字段能力**：表结构变更后可重新同步，新增列补默认值、已删除列移除、已有列保留配置
6. **Edit 返回 ID**：新建配置时返回记录 ID，前端用于跳转到配置页
7. **破坏性迁移可接受**：现有 gen_codes 数据无实际使用价值，直接 DROP 重建
8. **RLS 安全策略保留**：新表 DDL 包含行级安全策略，保持多租户隔离
9. **gen_template 预留扩展**：当前仅使用 `0=default`，为后续多模板支持预留
10. **模板文件同步重写**：模板需要适配新的 masterColumns 数据结构，这是本次重构的核心工作之一
