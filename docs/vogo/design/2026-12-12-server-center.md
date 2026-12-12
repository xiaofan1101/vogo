# Server 中心与本地主密钥同步（2026-12-12）

Server 多节点部署后，按节点看的状态和要做的事会越来越多，第一件就是本地主密钥：它只在每台 Server 节点的主密钥目录里，后台生成时只写进处理请求的那一台，别的节点没有。本文是「Server 中心 → 节点管理」第一版和本地主密钥同步的设计与实施记录。状态：**已实施（2026-12-12）**。

## 一、名词

| 名字 | 指什么 |
| --- | --- |
| Server 节点 | 一个运行中的 `vogo-server` 进程，在 `public.server_node` 里占一行。和「Agent 节点」（Agent 中心里一台 Agent，表 `shared.agent_node`）不是一回事，Agent 不参与本文的任何流程，也拿不到主密钥。 |
| 本地主密钥 | 加密主密钥的一种来源：32 字节随机数，存成 Server 节点主密钥目录 `<数据目录>/master-keys/` 里的一个文件（见 [信封加密设计](2026-12-06-envelope-encryption.md)「主密钥配置」）。另一种来源是外部 KMS，用 KMS 时 Server 节点不需要主密钥文件。 |
| 同步 | 管理员手动把一把本地主密钥从持有它的 Server 节点复制到缺它的在线 Server 节点。主密钥内容不经过浏览器，也不存数据库、Redis。 |

## 二、决定

| 项 | 决定 | 来源 |
| --- | --- | --- |
| 管理入口 | 新增只给平台用的「Server 中心」，第一版是「节点管理」页 | 用户定 |
| Agent 中心菜单 | 「Agent管理」改叫「节点管理」，「Agent 配置」改叫「节点配置」 | 用户定 |
| 主密钥从哪来 | 后台生成，直接写进处理请求的 Server 节点；页面不显示主密钥内容；除了部署的 Server 节点，任何地方都不存 | 用户定 |
| 别的节点怎么拿到 | 管理员在节点管理页手动点「同步」，从持有它的节点发过去；不自动同步 | 用户定 |
| 切换前检查（A2） | 换成某把本地主密钥时，每台在线 Server 节点都要持有它，否则拒绝并列出缺的节点 | 我提，用户定要做 |
| 就绪检查（A3） | 本节点缺当前主密钥、而别的在线节点有它时，`/api/v1/health` 返回 503 | 我提，用户定要做 |
| 节点登记放哪 | 把原来只分配雪花节点号的 `public.server_node_lease` 改名为 `public.server_node`，各项节点状态记在这一行；不再用 Redis 里的 30 秒上报 | 用户认可（「按这个做」） |
| 传输加密 | 每个进程启动后在内存里生成一对 ML-KEM-1024 密钥（标准库 `crypto/mlkem`），公钥写进节点表；发送方封装出共享密钥，HKDF-SHA256 派生 AES-256-GCM 密钥加密主密钥 | 我拟的，你没有单独表态（最初方案写的是 X25519，安全提示建议用抗量子的 ML-KEM-1024，这把密钥是进程临时生成的、没有已有数据依赖它，就改了） |
| 只接受登记过的主密钥 | 后台生成主密钥时把指纹登记在平台系统配置 `encryption.local_keys`；发送方和接收方都只认登记过的、或当前、历史主密钥 | 我拟的，你没有单独表态 |
| 同步消息和节点公钥签名 | 用从配置文件 `jwt.accessSecret` 派生的集群密钥（`token.ServerClusterSyncKey`）给每个节点的封装公钥（绑定节点号、实例标识）和每条同步消息签名；签名不对的节点不发、消息丢弃 | 我拟的，你没有单独表态（提交后的安全审查指出：能同时改数据库和 Redis 的人可以登记假节点并发代发请求，不用管理员点同步就能拿到主密钥） |
| 页面等多久 | 最多等 10 秒，没回报的显示「未确认」 | 我拟的，你没有单独表态（与 KMS 单次调用超时一致） |

## 三、Server 节点表

`public.server_node` 一个在运行的 Server 进程一行，主键是雪花节点号（0～1023）：

