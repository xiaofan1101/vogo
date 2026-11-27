# 通用 OAuth / OIDC / SAML 身份源

更新：2026-09-09。后台“身份源管理”增加三种通用登录适配器。与 [企业目录适配器](enterprise-identity-providers.md) 共用租户、账号绑定、准入、角色和会话管理；会员认证保持独立。

## 支持范围

| 后台类型       | 协议与流程                                                                 | 可信用户标识                          | 目录同步 |
| -------------- | -------------------------------------------------------------------------- | ------------------------------------- | -------- |
| 通用 OAuth 2.0 | 授权码 + S256 PKCE；客户端 basic / post / none；Bearer 用户信息请求        | 管理员配置的稳定用户 ID 字段          | 无       |
| 通用 OIDC 1.0  | 授权码 + S256 PKCE + nonce；发现文档；RS256 ID Token 校验                  | Issuer / Client / 来源内的 sub        | 无       |
| SAML 2.0       | SP 发起；RSA SHA-256 签名的 HTTP-Redirect AuthnRequest；HTTP-POST Response | 稳定 NameID，或配置的不可变 Attribute | 无       |

不实现 OAuth 1.x、SAML 1.x、隐式授权或密码授权。OAuth 2.1 仍按草案看待，采用其授权码和 PKCE 的安全方向，不新增独立的“2.1”选项。Vogo 在本次接入中是登录客户端 / SP；不是授权服务器或 IdP。没有添加 SCIM、SAML Artifact、IdP 主动登录、单点退出（SLO）或通用组织同步。SAML 元数据不发布未实现的 SLO 地址。

## 后台配置

在“身份源管理 → 新增”选择协议，填写基本配置，再设置“准入与角色映射”。界面只显示对应协议需要的字段，详细规则放在帮助和折叠项中。保存后可检查已保存配置；检查不会执行用户登录或建号。

- **OAuth 2.0**：Client ID、Secret / 认证方式、授权端点、令牌端点、用户信息端点、Scopes、回调页面、稳定 ID 和资料映射。三个端点必须是 HTTPS；授权方须支持 S256 PKCE。客户端密钥只在服务端使用。
- **OIDC 1.0**：准确的 Issuer、Client ID、Secret / 认证方式、Scopes、回调页面。默认从 `/.well-known/openid-configuration` 获取端点；Issuer 末尾的斜杠仅在拼接发现地址时移除，发现文档和 ID Token 仍须与所填 Issuer 完全一致。自动发现端点默认必须与 Issuer 同源；需要使用其他源的端点时在后台明确填写覆盖值。用户信息地址留空时映射已验签的 ID Token；填写后请求 UserInfo，并要求返回 `sub` 与 ID Token 一致。稳定 ID 固定为 `sub`。`openid` 自动加入。
- **SAML 2.0**：IdP Entity ID、IdP Redirect 登录地址、IdP PEM 签名证书、本站 ACS 地址、返回页面、NameID 格式。首次保存生成来源专属 SP Entity ID 和配对 RSA 2048 位证书 / 私钥；也可提供自己的配对 RSA 证书和私钥。支持配置最多四张 IdP 证书以便轮换，至少一张必须当前有效。IdP 证书是断言的信任根，已有身份绑定时只有内置管理员可以更换。私钥加密且不回传。保存后下载的 SP 元数据包含公钥、Entity ID 与 ACS，不包含私钥。生成证书有效期三年，更换 SP 证书后重新下载元数据。

OAuth/OIDC 字段使用 JSON Pointer，例如 `/data/id`、`/preferred_username`、`/groups`，支持 `~0`、`~1` 和数组下标。SAML 使用完整的 Attribute Name。组字段接受字符串或字符串数组 / 多个 AttributeValue；不会把组名自动转换为部门。状态字段是可选项，配置后须提供可读取且匹配的允许值。未返回的资料字段保留现值。OAuth 数字型用户 ID 使用 JSON Number 读取，避免大整数精度丢失。

