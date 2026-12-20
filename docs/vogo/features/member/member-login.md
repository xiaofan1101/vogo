# 会员登录实现与接入

核心工程已实现并完成本地验证，尚未完成真实第三方应用授权、App 真机和真实短信送达验收。本记录说明当前交付；[完整设计](../../design/2026-09-08-member-social-login.md)中的增强目标不等于当前能力。

## 当前能力

- 保留账号密码登录，增加手机号验证码、微信双通道、QQ、抖音、支付宝、GitHub、Google、Apple 八个适配器。平台共享应用按租户授权，租户也可配置自有应用；查询不返回 Secret、私钥或上游 Token。
- 微信网站扫码 / 微信内公众号网页授权、QQ 官方扫码、抖音官方网页扫码 / 端内网页授权、支付宝网页 / H5 JSAPI / 网站二维码加手机确认。QQ 通用 App 内嵌 H5 不开放，界面明确提示不可用；支付宝目前为 RSA2 密钥模式，不含请求证书模式。
- 首次登录显式确认建号；不按邮箱、昵称、UnionID 或已有联系手机号自动合并会员。新会员不生成可用密码，余额和积分沿用默认值。登录后仍只访问自己在当前租户的资料、签到、积分、余额、通知与授权会员菜单，不获得后台角色。
- 会员安全设置支持密码、已绑定第三方或登录手机号再验证，以及绑定/解绑第三方、绑定/更换/解绑登录手机号、设置初始密码。操作许可绑定会员会话、用途、有效期并且只能使用一次；禁止移除最后一个可用登录方式，修改凭据后要求重新登录。
- 第三方授权有 state、浏览器 Cookie、浏览器完成证明、服务端配置版本和短期结果票据；GitHub 使用 PKCE，Google/Apple 验证签名、发行者、受众及 nonce。Google 接受官方列出的两种 issuer 字符串，身份仍以稳定 sub 为准。[Google OIDC](https://developers.google.com/identity/openid-connect/openid-connect)
- 短信复用租户通知中心短信通道和只包含 `code` 的模板：6 位验证码，默认 5 分钟有效、每条最多 5 次验证、60 秒重发间隔。后台按租户配置有效期 1–30 分钟、最多验证 1–10 次、重发间隔 30–300 秒，以及每号码每小时/每天、租户每天的发送上限。数据库持久化次数与预算，Redis 限制 IP 请求；验证码不落发送日志，发送结果区分 sent/failed/unknown，不自动重发不确定请求。
- 会员门户只在租户启用且未到期时可用：租户停用、已过期或处于宽限期时，会员不能登录、注册，已登录的请求按会话失效处理；官网文章、文档等公开页面不受影响。按来源 IP 的限流把同一 IPv6 /64 计为一个来源；密码登录与注册、修改密码共用会员门户的 bcrypt 名额，名额在开事务之前领取。
- 来源停用、撤销或换绑会阻止原会话继续使用；重新启用公共应用授权不会复活旧会话。会员删除留下拒绝自动重建的身份状态；业务备份恢复保留当前认证表，不复制或回滚外部身份及验证码，恢复的会员会话版本更新。
- Apple/支付宝签名通知幂等处理，保存经验证的事件时间，防止撤销通知与在途换码竞争。Apple 按 Team ID + Primary App ID 分组统计上游授权引用，最后一个引用解除后异步撤销；发送失败最多自动尝试 8 次，管理页可重新提交。无法解密或内容无效的撤销任务直接标记失败供复核，不阻塞后续任务。

## 后台安全操作

「会员列表 → 更多 → 账号安全」提供改密要求、登录限制、已验证渠道的密码找回、邀请、设备下线和安全提醒。登录短信只能由会员在原浏览器触发。密码找回短信以已绑定的手机号身份为准。受限会话先读取 `GET /member/profile` 的 `mustChangePassword` 和 `mfaSetupRequired`，按顺序完成本人改密和验证器绑定。详细权限和操作后果见[账号安全抽屉](../security/login-security.md#账号安全抽屉)。

## 页面和接口

会员网站位于 `apps/portal`，新增 `MemberAuthPanel.vue`、浏览器证明和场景选择模块。后台入口为“会员管理 → 登录配置”和“登录应用”，原会员登录日志菜单简化为“登录日志”。公共应用管理只允许平台权限，普通租户不能通过分配菜单或伪造请求获得访问。

| 页面 | 管理者与用途 |
| --- | --- |
| 登录配置 | 有相应权限的租户管理员决定当前会员网站开放哪些登录方式、是否允许首次建号；选择已获授权的公共应用或填写租户自有应用凭据，并配置短信验证码通道、模板与限额。 |
| 登录应用 | 有平台权限的管理员维护可供多个租户共用的第三方应用，包括 App ID、密钥、启停状态和租户授权范围；这里不直接决定某个租户网站是否显示登录入口。 |

例如：平台在“登录应用”建立微信公共应用并授权租户 A；租户 A 在“登录配置”选择该应用并启用，网站才会出现相应入口。租户自有应用直接在“登录配置”中维护，不需要进入平台公共应用列表。菜单名称与权限以当前初始化 SQL 为准。

两页的接入步骤通过标题旁的“接入说明”按需查看；QQ、支付宝的接入限制只在配置对应平台时显示。短信有效期、验证次数、重发间隔和发送限额分列排列，保存按钮独占一行。“验证码规则”随表单数值更新，调整后需保存生效；字段帮助说明允许范围。授权检查正常时仅显示“暂无待处理事项”，失败的撤销任务直接展示，处理细节可点击“处理说明”查看。

短信配置新增 `codeExpireMinutes`、`maxAttempts`、`resendIntervalSeconds`，查询接口返回租户当前值，未建配置时返回默认值；保存接口要求完整提交新字段，并在前后端及数据库约束有效范围。沿用 `member:sms-login:manage` 权限和配置版本检查，不增加权限码。保存配置后，尚未完成登录或安全操作的旧验证码按原有版本校验失效，需重新获取；已签发会员会话不因单纯调整验证码规则失效。过期时间在发送时固化，发送响应的 `retryAfter` 与 `expiresIn` 返回实际剩余秒数，幂等重试不会重新开始倒计时。会员页已使用 `retryAfter` 控制倒计时，无需硬编码新的规则。验证码日志脱敏不提供开关。

实际 API 均以 `/api/v1` 开头；完整参数见[生成接口契约](../../generated/admin-api-contract.md)。

| 接口组 | 实际路径及行为 |
| --- | --- |
| 会员登录 | `GET /member/auth/options`；`POST /member/oauth/start`、`/oauth/complete`、`/oauth/register/confirm` |
| 中央授权 | `GET /member/oauth/entry`、`/oauth/callback/{provider}/{appRef}`、`/oauth/resume`；Apple 回调为 `POST /member/oauth/callback/apple/{appRef}`；支付宝 JSAPI 为 `POST /member/oauth/jsapi/code` |
| 短信 | `POST /member/sms/send`、`/sms/verify`、`/sms/register/confirm` |
| 账号安全 | `GET /member/security`；`POST /member/security/reauth/password`、`/identities/bind/confirm`、`/identities/unbind`、`/phone/bind`、`/phone/change`、`/phone/unbind`、`/password/set`、`/logout` |
| 支付宝二维码 | `POST /member/qr/start`、`/qr/mobile/start`、`/qr/approve`、`/qr/complete`、`/qr/register/confirm`、`/qr/cancel`；`GET /member/qr/scan`、`/qr/confirm`、`/qr/status`。查询证明使用 `X-Member-QR-Proof` 请求头 |
| 供应商通知 | `POST /member/oauth/events/{apple或alipay}/{appRef}/{scope}`；scope 为 `platform` 或对应租户 ID；管理配置返回准确通知 URL |
| 租户配置 | `GET /admin/member/oauth/providers`、`/oauth/platform/available`、`/sms-login/config`、`/oauth/health`；`POST /admin/member/oauth/providers/create`、`/oauth/providers/update`、`/sms-login/config/update`、`/oauth/revoke/retry` |
| 平台配置 | `GET /admin/member/oauth/platform/apps`；`POST /admin/member/oauth/platform/apps/create`、`/oauth/platform/apps/update`、`/oauth/platform/grant` |

以上路径表中逗号后的短路径与所在接口组保持同一个前缀。会员敏感操作要求会员 Token 与原站 Origin；HTML 回调和签名通知使用各自协议校验，不是普通公开 CRUD。首次注册须勾选同意用户协议和隐私政策，提交 `confirm=true` 与 `/api/v1/site/legal/versions` 返回的 `termsVersion`、`privacyVersion`，版本不是当前生效版本时拒绝（见 `docs/vogo/features/member/public-portal.md`）；绑定第三方还需原会话的操作许可和发起浏览器 verifier。

后台权限为 `member:oauth-provider:list/manage/switch`、`member:sms-login:view/manage/status`、`platform:member-oauth-app:list/manage/disable/grant`，每个后缀是独立权限码。菜单种子授权默认 superadmin；已有租户套餐、角色必须显式加入相应菜单，不自动扩大已有套餐权限。认证配置接口归入独立权限边界，不进入普通业务字段可编辑授权。

## 部署和配置

1. 新环境先由建表账号依次执行当前 `public.sql`、`tenant_partitions.sql`、`shared.sql`，再由运维执行 `roles.sql` 给运行账号授权。初始化 SQL 不删除 schema、表或清空数据；数据库清理由操作者自行处理。
2. 后台前端和后端使用同一当前契约；短信配置必须提交有效期、验证次数和重发间隔。不提供旧结构升级工具或缺失字段默认补齐。
3. 平台在后台「系统管理 → 系统配置 → 会员 → 会员登录站点地址」填写会员登录站点，例如 `https://login.example.com`，必须是无路径、查询和 fragment 的 HTTPS Origin；所有实例共用这一个值，不填时会员第三方登录和扫码登录不可用。反向代理保留真实 Host；只向应用转发经过网关认可的站点 Host，不允许外部任意覆盖。租户 `domain` 登记实际会员网站域名；未知域名拒绝认证，不回退 default。
4. 平台在后台「Server中心 → 加密主密钥」配置加密主密钥（见 [信封加密设计](../../design/2026-12-06-envelope-encryption.md)「主密钥配置」）。会员认证配置、身份和撤销任务里的密钥用信封加密，会员认证用途使用不同关联数据；没配置主密钥时不能保存这些配置，会员手机号登录和注册也不可用。换主密钥按「更换加密主密钥」操作，旧主密钥在重新加密跑完、统计为 0 之前一直保留，需要恢复的备份过期之前也要离线保留。
5. 登录手机号和 Apple 授权的检索摘要用签名密钥计算：第一次配置主密钥时系统生成签名密钥，用主密钥加密后存在系统配置里，各用途派生各自的子密钥。换主密钥只重新加密签名密钥，它本身不变，已有摘要照常可查；签名密钥随数据库备份，恢复时要能用同一把主密钥解开。
6. 本机开发不用配置：开发模式下 localhost、127.0.0.1（任意端口）的会员站点都算平台租户 `default`，并允许 http 来源。生产模式（`system.mode: product`）下不认本机地址，会员站点只按租户登记的域名识别。所有新认证操作仍检查 Origin。启动会员前端 `pnpm -F @vben/portal dev`，后台本地开发沿用 `pnpm dev:antd-vogo`；现有后端进程需要重启或热更新到本轮代码。
7. 在后台保存关闭的应用配置，复制回调/通知 URL 到供应商控制台，完成应用类型、资质、域名与权限审核后再启用。微信电脑网站与公众号各有一份配置；Apple 填 Services ID（Client ID）、Primary App ID、Team ID、Key ID 和私钥；支付宝填 App ID、应用私钥、支付宝验签公钥及明确的 open_id/user_id 类型。平台先创建公共应用并授权目标租户，租户再选择该公共应用。
8. 短信先配置本租户通知通道、签名/模板和允许区号，再启用登录。新应用默认关闭、允许注册默认关闭。不能在前端直接配置 Secret，也不能用支付二维码替代支付宝登录二维码。

应用 ID/身份命名空间不能原地改写。保存新应用草稿不会影响当前入口，明确启用时才将旧应用转入 1–30 天迁移窗口；旧入口只供已有绑定登录，关闭旧入口前应确认会员已绑定其他入口。当前没有迁移人数分析和批量迁移工具。

备份恢复仅恢复业务数据，认证表保留目标环境当前状态；新环境需重新配置并验证凭据。身份删除标记不是合规账号注销或上游完整数据删除流程。

## 留存、风险与运维

- 成功或过期后清空挑战敏感材料；挑战、二维码、操作许可、短信预算过期超过 24 小时后由后台任务（每 10 秒轮流处理 20 个租户）每批最多清理 100 条，审计保留 180 天，已完成撤销任务保留 30 天。上游账号删除摘要作为拒绝复用标记保留，失败撤销任务保留加密凭据供重试。
- Google/Apple 密钥从固定官方地址读取；供应商 HTTP 超时 15 秒、响应上限 1 MiB，不跟随非预期重定向。外部 HTTP 和短信投递在已提交状态之后执行。
- 同租户认证短事务采用 PostgreSQL advisory lock 统一锁顺序。可防止扫码、绑定、短信和配置切换竞态，但会串行化该租户认证状态写入；上线前按峰值做吞吐验证。跨租户仍独立，上游共享 Apple 授权另外按授权范围加锁。
- 当前 GoFrame 2.10 的带 schema INSERT 元数据转换存在引号裁剪问题。会员认证只为固定三张公共表预热真实字段元数据别名，仍通过 ORM/DAO 执行并绑定同一事务；专用 PostgreSQL 测试覆盖该路径。此处理针对当前框架缺陷，不接收旧版数据或接口。
- Apple 撤销任务保留原授权匹配的客户端凭据快照。重试适用于网络、供应商暂时故障和解密密钥恢复；应用签名私钥被供应商撤销时需人工核对失败任务的签名材料，不能假定更新配置自动改写历史任务。
- 本次主动补充的是防重放、明确建号、来源撤销、最后入口保护、稳定手机号摘要、共享授权引用、删除/恢复边界和有限留存。这些涉及权限、持久化状态及删除流程，属于需重点复核的安全逻辑；不新增会员权益或管理员权限。

## 尚未完成

仍需真实环境完成：供应商申请审核、公共应用在各租户业务上的使用资格、真实 HTTPS 中央域及跨站 Cookie、Apple form_post、微信/抖音/支付宝真机授权和扫码、QQ 官方扫码、短信签名模板送达、Apple/支付宝真实通知与撤销。QQ 通用 App 内 H5 当前无官方可发布支持。未调用生产接口或发布网站。

完整设计中的专用管理员身份查询/撤销页、迁移人数预览、无建号授权诊断流程、短信费用/用量分析和 Apple 签名材料到期预警尚未实现；当前使用会员已有禁用/删除能力、应用停用/迁移、通知中心发送日志、授权任务重试管理核心流程。支付宝证书模式、小程序、原生 App SDK、会员账号合并不在本轮交付范围。

2026-09-09 的验证过程见 [会员登录验证记录](../../history/2026-09-09-member-login-validation.md)。
