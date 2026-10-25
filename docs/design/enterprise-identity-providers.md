# 企业身份源适配

更新：2026-09-09。接入后台身份源管理，排除阿里云 IDaaS。会员登录系统保持独立。沿用 [后台企业身份源与组织管理](ldap-integration.md) 的租户隔离、预览、账号绑定及权限模型。

## 协议与数据范围

| 来源               | 本次登录协议               | 目录读取                                                   | 组织与身份语义                                                                                             |
| ------------------ | -------------------------- | ---------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------- |
| Okta               | 组织授权服务器 OIDC 授权码 | Core API，SSWS API Token                                   | 用户、直接用户组；稳定用户 ID；组不转换为部门                                                              |
| Authing            | 应用 OIDC 授权码           | Management API v3，用户池管理令牌                          | 组织、部门层级、用户、分组；稳定 userId                                                                    |
| Microsoft Entra ID | 单租户 OIDC 授权码         | Microsoft Graph v1.0，client credentials                   | 用户、传递用户组；department 字符串按名称形成平级部门；以 tid + oid 标识身份，不使用 pairwise sub 查 Graph |
| Google Workspace   | Google OIDC 授权码         | Admin SDK Directory API，服务账号全域委派                  | 组织单位层级、用户、直接群组；强校验实际 customerId，个人 Google 账号不能登录                              |
| Keycloak           | 指定 Realm 的 OIDC 授权码  | Admin REST API，Realm 服务账号                             | 用户、用户组；逐层读取组的 children，不把组当部门                                                          |
| Moka People        | 不接入后台认证             | People 组织 v1、员工 v3 API；Basic API Key + 厂商 RSA 签名 | 部门层级与启停、员工标识、工号、姓名、联系方式、部门和在职状态                                             |
| 北森 iTalent       | 不接入后台认证             | 连接器 client credentials + TenantBaseExternal v5 API      | 指定根组织内的组织层级与启停、当前有效在职员工记录                                                         |

OIDC 是基于 OAuth 2.0 的身份认证协议。五家登录适配复用 OIDC，不再各造一套账号密码入口。后续已增加 [通用 OAuth 2.0、OIDC 1.0 和 SAML 2.0 登录适配](generic-federation.md)，可在后台独立配置；未实现 SCIM 推送端点。组织同步使用独立目录 API，登录授权本身不会返回完整组织树。

本页五家目录适配器的 OIDC 客户端采用授权码、S256 PKCE 和 nonce；ID Token 当前支持 RS256。严格校验签名、issuer、audience、azp、有效期、iat 和 nonce。登录后再从目录读取当前用户的启停和组成员关系，校验失败不建号、不发后台 Token。浏览器绑定和一次性 state 继续由现有服务端票据校验。

## 本地账号与员工记录

默认不自动建后台账号。启用自动建号时，账号必须在配置的准入范围内，且实际匹配至少一条非内置角色映射。登录与同步使用同一规则，受当前租户用户配额、账号状态和原有权限系统约束。没有匹配角色时保留目录身份，预览明确显示不建号。同名、同邮箱、同手机号不自动合并本地账号。

目录账号关联已有的统一人员记录，部门管理不会重复显示本地人员和同步员工。明确绑定本地账号时，还需人员管理权限及全部部门范围，保留目录人员并采用目录组织归属；账号所属部门不随之改变。详见[部门人员与后台账号](personnel-management.md)。

Moka、北森按用户选择只导入员工记录，在 `admin_external_identity` 保留来源身份并关联独立的 `admin_employee`，`user_id` 为空。两类来源不会出现在登录入口，后端拒绝其授权跳转、账号绑定和登录撤权请求；配置也不允许自动建号、登录准入组或角色映射。员工即使与后台账号同名，也不会覆盖该账号资料、部门、会话或角色。

员工记录保留稳定外部 ID、工号、姓名、邮箱、电话、部门和状态；邮箱、电话及部门等快照使用现有 AES-GCM 加密，绑定租户、记录 ID 和独立用途。不保存工资、证件号、银行账号等人事明细。账号列表接口仅在当前租户且有身份源查看权限时解密返回所需字段。备份跨租户恢复时重新绑定密文，恢复后来源仍停用。