- 原有：节点号、实例标识、主机名、Pod 名和 UID、IP、租约到期时间、最近续约时间。
- 新增：版本、代码提交、构建时间（`built_at`，`go run`/`go build` 编的程序为空）、启动时间；本节点持有的本地主密钥（`master_keys`，只有指纹和生成时间）、同步用的封装公钥（`master_key_sync_public_key`）和它的签名（`master_key_sync_signature`）、最近一次上报时间。
- 进程启动时领号（`internal/cmd/snowflake_lease.go`）：同一行写入版本和启动时间，并清掉上一个用这个号的进程上报的主密钥和公钥；每 15 秒续约，60 秒没续约算离线（这两个数沿用原租约设定）。正常停止的最后让自己的租约立即过期，节点马上显示离线，不再被算作在线节点；崩溃的进程要等 60 秒。已退出的进程在号被新进程复用前显示为离线。
- 加密模块每 15 秒、以及生成或同步进来主密钥时，按节点号加实例标识更新自己那一行（`internal/library/servernode`），号被别的进程接手后不会改到别人那一行。

## 四、手动同步的流程

1. 管理员在节点管理页的「本地主密钥」表里，对一把主密钥点「同步到缺少的节点」，输入当前账号密码（开了两步验证再填验证码）。
2. 处理请求的节点核对操作人，确认这把主密钥可同步（登记过，或是当前、历史主密钥），从节点表取缺它的在线节点。
3. 由持有它的节点发：处理请求的节点有就自己发；没有就经 Redis 发布订阅请一台持有的节点代发（`relay` 消息里只有目标的节点号和实例标识，发送方从节点表读目标公钥，不信消息里给的公钥）。所有同步消息都带集群密钥的签名，签名不对的直接丢弃。
4. 发送方再核对一次主密钥已登记、目标公钥的签名对得上（签名不对的回报「公钥签名不对」，不发），然后对每个目标：用目标进程的 ML-KEM-1024 公钥封装共享密钥，HKDF-SHA256 派生 AES-256-GCM 密钥，附加数据是「请求编号、目标节点号、实例标识、指纹」，经 Redis 发布订阅发出（Redis 不保存消息）。
5. 目标进程解开、核对指纹，写进自己的主密钥目录（文件名沿用原来的「指纹-生成时间」，权限 600），立即上报，回报结果。
6. 页面最多等 10 秒，逐个显示已同步、已持有、失败（带原因）、未确认；记操作日志，给全部平台管理员发站内信。

## 五、边界情况

| 情况 | 结果 |
| --- | --- |
| 目标节点已经有这把主密钥 | 回报「已持有」，不重写 |
| 连点两次 | 第二次时目标已持有，结果相同 |
| 目标进程刚重启，公钥换了 | 发送方从节点表读到的可能是旧公钥，目标解不开，回报失败；重试即可 |
| 目标那一刻没连上 Redis | 「未确认」，以节点下次上报为准 |
| 没有在线节点持有这把主密钥 | 拒绝同步并提示 |
| 能改 Redis（或同时能改数据库）的人伪造消息 | 没有集群密钥签不出消息，伪造的代发请求、密文、结果都被丢弃；在节点表里登记的假节点公钥签名对不上，持有方不发 |
| 各节点 `jwt.accessSecret` 不一致 | 同步失败（公钥签名不对、消息被丢弃）；这种情况下登录令牌在节点间本来也不通用 |
| 切换主密钥时有在线节点缺它（A2） | 拒绝，列出缺的节点；处理请求的节点按本机目录判断，别的节点按上报判断 |
| 单节点或全部节点都缺当前主密钥（A3） | 不拦，后台照常能进，页面标红 |
| 大部分节点同时丢了主密钥文件（A3） | 这些节点都不就绪，流量压到剩下的节点上；尽快在节点管理页同步 |
| 历史主密钥缺在某节点 | A2、A3 都不拦：这台只是解不开旧密文，页面标出 |

## 六、已知弱点

