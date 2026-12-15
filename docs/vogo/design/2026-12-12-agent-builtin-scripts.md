# Agent 内置脚本：Server 不下发命令和代码（2026-12-12）

Server 不能把命令或代码下发给 Agent 执行。要执行的脚本预先写好、提交到代码仓库，发布构建时编译进 Agent 程序；
Server 只下发「运行哪个脚本、用什么参数」，Agent 只运行程序里自带的脚本，并逐项校验 Server 发来的内容。

## 一、名词

| 名字 | 指什么 |
| --- | --- |
| 内置脚本 | 编译进 Agent 程序的脚本：Python 脚本（源码用 `embed` 编进程序）或 Go 脚本（登记的 Go 函数）。每个都有一份脚本说明。 |
| 脚本说明 | 脚本的名称、用途、参数清单（参数名、类型、是否必填、取值限制、说明）和超时上限，跟脚本放在一起。 |
| 启动命令 | Server 分配给 Agent 的一次执行：任务类型、脚本名称、参数值，以及这次执行的编号、租约和分片。 |
| 加密参数 | 任务配置里由填写的人勾选「加密」的参数值（例如密码），用信封加密存库。 |

## 二、决定

| 项 | 决定 | 来源 |
| --- | --- | --- |
| 脚本从哪来 | 预先开发、进代码仓库、发布构建时编译进 Agent 程序；Agent 不从磁盘或网络加载任何代码 | 用户定 |
| Server 下发什么 | 只下发启动命令：任务类型、脚本名称、参数值 | 用户定 |
| 支持的脚本 | 只有 Python 和 Go；删掉 `command`、`shell`、`nodejs`、`php`、`powershell` | 用户定 |
| Agent 过滤 | Agent 对 Server 下发的内容做白名单和参数校验 | 用户定 |
| 目录 | Python 脚本 `apps/agent/task/scripts/python/`，Go 脚本 `apps/agent/task/scripts/gotask/` | 用户定 |
| 敏感值 | 由填写任务参数的人逐个字段勾选是否加密；加密的值用信封加密存在任务配置里，执行时 Server 解密后随启动命令经 mTLS 下发，Agent 只放内存、不落盘、不进日志 | 用户定 |
| 执行记录 | 执行记录（任务快照）不存加密参数，明文、密文都不存，只记字段名 | 用户定 |
| 节点配置里的敏感配置 | 删掉（含租户自带云 KMS 密文）：每个任务一份配置、跟任务放在一起 | 用户定 |
| 执行目录 | 每次执行一个目录，跑完删除；Agent 启动时清理残留 | 用户定（我提的两种做法里选的） |
| HTTP 类型 | 保留：Agent 替 Server 发 HTTP 请求，不执行代码 | 我拟的，用户同意 |
| 权限 | 保留脚本任务权限码，管理 Python、Go 任务需要它；删掉「可信执行」开关 | 我拟的，用户同意 |
| 示例脚本 | Python、Go 各一个只回显参数的示例 | 我拟的，用户同意 |
| 内置脚本可用范围 | 默认全部可用；Agent 本地配置可以收窄，Server 不能放宽 | 我拟的，用户同意 |
| 参数传给脚本的方式 | 经标准输入的一份 JSON；不拼命令行、不放环境变量 | 我拟的，用户同意 |
| 脚本的环境变量 | 不继承 Agent 进程的环境，只给固定几项 | 我拟的，用户同意 |
| Agent 数据目录 | 发布构建固定为 `/data/vogo/agent`（Windows `C:\ProgramData\vogo\agent`），开发和测试为运行目录下的 `vogo/agent` | 我拟的，用户同意 |
| 租户自带 KMS | 任务的加密参数只用平台主密钥（信封加密），不支持租户自己的云 KMS | 我拟的，用户同意 |
| 本地运行 | `scripts/vogo/vogo.sh` 默认打包并一起运行 Server 和 Agent | 用户定 |
| 测试数据 | 全系统所有模块的测试数据一份 SQL，另一份 SQL 一次删掉测试数据 | 用户定 |
| HTTP 任务的加密参数 | 请求头也能逐个勾选加密，规则同脚本参数 | 我补的：节点配置的敏感配置删掉后，HTTP 任务的认证头需要同样的存法 |
| 脚本说明和参数校验 | 放在独立模块 `apps/agent/scriptspec`（`vogo-agent-scriptspec`），Agent 和 Server 共用同一套规则 | 我补的：两边各写一套会走样 |

## 三、内置脚本