回调页面沿用部署基础路径中的 `/auth/identity-callback`；SAML 的 ACS 固定路径为 `/api/v1/admin/auth/identity/saml/acs`。两者均在后台填写，保存时验证属于当前租户和受信后台入口；发起登录和 SAML 跳转返回页面之前按当前租户域名与部署配置再复查一次，见[后台企业身份源与组织管理](ldap-integration.md#登录权限与失效)。应用级配置不需要修改配置文件。底层网络与证书信任沿用现有出站访问策略；租户配置不能绕过内网访问限制。

“检查协议配置”对 OAuth/SAML 检查字段和证书；OIDC 还读取并检查发现文档。只有完成实际登录才能验证上游客户端凭据、授权和字段返回，检查成功不会标记为已完成企业现场联调。

## 账号、权限与会话

首次有效登录会记录来源内的稳定身份。开启自动建号还必须配置准入组及非内置角色映射，并且本次用户实际匹配角色；否则记录身份供管理员明确绑定，不自动合并同名、同邮箱或同手机号账号。账号与角色配额、停用检查、租户隔离、内置管理员保护均沿用现有实现。新建企业账号不获得本地密码登录入口。

纯登录来源首次建号时，同一事务创建未分配部门的本地人员，供部门管理维护组织归属；绑定已有账号时保留原人员。通用协议仍不读取或推断组织架构。详见[部门人员与后台账号](personnel-management.md)。

重复登录复用已有绑定。资料按明确映射更新；已有本地部门保留，通用协议不会清空或改写部门。角色只通过管理员配置的映射授予，不接受客户端直接指定本地角色 ID。已撤销或冲突的绑定不会因再次登录自动恢复。

登录身份有效期可在后台配置为 60–3600 秒。通用协议没有目录轮询，到期后需重新授权。SAML 上游 `SessionNotOnOrAfter` 如更早，则进一步缩短有效期。修改配置、停用来源或撤销绑定使相关会话失效。来源存在身份记录后不能更换应用标识、Issuer、端点或稳定 ID 映射来接管原绑定；这类变化需创建新来源。证书和密钥可在后台轮换。

## SAML 回调与防重放

1. 服务端生成随机 state 和 HttpOnly、SameSite=Lax 的浏览器凭据；数据库只保存摘要，票据同时绑定租户、来源版本，五分钟有效。
2. 签名请求 ID 为本次 state 的派生值，RelayState 使用该随机 state。只接受 SP 发起的响应。
3. IdP 跨站 POST 不依赖浏览器 Cookie。ACS 校验签名 / 证书、Issuer、Audience、Destination、Recipient、InResponseTo、有效期与确认方式。
4. 验证后的最小用户资料加密暂存于票据 `payload`；加密关联数据包含租户、票据 ID 与用途，不能换租户或换票据解密。同一票据只接受一次暂存，拒绝替换和重放。不保存原始断言。
5. 暂存之前复查返回页面和 ACS 仍属于当前租户，失效时不暂存、不跳转。ACS 303 返回已保存的本站页面，URL 只带 `code=saml` 标记及 state；不携带断言、个人资料或访问令牌。页面调用原有同源回调 API，必须提交发起浏览器 Cookie，消费票据并再次复查返回页面和 ACS 仍属于当前租户后才创建会话。

仅精确的 ACS POST 表单路径允许跨站来源；该入口不颁发会话，也不开放携带凭据的 CORS。其他登录、换码与刷新接口保持来源校验。限制表单和 XML 大小、深度与节点数，拒绝 DTD、重复 ID、多断言和弱签名摘要。SAMLResponse、RelayState、Token、密钥不写审计日志。票据消费即删除，过期由现有批处理清理；备份恢复继续丢弃登录票据。

## 初始化与验收

使用当前 `public.sql`、`shared.sql` 初始化，直接创建完整来源类型约束和 SAML 加密临时 `payload` 字段。纯登录来源不需要组织配置，也不创建员工任职。没有历史票据转换、旧结构升级或服务启动自动迁移路径。生成代码使用 `gf gen dao`，数据库组保持 `default`。

认证单元测试覆盖三类客户端认证、PKCE、精确大整数 ID、异常字段、OIDC 签名与 UserInfo sub 对应、SAML 签名请求 / 元数据 / 有效断言及签名篡改、缺签名、包装、Audience、Issuer、请求关联、过期与缺失节点。真实 PostgreSQL 测试覆盖配置密文、JIT 建号、重复绑定、部门保留、上游会话期限、SAML 暂存和消费、防重放及租户关联。CORS 测试覆盖精确 ACS 例外、其他回调保护、表单大小与日志脱敏。

本次验证：后端 `go test ./...` 通过（55 个有测试的包）；12 项真实 PostgreSQL 身份源测试分别在数据库所有者和受 RLS 限制的应用角色下通过；前端类型检查、21 项登录相关测试和三种协议配置页面的浏览器交互检查通过。浏览器验证未向开发数据库保存模拟身份源。

协议模拟测试不代表已经使用每家企业的真实应用完成联调。只启用已完成登录验收的来源。

## 标准依据

- [OAuth 2.0](https://www.rfc-editor.org/rfc/rfc6749)、[PKCE](https://www.rfc-editor.org/rfc/rfc7636)、[OAuth 安全最佳实践](https://www.rfc-editor.org/rfc/rfc9700)
- [OpenID Connect Core 1.0](https://openid.net/specs/openid-connect-core-1_0.html)、[OpenID Connect Discovery 1.0](https://openid.net/specs/openid-connect-discovery-1_0.html)
- [SAML 2.0 Core](https://docs.oasis-open.org/security/saml/v2.0/saml-core-2.0-os.pdf)
- [crewjam/saml](https://github.com/crewjam/saml)，使用 v0.5.1，并额外限制本系统接受的绑定、算法与回调流程。