- 主密钥只在 Server 节点上：所有节点同时丢了主密钥文件，用它加密的数据就再也解不开。至少要有两台以上节点持有；节点数据盘的备份里也会有这个文件，那也是一个存放点。
- 同步的可信程度取决于配置文件里的 `jwt.accessSecret`：拿到它（通常意味着拿到了服务器）的人能登记被信任的假节点。只能改数据库、Redis 的人做不到。能改数据库的人本来就能把加密配置改成他自己的 KMS，信封加密设计已把这类风险列为已知弱点。
- A3 要后台 HTTP 前的负载均衡用 `/api/v1/health` 做健康检查才起作用。Agent 网关用后台上传、存在数据库里的证书时，缺主密钥的节点解不开网关 TLS 私钥，网关端口开不起来，四层负载均衡按端口检查就能摘掉它；用部署文件里的证书时网关照常开，但这台节点上 Agent 接入和证书续期解不开 CA 私钥会失败。

## 七、实施记录

- 表和身份：`apps/server/manifest/sql/public.sql`（`public.server_node`）、`internal/cmd/snowflake_lease.go`、`internal/library/servernode`。
- 主密钥：`internal/service/encryption`（`nodes.go` 上报和总览、`sync.go`、`sync_crypto.go` 同步、`node_checks.go` 切换前检查和就绪检查、`store.go` 登记）、`internal/controller/api/health`。
- Server 中心：`api/admin/servercenter`、`internal/controller/admin/servercenter`、`internal/service/servercenter`，路由 `/admin/server-center` 整组挂 `PlatformOnly`，权限码 `server-center:node:list`、`server-center:node:sync-master-key`（平台专属前缀 `server-center:`）。
- 前端：`apps/web-antd-vogo/src/views/server-center/nodes`；「加密主密钥」页的各节点表换成在线节点汇总，生成弹窗不再显示主密钥内容。
- 验收中补的：两节点重启时，旧进程的租约还要 60 秒才过期，这段时间它们被当成缺主密钥的在线节点，切换被拒、同步只能「未确认」。改为正常停止时立即让出租约（`TestStoppedProcessReleasesItsNodeNumberPostgres`）。同一台机器上几个进程主机名相同，提示和同步结果里的节点名带上节点号（`名称 #节点号`）。
- 提交后补的：同步消息和节点公钥签名（`internal/service/encryption/sync_auth.go`），测试 `TestKeyIsNotSentToANodeWhoseSyncKeyIsNotSignedPostgres`、`TestUnsignedSyncMessagesAreIgnored`、`TestSyncKeySignatureOnlyTrustsItsOwnNodeRow`；两节点上代发和直发都同步成功，把一个节点的公钥签名改掉后持有方拒绝发送。
- 自动化测试：同步加密（`TestSealedMasterKeyOpensOnlyForItsTarget`）、只收登记过的主密钥（`TestNodeStoresOnlyRegisteredMasterKeysPostgres`）、生成只写本节点（`TestGeneratedLocalKeyStaysOnThisNodePostgres`）、A2（`TestSwitchingLocalKeyRequiresEveryOnlineNodePostgres`）、A3（`TestReadinessFailsOnlyWhenOtherNodesHoldTheMissingKeyPostgres`、`TestReadinessFailsWhenThisNodeLacksTheCurrentMasterKey`）、领号清掉上一个进程的上报（`TestAcquiringANodeNumberClearsThePreviousProcessReportPostgres`）、页面（`server-nodes-page.test.ts`）。

### 本地两节点验收（2026-12-12）

两台 Server 节点（18888、18889，各自的数据目录，共用一次性库和 Redis）上用接口跑：

| 步骤 | 结果 |
| --- | --- |
| 在 A 生成主密钥 | 只写进 A 的主密钥目录；响应只有指纹、文件名、目录，没有主密钥内容 |
| B 没有时在 A 切换（A2） | 拒绝，列出缺它的节点 |
| 请求落在 B（B 自己没有）时同步 | B 请 A 代发，0.12 秒内 B 回报已同步；B 上的文件与 A 内容相同、文件名相同、权限 600 |
| 同步后切换 | 成功；两台就绪检查都是 ok |
| 删掉 B 上的当前主密钥文件（A3） | B 就绪检查 503（`masterKey: fail`），A 仍是 ok |
| 请求落在 A 时再同步 | A 自己发，B 已同步，就绪检查恢复 ok |
| 再点一次同步 | 没有缺的节点，结果为空 |
| 密码错误时同步 | 拒绝（当前密码不正确） |
| 正常停止 B | 进程退出后它那一行立即离线 |
| 节点管理页 | 中文界面下主密钥表、节点表、缺失提示显示正确 |