- **Python**：`apps/agent/task/scripts/python/<名称>.py` 和同名的脚本说明 `<名称>.json`，用 `embed` 编进程序。
- **Go**：`apps/agent/task/scripts/gotask/<名称>.go`，在 `init` 里用 `scripts.RegisterGo` 登记一个函数和它的脚本说明，编进程序。
- 名称只能是小写字母开头的小写字母、数字、下划线，最长 64 个字符；同一种类型里不能重名，Python、Go 之间可以同名。
- 脚本说明：名称、用途、超时上限（0 表示只受 Agent 单次执行上限约束，最长 24 小时）、参数清单。参数有名称、类型
  （`string`、`integer`、`number`、`boolean`）、是否必填、说明，字符串可设最大长度（不写时 65536 个字符）、可选值、格式（正则，整串匹配），
  数字可设最小值、最大值。一个脚本最多 64 个参数。
- Agent 注册时报清单（类型、名称、说明、参数清单、Python 脚本内容的 SHA-256），最多 256 个；Server 按同一套规则校验后存进
  `agent_node.scripts`。
- 示例：`example_echo`（Python、Go 各一个），参数 `message`（必填）、`repeat`、`password`（演示加密参数）、`fail`。

## 四、启动命令和 Agent 的校验

启动命令：Python、Go 任务是 `{"script":"<名称>","params":{...},"secretParams":["<加密参数名>"]}`，HTTP 任务是
`{"url","method","headers","body","secretHeaders":["<加密请求头名>"]}`。加密参数的值已由 Server 解密放进 `params` 或 `headers`。

1. 任务类型只能是 `http`、`python`、`go`，且必须是本地配置里启用的。
2. 启动命令严格解码：未知字段、多余内容一律拒绝。
3. 脚本名称必须在程序内置清单里；本地配置 `scripts.enabled`（写法 `类型/名称`）不为空时还必须在其中，写了程序里没有的脚本时 Agent 不启动。
4. 参数逐项按脚本说明校验：没声明的参数拒绝；类型、必填、长度、取值范围、可选值、格式不符都拒绝。加密参数必须是声明过的字符串参数；
   加密请求头必须是这次的请求头。
5. 参数总大小沿用现有上限（单次载荷 4 MiB）。
6. Python：解释器路径必须是本地配置 `scripts.python.interpreter` 里的绝对路径（默认 `/usr/bin/python3`，不按 `PATH` 查找，
   启动和 `-health-check` 时找不到就报错），以 `-I -B` 运行；脚本写到这次执行目录下（权限 600）。标准输入是一份 JSON：
   `script`、`params`、`shard {index,total}`、`execution {executionId,jobId,attemptId,attemptNo}`、`workDir`、`stateDir`。
7. Go：在 Agent 进程里调用登记的函数，传入 `GoInput`（参数、执行目录、数据目录、分片、输出流）；函数异常（panic）按执行失败处理；
   超时或取消后再等 `handlers.killGrace`，仍不返回时按超时结算、放出执行槽位，之后的输出丢弃，执行目录等它返回后删除。
8. 环境变量只给 `PATH=/usr/local/bin:/usr/bin:/bin`、`LANG=C.UTF-8`、`TZ=UTC`，`HOME`、`TMPDIR` 指向这次的执行目录（Windows 给
   `SYSTEMROOT`、`PATH=%SYSTEMROOT%\System32` 和指向执行目录的 `USERPROFILE`、`TEMP`、`TMP`）。
9. 输出、日志和错误文字写进本地缓冲之前，把这次的加密参数值替换成 `******`；一个值被拆在两次输出之间也能遮住。HTTP 响应同样处理。
10. 沿用现有的超时、输出上限、并发上限；脚本说明的超时上限另外生效。远程配置只能在打包进程序的上限内收窄，`scripts` 不能远程修改。

## 五、Server

- 任务类型 `http`、`python`、`go`；Python、Go 任务的配置是「脚本名称 + 参数值」，每个参数值带「是否加密」，HTTP 任务的请求头同样。
- 存储：`job_definition.handler_params` 存不加密的配置和加密参数名（`secretParams`、`secretHeaders`），`job_definition.secret_params`
  存加密参数的值（用平台主密钥信封加密的 `{名称: 值}`，用途 `job_definition.secret_params`，绑定租户和任务编号；没有加密参数时存空对象，
  不需要主密钥）。保存接口的 `secretParams` 是 `[{name, value?}]`：带 `value` 用新值，不带沿用已保存的值，没列出的名字删掉。
  详情接口只返回已保存的加密参数名。改了加密参数的去向后，已保存的值不能沿用，必须重新填写（`job.secret_param_reenter`）。
  去向包括任务类型、运行环境、Agent 标签选择器（决定哪些 Agent 领到任务），Python、Go 任务还有脚本名和全部不加密的参数
  （参数里可能就有连接地址），HTTP 任务还有请求地址的协议、主机、端口；只改 HTTP 路径、查询参数不算。否则有编辑权限但不知道密钥的人，
  把地址改成自己的主机或让自己的 Agent 领到任务，就能拿到已保存的密钥。
