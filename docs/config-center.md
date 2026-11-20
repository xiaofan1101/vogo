# 配置中心

## 功能边界

`shared.app_config` 只作为平台内部存储（例如 Agent 网关 TLS 材料），没有管理页面和接口，不参与配置中心的应用、环境、发布和客户端订阅流程。

“配置中心”是独立的一级菜单，面向租户自己的服务和应用，提供以下能力：

- 配置应用、环境、集群和数据中心管理
- properties、JSON、YAML、text 命名空间
- 配置草稿、类型校验、敏感值加密、导入导出和全局搜索
- 正常发布、双人审批、灰度发布、停止灰度、历史差异和回滚
- 同租户共享命名空间，本地配置覆盖共享配置
- 环境级接入令牌、可选命名空间范围、有效期和启停
- 客户端缓存协商、长轮询变更通知和实例版本上报

## 租户隔离

配置中心管理表与业务配置均位于租户数据 schema，所有表包含 `tenant_id`，共享 schema 下同时启用并强制执行 PostgreSQL RLS。独立 schema 租户沿用现有租户 `search_path` 机制。

客户端令牌只在 `public.config_access_key_locator` 保存 `key_id -> tenant_id/app_id/environment_id` 定位信息。完整令牌不落库，租户表只保存 SHA-256 哈希。请求先根据 Key ID 定位租户，再进入该租户事务并校验令牌哈希、状态、有效期、应用和环境。

客户端不能提交 `tenantId` 或环境编码来切换边界：

- 租户、配置应用和环境由令牌绑定。
- URL 中的 `appId` 必须与令牌绑定的应用编码完全一致。
- 令牌可限定允许读取的命名空间；空范围表示当前环境全部命名空间。
- 公共命名空间只能被同一租户、相同环境编码、集群编码和数据中心的其他应用显式关联。
- 敏感配置使用 AES-GCM 加密存储，管理端列表、搜索、导出、差异和操作日志均不返回明文。

配置中心菜单和管理权限也受租户套餐约束。平台管理员在套餐的“菜单权限”中按需勾选配置中心页面及操作权限；新建租户时会自动复制获授权的菜单并绑定给内置 `tenant_admin` 角色，既有租户则需在套餐保存后执行“同步套餐菜单”。服务端会自动补齐已选权限的页面和一级菜单祖先，但不会把未勾选的查看、编辑、发布、审批、回滚或接入管理权限一并放开。客户端令牌不依赖后台角色菜单，租户应用只需使用本租户创建的有效接入令牌。

## 管理流程

配置管理首屏展示应用目录，点击应用所在行即可进入该应用的配置工作台，行内编辑和删除按钮仍执行各自操作；再次点击“配置管理”菜单或使用工作台返回按钮会回到应用目录。新建配置应用时自动创建 `DEV`、`TEST`、`PROD` 三个环境，各环境包含一个 `default` 集群和一个 `application`（`properties`）命名空间，`PROD` 默认开启双人审批；以后新建环境或集群时也会自动生成相同的默认命名空间。进入工作台后按“环境与集群 -> 命名空间 -> 配置项 -> 发布”的顺序操作。创建命名空间时沿用当前工作台选中的应用、环境和集群上下文；管理接口只接收集群 ID，服务端在当前租户内根据集群推导应用归属，不需要也不允许用户填写内部应用 ID。环境编码、集群编码、数据中心以及命名空间名称和格式创建后不可修改，避免客户端地址和历史发布失配。

同一应用的配置可从当前命名空间使用“同步到环境”一次性复制到其他环境。系统按相同集群编码和数据中心匹配目标集群，并按相同命名空间名称同步；目标命名空间不存在时自动创建，存在但格式不一致时禁止同步。用户可以同步全部配置或表格中已选配置，并选择覆盖或保留目标环境中的同名配置键。同步会在一个事务内直接复制配置存储态，敏感值不会返回浏览器；所有目标只更新工作区草稿且各自独立，系统不会自动发布，也不会删除目标环境额外存在的配置键。用户应切换到目标环境检查差异后再按该环境的发布和审批规则发布。所选配置含敏感配置时，操作人必须持有“下发加密配置”（`config-center:secret:read`）权限，否则整次同步被拒绝；只同步普通配置不需要该权限。

