# 数据库迁移文件

上线后对已有数据库的结构或内置数据改动写在这里，由 `vogo-server migrate` 按编号顺序执行。规则见
[数据库约束](../../../../../docs/database-development.md) 的「迁移」一节。

- 文件名 `NNNNN_说明.sql`：五位编号从 `00001` 起递增，说明只用小写字母、数字和下划线，例如 `00001_add_member_nickname.sql`。
- 每个文件在一个事务里执行，执行器负责开启和提交，文件里不写顶层 `BEGIN;`、`COMMIT;`、`ROLLBACK;`；
  不能放必须在事务外执行的语句（如 `CREATE INDEX CONCURRENTLY`）。
- 已发布的文件不再修改：执行器记录每个文件的 SHA-256，内容变了会拒绝执行。要改就写一个新编号的文件。
- 同一改动要同时写进 `public.sql` / `shared.sql`：空库初始化只执行这两个文件，然后把这里的全部文件记为已执行。