默认各来源生成独立部门根；可显式映射到其他主来源或本地组织，不自动合并各平台同名部门。所有目录来源均可在部门管理查看未开通后台账号的同步员工、多部门任职和待确认的主部门；跨来源员工需人工关联。Moka、北森的部门启停状态随同步更新。员工完整目录中消失时保留历史并标记 `missing`：北森查询当前有效在职员工，不导入历史离职员工，也不猜测企业自定义的员工状态编码；已经导入后离职的员工会在下一次完整同步中变成 `missing`。

## 应用配置

页面的“接入说明”按需展开。保存时所有密钥加密，详情接口仅返回已配置标志；编辑时密钥留空保留原值。已有身份记录后不能原地更换企业目录或登录应用身份，应新建来源。

- **Okta**：创建 confidential Web OIDC 应用，保存 Client ID / Secret 和回调地址。Issuer 使用组织域名，如 `https://company.okta.com`，不能填 `/oauth2/default`。另配置具备用户和组只读权限的 API Token；该令牌用于 Core API，和登录应用 Secret 分开保存。
- **Authing**：创建 OIDC 应用，使用其发现文档里的准确 Issuer，例如应用域名加 `/oidc`。配置 Client ID / Secret，以及同一用户池 ID 和管理密钥。当前管理 API 使用 Authing 中国公有云端点 `https://api.authing.cn/api/v3/`，未适配私有管理 API 地址。分组准入和角色映射使用分组 `code`，部门使用 `dept:departmentId`。
- **Entra ID**：注册单租户 Web 应用，填写实际 Tenant ID UUID、Client ID / Secret。授权 Graph 应用权限 `User.Read.All`、`GroupMember.Read.All` 并取得管理员同意；读取隐藏成员组另需 `Member.Read.Hidden`。当前使用全球云端点，不支持中国或政府云地址。准入与角色映射使用组 object ID 或 `dept:department:<部门名称 SHA-256 前 16 字节十六进制>`；优先选择组 ID。
- **Google Workspace**：配置 Web OAuth Client ID / Secret。另创建 Google Cloud 服务账号，启用 Admin SDK，在 Workspace 管理控制台授予该服务账号 OAuth Client ID 全域委派。只读 scopes：`admin.directory.user.readonly`、`admin.directory.group.readonly`、`admin.directory.orgunit.readonly`（均以 `https://www.googleapis.com/auth/` 为前缀）。配置可读取全目录的委派管理员邮箱、服务账号 JSON 私钥和实际 Customer ID，不能用 `my_customer`。准入组使用群组稳定 ID，部门使用 `dept:orgUnitId`；隐式根组织为 `dept:root`。
- **Keycloak**：创建登录客户端并启用 standard flow / client authentication，ID Token 采用 RS256。Issuer 如 `https://sso.example.com/realms/company`。另建服务客户端、启用 service accounts，授予 Realm 用户与组读取所需权限（常见配置为 `realm-management` 的 `view-users`、`query-users`、`query-groups`；如使用细粒度管理权限，确保能读取完整范围）。两个客户端必须位于同一 Realm。映射使用稳定 group ID。
- **Moka People**：在企业“对外接口设置”启用组织和员工数据接口，取得 `entCode`、组织接口 `apiCode`、员工接口 `apiCode`、API Key 和至少 2048 位 RSA 私钥。员工接口使用 v3 完整数据接口，不使用受操作用户权限限制的 v4。签名遵循厂商的 MD5withRSA 与原始参数排序规则；Basic 编码包含 API Key 后的冒号。这仅是上游读 API 的签名方式。
- **北森**：创建开放平台连接器并开通 `Organization/GetSubOrganizations`、`Employee/GetEmployeeOfOrganization`。配置 Key、Secret 与一个正整数根组织 OId。组织按一层一层读取，避免默认 20 层限制；员工按 200 条滚动分页读取，同一滚动 ID 可复用，10 秒滚动有效期内继续请求。组织和员工查询以 UTC+8 当前日期的生效记录为准。

OIDC 回调填写当前租户后台的 `/auth/identity-callback` 实际页面地址，包含部署基础路径。必须与供应商应用白名单完全一致，并通过现有后台 Origin 与域名租户校验。服务端换码，浏览器不接触应用 Secret。

