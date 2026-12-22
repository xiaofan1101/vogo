# 开发规范

写代码前要读的规范和约定。按任务该读哪几篇，以根目录 [AGENTS.md](../../../AGENTS.md) 的「按任务加载」表为准；这里列出全部文档。

## 主规范

- [后端开发规范](backend.md)：`server` 的目录、分层、新模块写法、事务与权限、报错、日志、测试和检查清单
- [前端开发规范](frontend.md)：`web/apps/web-antd-vogo` 的页面与路由、API 文件、列表和编辑弹窗写法、权限、文字、测试和检查清单
- [数据库开发规范](database.md)：访问与安全、禁止外键、事务与幂等、表结构和建表模板、索引、Raw SQL 边界、初始化 SQL

## 细则

- [服务包边界](backend-service-boundaries.md)：`internal/service` 各子包管什么，`internal/library` 放哪些通用能力，代码生成器的位置
- [后台页面职责拆分](frontend-page-boundaries.md)：大页面怎么拆成页面和组件，附会员列表、Agent 配置两个实例
- [字典约定](dictionaries.md)：平台字典与租户字典、编码规则、内置字典和代码里怎么引用

## 工程与维护

- [web 目录与上游合并](upstream-merge.md)：`web/` 和仓库根各放什么，怎么合并上游 Vben
- [完整验证](full-verification.md)：全量检查有哪些、数据库测试怎么跑
- [代理规则与工作流维护](agent-instructions.md)：AGENTS.md、技能和工作流的分工，改规则后怎么复核

功能怎么运作看 [features](../features)，例如 [业务列表筛选](../features/system/list-filters.md) 的条件和查询语义。
