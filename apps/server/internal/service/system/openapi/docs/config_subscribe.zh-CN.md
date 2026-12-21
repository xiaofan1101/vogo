长轮询订阅配置变更：有命名空间发布新配置时返回，否则最长挂起约 60 秒后返回 `304`，客户端随即再发起下一次请求。

## 请求

- 方法和路径：`GET /api/v1/notifications/v2`
- 请求头：`Authorization: Bearer <API Token>`
- 查询参数：
  - `appId`、`cluster`：同「读取配置」；
  - `notifications`：JSON 数组，例如 `[{"namespaceName":"application","notificationId":-1}]`，`notificationId` 是客户端已知的通知编号。

## 返回

```json
[{ "namespaceName": "application", "notificationId": 102 }]
```

收到变化后再调用「读取配置」取新值。每个 Token 同时最多 500 条长轮询，超出时返回参数错误，请退避后重试。

## 常见错误

- `403`：Token 无效、已过期、应用未启用、接口未授权、来源 IP 不在白名单，或请求超出业务范围；
- `429`：超过应用的每日配额。
