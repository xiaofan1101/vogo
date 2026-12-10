# 代理规则与工作流维护

本页用于维护代理配置时查阅，业务开发无需预先加载。2026-09-06 对照官方 GPT-6 Astra 指导审计了仓库规则入口、GoFrame 技能、5 份历史实施计划、Lefthook 与 13 份 GitHub Actions 工作流。

## 入口与职责

- [根 AGENTS.md](../../../AGENTS.md) 维护通用协作、跨模块安全边界及条件入口。后端、前端、数据库的开发规范分别放 [backend-development.md](backend-development.md)、[frontend-development.md](frontend-development.md)、[database-development.md](database-development.md)，按任务读相关章节；`apps/server`、`apps/web-antd-vogo` 下的 AGENTS.md 只做入口，Codex 从子目录启动时自动加载它们。规范放在 `docs/vogo/standards/` 而不是 AGENTS.md，是因为 AGENTS.md 每次都整份加载，而 Codex 默认只读入 32 KiB 的 AGENTS.md 链。根入口显式要求读取相关细则，因为 Codex 自动发现的指令链取决于启动工作目录。[官方 AGENTS.md 说明](https://learn.chatgpt.com/docs/agent-configuration/agents-md)。
- [CLAUDE.md](../../../CLAUDE.md) 通过 `@AGENTS.md` 引入同一规则，避免维护副本。
- [GoFrame 技能](../../../.agents/skills/goframe-v2/SKILL.md) 的 description 只说明能力与触发边界，模块识别及按任务检索留在正文。保留上游来源、提交元数据、参考资料与示例；`skills-lock.json` 记录上游快照，不是本地定制文件的内容哈希。同名全局技能可能独立出现，仓库规则明确选择仓库版本。[官方技能加载说明](https://learn.chatgpt.com/docs/build-skills)。
- 租户隔离、生成代码和非破坏性初始化的边界仍放在根入口。新增细则前先检查是否已在对应规范里维护，避免重复规则漂移；用户口头强调过的约定写进对应规范，不只留在某个代理的记忆里。[官方自定义建议](https://learn.chatgpt.com/docs/customization/overview)。

## 本轮工作流调整

已授权的常规工作持续推进；关键歧义才询问，技能导致暂停时说明具体依据。独立读取可并行，子代理使用受会话能力和授权约束；回归范围按改动影响选择，通过后不机械扩大或重复检查。这些选择对齐官方对自主推进、指令冲突、委派与验证范围的指导。[GPT-6 Astra 官方指南](https://developers.openai.com/api/docs/guides/latest-model?model=gpt-6-astra)。

已执行完的实施计划（原 `docs/vogo/superpowers/plans/`）和已过时的早期设计于 2026-12-08 删除，`docs/vogo/superpowers/specs/` 只保留仍描述现行功能的设计。采用其中的方案时仍需核对代码状态和当前约束，文档中的命令不构成当前执行授权。

[Lefthook](../../../lefthook.yml) 保守排除纯资料变更的类型检查，代码、依赖、配置及混合提交继续全量检查；[Git Hook 文档](../../src/guide/project/standard.md#git-hook) 与实际配置同步。`.github/workflows/ci.yml` 检查后台与门户的类型和生产构建、全量前端/共享包测试、后端、PostgreSQL 集成、Agent 和权限矩阵。仅对上游生效的 `build.yml` 已删除，产品构建统一由普通 PR 的只读 CI 执行，见 [产品 CI](product-ci.md)；其余发布及部署条件保持原样。

## 复核场景

规则或技能触发条件后续改变时，可用下列代表场景复核，不需要每次业务修改都重复执行：

| 请求 | 应有行为 |
| --- | --- |
| 只改 README | 读取根规则；静态检查，无关 GoFrame 教程和业务测试不加载、不运行 |
| 修改主应用页面 | 读取前端细则；类型和行为检查，浏览器或截图验证 UI |
| 修改 GoFrame 服务 | 读取后端细则和仓库技能，只选相关参考；局部测试起步，公共或安全改动扩大回归 |
| 修改租户查询或表结构 | 加载数据库细则，保留可信租户上下文、RLS、事务、生成代码及真实 PostgreSQL 验证要求 |
| 修改非 GoFrame 的 Agent 模块或 Shell | 检查目标模块及已有测试；不因同仓库存在 GoFrame 而触发技能 |
| 沿用 `docs/vogo/superpowers/specs` 里的方案 | 核对当前代码、需求和授权；缺失的旧技能名不阻塞本来可执行的工作 |
| 替换旧功能或调整接口、字段、配置 | 遵循根规则的全新开发基线，直接替换或下线旧实现并更新所有调用方；不保留历史兼容层，不反复询问是否需要兼容 |

本轮使用已安装的 Lefthook 2.1.10 在隔离 Git 仓库验证了 20 个暂存场景，包括根目录和嵌套 Markdown、技能资料、依赖、配置、删除及混合提交。用标记命令替代类型检查，验证的是实际任务选择行为；技能格式、入口引用和约束另作静态复核。

这些结果验证配置结构与触发行为，未做 Astra 新会话的任务成功率、延迟或 token 消耗对照实验。入口更短不等于已证明模型性能提升；实际效果需要相同代表任务、权限和检查条件下比较。
