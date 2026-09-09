# 会员登录实现与接入

更新：2026-09-09。核心工程已实现并完成本地验证，尚未完成真实第三方应用授权、App 真机和真实短信送达验收。本记录说明当前交付；[完整设计](member-social-login.md)中的增强目标不等于当前能力。

## 当前能力

- 保留账号密码登录，增加手机号验证码、微信双通道、QQ、抖音、支付宝、GitHub、Google、Apple 八个适配器。平台共享应用按租户授权，租户也可配置自有应用；查询不返回 Secret、私钥或上游 Token。
- 微信网站扫码 / 微信内公众号网页授权、QQ 官方扫码、抖音官方网页扫码 / 端内网页授权、支付宝网页 / H5 JSAPI / 网站二维码加手机确认。QQ 通用 App 内嵌 H5 不开放，界面明确提示不可用；支付宝目前为 RSA2 密钥模式，不含请求证书模式。
- 首次登录显式确认建号；不按邮箱、昵称、UnionID 或已有联系手机号自动合并会员。新会员不生成可用密码，余额和积分沿用默认值。登录后仍只访问自己在当前租户的资料、签到、积分、余额、通知与授权会员菜单，不获得后台角色。
- 会员安全设置支持密码、已绑定第三方或登录手机号再验证，以及绑定/解绑第三方、绑定/更换/解绑登录手机号、设置初始密码。操作许可绑定会员会话、用途、有效期并且只能使用一次；禁止移除最后一个可用登录方式，修改凭据后要求重新登录。
- 第三方授权有 state、浏览器 Cookie、浏览器完成证明、服务端配置版本和短期结果票据；GitHub 使用 PKCE，Google/Apple 验证签名、发行者、受众及 nonce。Google 接受官方列出的两种 issuer 字符串，身份仍以稳定 sub 为准。[Google OIDC](https://developers.google.com/identity/openid-connect/openid-connect)
- 短信复用租户通知中心短信通道和只包含 `code` 的模板：6 位验证码，默认 5 分钟有效、每条最多 5 次验证、60 秒重发间隔。后台按租户配置有效期 1–30 分钟、最多验证 1–10 次、重发间隔 30–300 秒，以及每号码每小时/每天、租户每天的发送上限。数据库持久化次数与预算，Redis 限制 IP 请求；验证码不落发送日志，发送结果区分 sent/failed/unknown，不自动重发不确定请求。
- 来源停用、撤销或换绑会阻止原会话继续使用；重新启用公共应用授权不会复活旧会话。会员删除留下拒绝自动重建的身份状态；业务备份恢复保留当前认证表，不复制或回滚外部身份及验证码，恢复的会员会话版本更新。
- Apple/支付宝签名通知幂等处理，保存经验证的事件时间，防止撤销通知与在途换码竞争。Apple 按 Team ID + Primary App ID 分组统计上游授权引用，最后一个引用解除后异步撤销；发送失败最多自动尝试 8 次，管理页可重新提交。无法解密或内容无效的撤销任务直接标记失败供复核，不阻塞后续任务。周期巡检活动凭据失联关系，只告警，不自动修复或删除。

## 页面和接口

会员网站位于 `apps/portal`，新增 `MemberAuthPanel.vue`、浏览器证明和场景选择模块。后台入口为“会员管理 → 登陆配置”和“登陆应用”，原会员登录日志菜单简化为“登陆日志”。公共应用管理只允许平台权限，普通租户不能通过分配菜单或伪造请求获得访问。

| 页面 | 管理者与用途 |
| --- | --- |
| 登陆配置 | 有相应权限的租户管理员决定当前会员网站开放哪些登录方式、是否允许首次建号；选择已获授权的公共应用或填写租户自有应用凭据，并配置短信验证码通道、模板与限额。 |
| 登陆应用 | 有平台权限的管理员维护可供多个租户共用的第三方应用，包括 App ID、密钥、启停状态和租户授权范围；这里不直接决定某个租户网站是否显示登录入口。 |

例如：平台在“登陆应用”建立微信公共应用并授权租户 A；租户 A 在“登陆配置”选择该应用并启用，网站才会出现相应入口。租户自有应用直接在“登陆配置”中维护，不需要进入平台公共应用列表。已有环境的菜单名称可应用[名称增量](../../apps/server/manifest/sql/migrations/20260909_member_login_menu_titles.sql)，仅更新 default 的三个内置旧标题，不覆盖自定义标题，也不改变角色、权限码和路径。

两页的接入步骤通过标题旁的“接入说明”按需查看；QQ、支付宝的接入限制只在配置对应平台时显示。短信有效期、验证次数、重发间隔和发送限额分列排列，保存按钮独占一行。“验证码规则”随表单数值更新，调整后需保存生效；字段帮助说明允许范围。授权检查正常时仅显示“暂无待处理事项”，失联凭据告警与失败任务仍直接展示，处理细节可点击“处理说明”查看。

短信配置新增 `codeExpireMinutes`、`maxAttempts`、`resendIntervalSeconds`，查询接口返回租户当前值，未建配置时返回默认值；保存接口要求完整提交新字段，并在前后端及数据库约束有效范围。沿用 `member:sms-login:manage` 权限和配置版本检查，不增加权限码。保存配置后，尚未完成登录或安全操作的旧验证码按原有版本校验失效，需重新获取；已签发会员会话不因单纯调整验证码规则失效。过期时间在发送时固化，发送响应的 `retryAfter` 与 `expiresIn` 返回实际剩余秒数，幂等重试不会重新开始倒计时。会员页已使用 `retryAfter` 控制倒计时，无需硬编码新的规则。验证码日志脱敏不提供开关。

实际 API 均以 `/api/v1` 开头；完整参数见[生成接口契约](../generated/admin-api-contract.md)。

| 接口组 | 实际路径及行为 |
| --- | --- |
| 会员登录 | `GET /member/auth/options`；`POST /member/oauth/start`、`/oauth/complete`、`/oauth/register/confirm` |
| 中央授权 | `GET /member/oauth/entry`、`/oauth/callback/{provider}/{appRef}`、`/oauth/resume`；Apple 回调为 `POST /member/oauth/callback/apple/{appRef}`；支付宝 JSAPI 为 `POST /member/oauth/jsapi/code` |
| 短信 | `POST /member/sms/send`、`/sms/verify`、`/sms/register/confirm` |
| 账号安全 | `GET /member/security`；`POST /member/security/reauth/password`、`/identities/bind/confirm`、`/identities/unbind`、`/phone/bind`、`/phone/change`、`/phone/unbind`、`/password/set`、`/logout` |
| 支付宝二维码 | `POST /member/qr/start`、`/qr/mobile/start`、`/qr/approve`、`/qr/complete`、`/qr/register/confirm`、`/qr/cancel`；`GET /member/qr/scan`、`/qr/confirm`、`/qr/status`。查询证明使用 `X-Member-QR-Proof` 请求头 |
| 供应商通知 | `POST /member/oauth/events/{apple或alipay}/{appRef}/{scope}`；scope 为 `platform` 或对应租户 ID；管理配置返回准确通知 URL |
| 租户配置 | `GET /admin/member/oauth/providers`、`/oauth/platform/available`、`/sms-login/config`、`/oauth/health`；`POST /admin/member/oauth/providers/save`、`/sms-login/config/save`、`/oauth/revoke/retry` |
| 平台配置 | `GET /admin/member/oauth/platform/apps`；`POST /admin/member/oauth/platform/apps/save`、`/oauth/platform/grant` |

以上路径表中逗号后的短路径与所在接口组保持同一个前缀。会员敏感操作要求会员 Token 与原站 Origin；HTML 回调和签名通知使用各自协议校验，不是普通公开 CRUD。首次注册固定提交 `termsVersion=member-v1`；绑定第三方还需原会话的操作许可和发起浏览器 verifier。

后台权限为 `member:oauth-provider:list/manage/switch`、`member:sms-login:view/manage/status`、`platform:member-oauth-app:list/manage/disable/grant`，每个后缀是独立权限码。菜单种子授权默认 superadmin；已有租户套餐、角色必须显式加入相应菜单，不自动扩大已有套餐权限。认证配置接口归入独立权限边界，不进入普通业务字段可编辑授权。

## 部署和配置

1. 部署前备份并审阅[租户增量](../../apps/server/manifest/sql/migrations/20260908_member_auth.sql)、[平台增量](../../apps/server/manifest/sql/migrations/20260908_member_auth_public.sql)和[验证码规则增量](../../apps/server/manifest/sql/migrations/20260909_member_sms_rules.sql)。本轮已应用到本地 `vogo.shared` 和专用测试库；没有操作生产环境。验证码规则增量给旧配置补充原默认值，并将错误次数数据库约束扩展到 10 次；可重复应用。初始化 SQL 不包含删除 schema、删除表或清空表。
2. 在 `apps/server` 下先运行 `go run ./hack/member-auth-migrate -schema shared` 检查目标（含 `sms_rules_ready`），再使用 `-apply` 应用全部三份增量；每个已有 `tenant_*` 独立 schema 分别运行同样流程。工具只允许固定合法 schema、要求会员表已存在，并设置锁等待和语句超时。不能把初始化脚本重复导入已使用数据库。部署时同步更新后台前端与后端，旧客户端提交短信配置时须补齐新增的三个规则字段。
3. 所有实例设置同一个 `VOGO_MEMBER_LOGIN_ORIGIN`，例如 `https://login.example.com`，必须是无路径、查询和 fragment 的 HTTPS Origin。反向代理保留真实 Host；只向应用转发经过网关认可的站点 Host，不允许外部任意覆盖。租户 `domain` 登记实际会员网站域名；未知域名拒绝认证，不回退 default。
4. 配置 `VOGO_JOB_CENTER_AES_KEY`、`VOGO_JOB_CENTER_AES_KEY_ID`，沿用现有加密密钥环；轮换时保留 `VOGO_JOB_CENTER_AES_PREVIOUS_KEYS`，直到认证配置、身份、撤销任务及需要恢复的备份都不再依赖旧密文。会员认证用途使用不同关联数据。未验证验证码和在途 Redis 定位证明可能随根密钥更换失效，应重新发起。
5. 单独配置强随机的 `VOGO_MEMBER_IDENTITY_HASH_KEY`，32–128 字节，各实例一致。这是登录手机号和 Apple 授权检索摘要的稳定密钥，不跟随加密根密钥轮换。更换它需要离线重建所有相关摘要及唯一性验证，目前没有在线轮换工具；丢失后不能通过旧摘要找回身份。
6. 仅本机开发可设置 `VOGO_MEMBER_DEV_HOSTS='{"localhost:5178":"default","127.0.0.1:5178":"default"}'`。仅允许精确 localhost/127.0.0.1 Host 和端口，不能代替线上域名登记。所有新认证操作仍检查 Origin。启动会员前端 `pnpm -F @vben/portal dev`，后台本地开发沿用 `pnpm dev:antd-vogo`；现有后端进程需要重启或热更新到本轮代码。
7. 在后台保存关闭的应用配置，复制回调/通知 URL 到供应商控制台，完成应用类型、资质、域名与权限审核后再启用。微信电脑网站与公众号各有一份配置；Apple 填 Services ID（Client ID）、Primary App ID、Team ID、Key ID 和私钥；支付宝填 App ID、应用私钥、支付宝验签公钥及明确的 open_id/user_id 类型。平台先创建公共应用并授权目标租户，租户再选择该公共应用。
8. 短信先配置本租户通知通道、签名/模板和允许区号，再启用登录。新应用默认关闭、允许注册默认关闭。不能在前端直接配置 Secret，也不能用支付二维码替代支付宝登录二维码。

应用 ID/身份命名空间不能原地改写。保存新应用草稿不会影响当前入口，明确启用时才将旧应用转入 1–30 天迁移窗口；旧入口只供已有绑定登录，关闭旧入口前应确认会员已绑定其他入口。当前没有迁移人数分析和批量迁移工具。

备份恢复仅恢复业务数据，认证表保留目标环境当前状态；新环境需重新配置并验证凭据。恢复造成的失联活动凭据在后台健康检查告警，不自动转绑。身份删除标记不是合规账号注销或上游完整数据删除流程。

## 留存、风险与运维

- 成功或过期后清空挑战敏感材料；挑战、二维码、操作许可、短信预算过期超过 24 小时后每批最多清理 100 条，审计保留 180 天，已完成撤销任务保留 30 天。上游账号删除摘要作为拒绝复用标记保留，失败撤销任务保留加密凭据供重试。
- Google/Apple 密钥从固定官方地址读取；供应商 HTTP 超时 15 秒、响应上限 1 MiB，不跟随非预期重定向。外部 HTTP 和短信投递在已提交状态之后执行。
- 同租户认证短事务采用 PostgreSQL advisory lock 统一锁顺序。可防止扫码、绑定、短信和配置切换竞态，但会串行化该租户认证状态写入；上线前按峰值做吞吐验证。跨租户仍独立，上游共享 Apple 授权另外按授权范围加锁。
- 当前 GoFrame 2.10 的带 schema INSERT 元数据转换存在引号裁剪问题。会员认证只为固定三张公共表预热真实字段元数据别名，仍通过 ORM/DAO 执行并绑定同一事务；专用 PostgreSQL 测试覆盖该路径。框架升级时复核是否可移除此兼容处理。
- Apple 撤销任务保留原授权匹配的客户端凭据快照。重试适用于网络、供应商暂时故障和解密密钥恢复；应用签名私钥被供应商撤销时需人工核对失败任务的签名材料，不能假定更新配置自动改写历史任务。
- 本次主动补充的是防重放、明确建号、来源撤销、最后入口保护、稳定手机号摘要、共享授权引用、删除/恢复边界和有限留存。这些涉及权限、持久化状态及删除流程，属于需重点复核的安全逻辑；不新增会员权益或管理员权限。

## 验证记录与后续项

2026-09-09 验证码规则配置增量：完整后端 `go test ./...`、真实 PostgreSQL + Redis 的 13 项会员回归、后台短信表单 3 项 Vitest 和主后台类型检查通过。新增回归覆盖保存及范围校验、配置版本、管理权限与租户隔离，以及自定义有效期、错误次数、重发间隔和幂等剩余倒计时。浏览器使用实际页面组件及模拟接口，验证编辑保存的请求、动态帮助、只读权限和 390 像素手机布局；未通过用户现有 8888 进程进行新接口联调，该进程尚需加载新代码。迁移在本地开发库和专用测试库各重复应用两次，旧值保持 5/5/60；没有真实发送短信。

本次规则增量主动补充了有效范围与剩余倒计时计算，分别防止无效阈值和幂等请求重新开始冷却；默认行为不变。部署前需复核业务可接受的范围，并同步更新前后端。保存导致未完成旧验证码失效属于沿用的配置版本行为，界面已提示。

已验证：完整后端 `go test ./...`；真实 PostgreSQL + Redis 的会员认证注册/重放、错误验证码次数持久化、脱敏发送幂等、手机号注册、RLS、配置草稿/迁移、公共应用停用后会话不复活、独立事务二维码并发、上游撤销时间边界、Apple 最后引用撤销、无效撤销任务隔离、恢复安全状态及运维权限，共 11 项会员回归；协议模拟验证 Google/Apple JWT 与 Alipay 原始签名响应。短信投递使用测试发送器，没有真实发短信。

前端：主后台与 Portal 类型检查；浏览器证明/场景选择及已有会员展示 Vitest，共 4 项通过；Playwright 检查实际测试后端的配置保存、后台登录设置页、手机和电脑网站登录布局。首次注册勾选确认与无密码会员安全页使用模拟授权结果进行浏览器交互验证。所有上游应用均为专用测试库中的无效测试凭据，不能视为真实第三方登录成功。

迁移工具只读检查确认专用测试库的会员表和认证结构就绪。字段契约、生成接口契约和 `git diff --check` 通过；生成 OpenAPI 新增 42 条路径、67 个 schema，原有路径和 schema 的语义未改动。测试应用、测试登录会话、临时密钥文件和本轮启动的服务已清理，用户原有 8888 后端保留。未执行远程 CI 或生产构建；本机 Node 22.16.0 低于仓库声明的 22.18+，类型检查仍通过，正式构建需使用仓库支持版本。

仍需真实环境完成：供应商申请审核、公共应用在各租户业务上的使用资格、真实 HTTPS 中央域及跨站 Cookie、Apple form_post、微信/抖音/支付宝真机授权和扫码、QQ 官方扫码、短信签名模板送达、Apple/支付宝真实通知与撤销。QQ 通用 App 内 H5 当前无官方可发布支持。未调用生产接口或发布网站。

完整设计中的专用管理员身份查询/撤销页、迁移人数预览、无建号授权诊断流程、短信费用/用量分析和 Apple 签名材料到期预警尚未实现；当前使用会员已有禁用/删除能力、应用停用/迁移、通知中心发送日志、授权任务重试与关联告警管理核心流程。支付宝证书模式、小程序、原生 App SDK、会员账号合并不在本轮交付范围。
