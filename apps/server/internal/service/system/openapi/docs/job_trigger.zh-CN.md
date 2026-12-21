触发业务范围里的任务执行一次。

## 请求

- 方法和路径：`POST /api/v1/job/trigger`
- 请求头：`Authorization: Bearer <API Token>`、`Content-Type: application/json`
- 请求体：

```json
{ "requestId": "external-request-001", "params": {} }
```

`requestId` 最多 64 个字符，用于幂等控制：同一任务的同一请求标识只创建一次执行，重复请求返回同一个执行；`params` 是任务参数。

## 返回

```json
{ "executionId": "2135036415040294912", "accepted": true }
```

## 常见错误

- `403`：Token 无效、已过期、应用未启用、接口未授权、来源 IP 不在白名单，或任务已停用、不允许 API 触发；
- `429`：超过应用的每分钟额度或每日配额。
