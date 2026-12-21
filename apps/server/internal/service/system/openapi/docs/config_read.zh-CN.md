读取一个命名空间当前发布的配置，返回键值对。

## 请求

- 方法和路径：`GET /api/v1/configs/{appId}/{cluster}/{namespace}`
- 请求头：`Authorization: Bearer <API Token>`
- 路径参数：
  - `appId`：配置应用的编码，必须是应用业务范围里的配置应用；
  - `cluster`：集群编码，一般是 `default`；
  - `namespace`：命名空间名称，必须在业务范围的命名空间白名单里。
- 查询参数：`releaseKey`（可选）：客户端已有的发布版本，没有变化时返回 `304`。

## 返回

```json
{ "appId": "order-service", "cluster": "default", "namespaceName": "application", "releaseKey": "20261221-0001", "configurations": { "db.host": "10.0.0.8" } }
```

加密配置按明文返回，请只在服务端调用并妥善保存。

## 常见错误

- `403`：Token 无效、已过期、应用未启用、接口未授权、来源 IP 不在白名单，或请求超出业务范围；
- `429`：超过应用的每分钟额度或每日配额。