- 建任务时只能从该运行环境里 Agent 报上来的清单选脚本（`GET /admin/job-center/environments/scripts`，权限同新增、编辑任务；
  同名脚本取最近注册的那份说明），参数按脚本说明填写，Server 先校验一遍。参与清单的是已通过审核的在线、离线、排空中节点。
- 执行快照只复制 `handler_params`，加密参数的值不进快照，明文、密文都不存。
- 分配执行时只发给清单里有这个脚本的 Agent（排队超时和认领共用这个条件）；认领前从当前任务配置里取加密参数、解密后放进启动命令。
  触发后改了密码，执行和重试用新值；任务被删除或加密参数被删掉、改名后取不到，这次尝试失败，原因 `job.reason_secret_params_unavailable`。
  分配时在尝试上记下 Agent 版本（`agent_version`）和 Python 脚本的内容摘要（`script_digest`）。
- 删掉节点配置的敏感配置（含测试接口）、租户 KMS 密文、配置通道推送密钥 `__vogoRuntimeSecrets`、可信执行开关
  （`agent_configuration.trusted_execution`）和五种旧类型的全部字段、校验、页面与文案；远程配置删掉 `handlers.allowedCommands`、
  `runtime.maxArguments`、`runtime.maxEnvironmentVariables`。
- 租户数据导出去掉 `job_definition.secret_params`。（原来还要在租户备份恢复到新租户时按新租户重新加密它；2026-12-15 维护人定备份只能恢复回原租户，这一步随恢复成新租户一起删除。）

## 六、Agent 数据目录

```
<数据根目录>/                    发布构建 /data/vogo/agent，开发和测试是运行目录下的 vogo/agent
├── machine-id                   同一台机器上各种 Agent 共用
└── task/
    ├── agent-id
    ├── credentials/             客户端证书、私钥、令牌
    ├── logs/
    ├── spool/                   日志的本地缓冲
    ├── completions/             完成记录的本地缓冲
    ├── workspace/<尝试编号>/     每次执行一个目录，跑完删除，Agent 启动时清理残留
    └── state/<类型>/<脚本名>/    需要跨次保留数据的脚本自己管理（Python、Go 可以同名，所以按类型分开）
```

数据根目录不能配置，内置基础配置里写了这些路径时 Agent 不启动。发布构建由 `scripts/vogo/vogo.sh` 用
`-ldflags "-X vogo-task-agent/internal/config.buildMode=release"` 标记；`vogo.sh` 默认的本地运行（`run`）不加这个标记，
数据在 `.dev/agents/vogo/agent`。

## 七、边界情况

| 情况 | 结果 |
| --- | --- |
| Server 发来程序里没有的脚本名 | 拒绝，执行失败 |
| Server 发来没声明的参数、类型不对 | 拒绝，执行失败 |
| 不同版本的 Agent 里同名脚本内容不同 | 都能执行；执行记录里记下实际运行的脚本摘要和 Agent 版本 |
| 环境里没有 Agent 报过某个脚本 | 建任务时选不到；已有任务分不出去，一直排队直到过期 |
| 触发后任务被删除 | 取不到加密参数，执行失败 |
| 脚本把密码打印出来 | 进本地缓冲前被替换成 `******`；脚本自己拼接、编码后再打印的无法识别 |
| 触发后任务的加密参数被删掉或改名 | 取不到，这次尝试失败 |
| Go 脚本不理会取消 | 超过 `handlers.killGrace` 按超时结算、放出槽位；函数的协程仍在跑，之后的输出丢弃 |
| Python 解释器不存在 | Agent 启动和 `-health-check` 失败；不需要 Python 时在 `handlers.enabled` 里去掉 `python` |

## 八、已知弱点

- Go 脚本在 Agent 进程里运行，能访问 Agent 进程的内存；靠代码评审把关。
- 参数是数据，但脚本自己处理参数有漏洞时仍可能被利用；脚本要自己校验参数。
- 输出掩码只能识别原样出现的加密参数值。
- 所有目标平台共用一份内置基础配置，Python 解释器默认 `/usr/bin/python3`；Windows 上要另配解释器路径或关掉 Python。
- 本地 `vogo.sh` 起的 Agent 不带一次性票据，首次接入是待审核，要在「Agent中心 / 节点管理」批准后才会领任务。