命名空间可以删除，删除时会一并移除其配置项、发布记录、实例状态和其他应用指向它的共享关联。关联共享命名空间不会复制配置，而是让当前应用实时复用本租户其他应用已发布的公共命名空间；源和目标必须使用相同的环境编码、集群编码和数据中心，本地命名空间中的同名配置键优先于共享配置。

### 敏感配置跨环境和跨应用

敏感配置的密文只绑定租户和配置键，同步到其他环境或通过共享命名空间交给其他应用后，那里的 Token 都能读到明文。与签发读配置 Token 一致，只有持有“下发加密配置”权限的操作人才能把敏感配置交出去：

- 同步到其他环境：所选配置含敏感配置时需要该权限。
- 把命名空间设为公开（或重新启用已公开的命名空间）：命名空间含敏感配置时需要该权限。
- 建立、重新启用共享关联，或从回收站恢复共享关联：源命名空间含敏感配置时需要该权限。

“含敏感配置”指草稿（包括回收站中的配置项）或任一历史发布快照里有敏感配置，因为客户端读取的是发布快照，回滚和回收站恢复都能把历史中的敏感配置重新带回来。已公开命名空间的其他修改、取消公开、停用关联不需要该权限。

配置项保存到工作区草稿。发布时携带页面看到的 `draftVersion` 做乐观并发检查：

1. 未开启审批时立即生成不可变发布快照并生效。
2. 开启审批时进入 `pending`，且申请人不能审批自己的申请。
3. 审批等待期间若工作区继续修改，获批版本仍按申请时快照发布，新修改继续显示为未发布草稿。
4. 灰度发布必须配置客户端 IP 或标签规则；新灰度会停止旧灰度，正常发布会停止当前灰度。
5. 回滚生成新的发布记录。若回滚期间工作区未被继续编辑，工作区同步为目标快照；否则保留较新的草稿。

发布、审批、回滚、令牌创建/启停/删除等管理操作受独立权限码控制，并进入操作日志。配置值、快照和令牌会递归脱敏。

## 客户端接口