## 同步与安全边界

登录与目录凭据分离；Entra 共用应用，但分别申请登录令牌和 Graph 应用令牌。五家 IAM 来源启用后会提供后台登录入口；HR 来源仅启动同步。

初次同步和每次配置变更先生成预览并人工应用，此后才自动应用同一版本的定时同步。HR 使用后台配置的同步间隔；登录来源沿用有效期一半的检查上限。零员工快照不会自动应用，需核对权限或组织范围后确认。网络失败、状态不可读、分页总数不一致、重复对象、循环组织、缺失父部门均拒绝整个快照，不应用部分结果。单次上限 20,000 个组织与用户对象、64 层组织；读取任务最长两分钟，大型目录需按实际接口耗时压测。

OIDC 发现的认证端点必须与 Issuer 同源，Google 仅额外接受其公开的固定端点。HTTP 不跟随重定向，分页地址限定原主机和原集合，防止凭据被带到外部地址。私有 Keycloak 域名由部署管理员加入 `VOGO_IDENTITY_HTTP_ALLOWED_ORIGINS`（逗号分隔的准确 `https://host[:port]`，无路径）；租户配置不能自行授权访问内网。自签名 CA 安装到服务器系统信任库，不能关闭 TLS 校验。回环、链路本地等特殊地址始终拒绝。

## 初始化与验证

所有来源使用当前 `public.sql`、`shared.sql` 初始化最终结构、约束和菜单。目录来源创建时必须明确提供组织归属，纯登录来源不携带组织配置；不提供历史约束升级、旧配置回退或旧身份自动补建员工的路径。

自动测试覆盖 OIDC 校验、浏览器绑定、五家目录快照与实时身份查询、HR 签名和滚动分页、停用状态、员工加密、备份密文重绑定及 PostgreSQL 不建号/不改权限边界。模拟供应商接口的通过不等同企业现场联调完成；上线还需各家真实应用凭据、同意的读取权限、回调白名单，以及在职/离职/组织移动样本。

本次本地验收：后端 `go test ./...` 通过（55 个有测试的包）；新增目录凭据流程另经 `go test ./internal/security/directory -run TestEnterprise -count=1` 验证。`TestIdentity*` 在专用 PostgreSQL 库的所有者及受限 `vogo_app` 角色下通过。相关模型由 `gf gen dao` 生成，API 契约同步生成。

前端 `pnpm -F @vben/web-antd-vogo run typecheck`、登录布局 3 项 Vitest 回归、变更文件 oxfmt 格式检查通过。浏览器在 `http://127.0.0.1:5666/admin/system/identity-source` 验证新增类型选择、Okta 登录/目录凭据、Moka 人事字段、北森根组织和连接器字段、HR 同步设置与按需展开的接入帮助，未保存模拟来源。页面无 JavaScript 错误，仍有项目既有的 Vben / Vue 开发提示。本地后端已更新并通过健康检查；前端使用开发服务，本轮未做整套发布打包。

## 官方资料

- [Okta 授权服务器](https://developer.okta.com/docs/concepts/auth-servers/)、[Core API 认证与分页](https://developer.okta.com/docs/reference/core-okta-api/)
- [Authing API v3](https://core.authing.cn/openapi/)
- [Microsoft Graph 用户列表](https://learn.microsoft.com/en-us/graph/api/user-list?view=graph-rest-1.0)、[权限参考](https://learn.microsoft.com/en-us/graph/permissions-reference)
- [Google Directory 用户列表](https://developers.google.com/workspace/admin/directory/reference/rest/v1/users/list)、[组织单位](https://developers.google.com/workspace/admin/directory/reference/rest/v1/orgunits)
- [Keycloak OIDC](https://www.keycloak.org/securing-apps/oidc-layers)、[Admin REST API](https://www.keycloak.org/docs-api/latest/rest-api/index.html)
- [Moka People API](https://people.mokahr.com/docs/api/view/v1.html)
- [北森开放平台](https://open.italent.cn/)、[公开开发指南](https://users.italent.cn/#/noAuthDocument?pageId=91423098&spaceKey=OpenPlatform2&hidden=true)
