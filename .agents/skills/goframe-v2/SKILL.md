---
name: goframe-v2
description: "GoFrame v2 development skill. Use only when the target Go project uses or is explicitly adopting GoFrame v2: the nearest go.mod requires github.com/gogf/gf/v2, existing Go files import github.com/gogf/gf/v2 or any github.com/gogf/gf/v2/... component package, or the user asks to scaffold, migrate, or build with GoFrame. Trigger for GoFrame-backed Go work such as APIs/controllers/services, middleware, routing/config, ORM/DAO/DO/entity/database operations, gf CLI/codegen, HTTP/gRPC services, and microservice conventions. Do not trigger for generic Go projects without GoFrame evidence, frontend-only work, shell scripts, or unrelated infrastructure tasks."
license: Apache-2.0
metadata:
  upstream-repository: https://github.com/gogf/skills
  upstream-commit: 911705dce72b18a297781c8bd0c0004018cfd4fe
---

# GoFrame 开发

遵循项目的 `AGENTS.md` 及其按任务引用的规则。这里提供 GoFrame 用法；附带的通用教程和示例不替代项目的分层、租户、数据库方言或安全约束。

## 按任务选择资料

只读取当前任务需要的资料；已读且未变化的文件不重复读取。

| 当前任务 | 资料入口 |
| --- | --- |
| 调整模块目录或分层职责 | [工程目录设计](references/框架设计/工程开发设计/工程目录设计.md) |
| 新建 GoFrame 工程 | [项目创建](references/开发工具/项目创建-init.md)；仅在明确创建新工程时使用 `gf init` |
| 修改 API 定义或参数校验 | [API 定义](references/项目脚手架/接口开发/Step3%20-%20编写api接口定义.md) |
| 生成或更新 controller | [接口规范](references/开发工具/代码生成-gen/接口规范-gen%20ctrl.md) |
| 修改路由或中间件注册 | [配置与路由](references/项目脚手架/接口开发/Step6%20-%20配置与路由.md) |
| 表结构变化后生成 DAO | [数据规范](references/开发工具/代码生成-gen/数据规范-gen%20dao.md) |
| ORM 条件更新与可选字段 | [指针属性与 do 对象](references/核心组件/数据库ORM/ORM最佳实践/利用指针属性和do对象实现灵活的修改接口.md) |
| ORM 时间维护、软删除或恢复 | [时间维护配置](references/核心组件/数据库ORM/ORM链式操作/ORM链式操作-时间维护/ORM链式操作-时间维护.md)、[基本使用与 Unscoped](references/核心组件/数据库ORM/ORM链式操作/ORM链式操作-时间维护/时间维护-基本使用.md) |
| ORM 事务编排 | [闭包事务](references/核心组件/数据库ORM/ORM事务处理/ORM事务处理-闭包操作.md) |

其他组件先按名称搜索 `references/`；需要完整示例时再搜索 `examples/`。两个目录的 `README.MD` 是检索索引，可用 `rg` 搜索对应条目，无需整份加载。

## 使用边界

- `dao/do/entity` 由 `gf gen dao` 生成，不手工新增或修改其中的 Go 文件；表结构准备及生成流程遵循项目规则。
- 标准 ORM 写入使用生成的 `do` 对象，不用 `g.Map` 或 `map[string]interface{}` 代替；Raw SQL、迁移和备份恢复按项目明确允许的场景处理。
- DO 中未赋值的 `nil` 字段会被 ORM 忽略；明确写入 SQL NULL 时使用 `gdb.Raw("NULL")`。
- 自动时间维护已启用的常规 ORM 操作，通常无需重复设置时间字段或软删除条件。先核对字段配置及查询方式；`Unscoped`、关闭自动维护、Raw SQL、备份恢复或指定历史时间有各自语义，不能机械删除其显式时间或过滤逻辑。自动软删除过滤也不替代租户和权限条件。
- 错误处理沿用项目现有模式，需要补充堆栈时使用 `gerror`；代码风格跟随当前模块，不为套用示例重排无关代码。