客户端接口沿用 Apollo ConfigService 的资源命名：读取配置使用 `/configs`，文件形式使用 `/configfiles`，变更监听使用 `/notifications/v2`。因此不会出现 `/config/configurations` 这种语义重复；`configurations` 只保留为 JSON 响应中的键值映射字段。Apollo 当前实现可参考 [ConfigController](https://github.com/apolloconfig/apollo/blob/master/apollo-configservice/src/main/java/com/ctrip/framework/apollo/configservice/controller/ConfigController.java)、[ConfigFileController](https://github.com/apolloconfig/apollo/blob/master/apollo-configservice/src/main/java/com/ctrip/framework/apollo/configservice/controller/ConfigFileController.java) 和 [NotificationControllerV2](https://github.com/apolloconfig/apollo/blob/master/apollo-configservice/src/main/java/com/ctrip/framework/apollo/configservice/controller/NotificationControllerV2.java)。

所有客户端请求都需要：

```http
Authorization: Bearer <config-center-token>
```

### 读取 JSON 配置

```http
GET /api/v1/configs/{appId}/{cluster}/{namespace}
```

可选查询参数：

- `dataCenter`：优先匹配指定数据中心，找不到时回退到该集群的默认数据中心。实例上报记录实际命中集群的数据中心，不记录客户端填写的值。
- `labels`：JSON 对象，例如 `{"region":"ap-southeast-1","version":"canary"}`，用于灰度规则并随实例上报保存；最多 20 个键，键不超过 64 个字符，值不超过 256 个字符，超出返回参数错误。
- `releaseKey`：客户端已有版本；与服务端一致时返回 `304 Not Modified`。

也可发送 `If-None-Match: "<release-key>"`。成功响应直接返回客户端协议，不套后台统一响应结构：

```json
{
  "appId": "order-service",
  "cluster": "default",
  "namespaceName": "application",
  "releaseKey": "<release-key>",
  "configurations": {
    "request.timeout": "3000"
  }
}
```

### 读取原始文件

```http
GET /api/v1/configfiles/{format}/{appId}/{cluster}/{namespace}
```

`format` 必须与命名空间格式一致，支持 `properties`、`json`、`yaml`、`yml`、`text`。Apollo 原生接口分别使用 `/configfiles/...`、`/configfiles/json/...` 和 `/configfiles/raw/...`；本项目统一为显式 `{format}` 段，以覆盖更多格式并避免根据后缀猜测响应类型。查询参数、ETag 和 `304` 语义与 JSON 配置接口相同。原始文件接口与 JSON 接口使用同一套令牌绑定和 `appId` 精确校验，不从路径位置猜测鉴权应用。响应统一带 `X-Content-Type-Options: nosniff`，禁止浏览器按内容猜测类型；不提供 XML 格式，避免租户编写的内容以同源 XML 文档执行脚本。

### 长轮询通知

```http
GET /api/v1/notifications/v2?appId={appId}&cluster={cluster}&dataCenter={dataCenter}&notifications={urlEncodedJson}
```

`notifications` 是 URL 编码后的数组，按命名空间名去重（同名保留最小的通知 ID），去重后最多 100 个命名空间，超出返回参数错误。首次订阅使用 `-1`：

```json
[{ "namespaceName": "application", "notificationId": -1 }]
```

有新发布时返回最新通知 ID：

```json
[{ "namespaceName": "application", "notificationId": 123456789 }]
```

超时无变更返回 `304 Not Modified` 且无响应体。客户端收到变更后重新调用 `/configs` 或 `/configfiles` 拉取配置。

服务端处理方式：

- 每个请求先在一个租户事务里做一次完整检查：复核授权、解析本地和共享命名空间、查询最新通知，查询次数固定，不随命名空间数增长。已有变更时立即返回。
- 进入等待后不再逐连接查库。同一租户的长轮询共用一个变更观察者，每秒查询一次该租户各命名空间的最新通知，查到变化后唤醒等待者，由各连接在内存中比较；其他服务实例写入的发布同样会在一秒内被发现。等待期间新增或删除的共享关联在下一次请求时生效。
- 等待期间每 10 秒复核一次授权，同一凭据的长轮询共用复核结果；Token 停用、过期、缩小命名空间范围或接口停用后，等待中的长轮询最迟约 20 秒断开并返回无权限错误。
- 并发上限按服务实例计数：每个凭据（Token 或公开接口的 `publicKey`）500 条、每个租户 1000 条、每个实例 5000 条。Apollo 客户端每个进程只保持一条长轮询，同一环境的 Token 通常由服务的全部实例共用，上限按此留出余量。`publicKey` 任何人都拿得到，公开接口的长轮询另有上限：同一 IP 50 条，每个租户和每个实例各只占一半名额，用公开地址挂满连接也挤不掉 Token 客户端；同一出口 IP 后面的大批服务实例应改用 Token。超出时立即返回参数错误（HTTP 400，错误码与登录限流一致，消息为“配置变更订阅连接过多，请稍后重试”），不排队；客户端应按失败退避后重试，Apollo 客户端默认如此。连接断开、超时或出错都会归还名额。

## 部署配置

生产部署前必须通过安全配置注入 `configCenter.configAesKey`，长度为 16、24 或 32 字节，并保证所有实例使用同一密钥；生产模式下使用仓库默认密钥会直接报错。敏感配置的密文绑定租户和配置键，复制到其他租户或其他配置键后无法解密，保留原密文时不能修改配置键。`configCenter.longPollTimeoutSeconds` 默认 30 秒，服务端限制在 1 到 60 秒。

接入令牌只在创建成功后展示一次；关闭弹窗后不能找回，只能删除并重新创建。
