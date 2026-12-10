# 项目文档

本项目自己的文档都放在 `docs/vogo/` 下。`docs` 里的其他内容是 Vben 框架自带的文档站（`docs/src/`、`docs/.vitepress/` 和包配置，包名 `@vben/docs`），属于上游内容，挪走或删除会和上游合并冲突，所以留在原处、一般不改。

## 目录

| 目录                                    | 放什么                                                                                                                                |
| --------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------- |
| [development/](development)             | 开发规范和约定：写代码前按任务读。入口见根目录 [AGENTS.md](../../AGENTS.md)                                                           |
| [features/](features)                   | 功能说明：现有功能怎么运作、边界和取舍，按模块分子目录，索引见 [features/README.md](features/README.md)                               |
| [design/](design)                       | 设计稿和原型：字段权限的设计包（含原型页面）、会员第三方登录的完整目标设计（尚未全部实现）                                            |
| [superpowers/specs/](superpowers/specs) | 按日期命名的设计方案；其中的执行步骤不作为当前流程                                                                                    |
| [history/](history)                     | 某个时间点的评审、计划、验证和验收记录（含截图），内容不再随代码更新；文件名以日期开头，索引见 [history/README.md](history/README.md) |
| [generated/](generated)                 | 工具生成的接口契约、OpenAPI 和权限表，不手改（生成命令见[后端开发规范](development/backend.md)）                                      |

新文档按上表选目录：描述现行规则的放 `development/`，描述现有功能的放 `features/` 下对应模块的子目录并登记到它的索引，还没实现或只是方案的设计放 `design/` 或 `superpowers/specs/`，记录某次评审、验证或验收的放 `history/`，文件名以日期开头并登记到它的索引。
