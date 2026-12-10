# 项目文档

本项目自己的文档都放在 `docs/vogo/` 下。`docs` 里的其他内容是 Vben 框架自带的文档站（`docs/src/`、`docs/.vitepress/` 和包配置，包名 `@vben/docs`），属于上游内容，挪走或删除会和上游合并冲突，所以留在原处、一般不改。

## 目录

| 目录                        | 放什么                                                                                                                                                                                          |
| --------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [development/](development) | 开发规范和约定：写代码前按任务读，入口见根目录 [AGENTS.md](../../AGENTS.md)，索引见 [development/README.md](development/README.md)                                                              |
| [features/](features)       | 功能说明：现有功能怎么运作、边界和取舍，按模块分子目录，索引见 [features/README.md](features/README.md)                                                                                         |
| [design/](design)           | 设计方案：功能和重构的设计、取舍和决定，含字段权限的设计包（含原型页面）；文件名以日期开头，索引见 [design/README.md](design/README.md)，列出每篇现在实施到哪一步；其中的执行步骤不作为当前流程 |
| [history/](history)         | 某个时间点的评审、计划、验证和验收记录（含截图），内容不再随代码更新；文件名以日期开头，索引见 [history/README.md](history/README.md)                                                           |
| [generated/](generated)     | 工具生成的接口契约（含每个接口的权限码），不手改；生成命令和各列含义见 [generated/README.md](generated/README.md)                                                                               |

新文档按上表选目录：描述现行规则的放 `development/`，描述现有功能的放 `features/` 下对应模块的子目录并登记到它的索引，设计方案放 `design/`，文件名以日期开头并登记到它的索引，记录某次评审、验证或验收的放 `history/`，文件名以日期开头并登记到它的索引。
