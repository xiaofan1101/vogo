按文件格式读取一个命名空间当前发布的配置，返回原始文本。

## 请求

- 方法和路径：`GET /api/v1/configfiles/{format}/{appId}/{cluster}/{namespace}`
- 请求头：`Authorization: Bearer <API Token>`
- 路径参数：`format` 是 `properties`、`json`、`yaml`、`yml` 或 `text`，必须与命名空间的格式一致；其余参数同「读取配置」。

## 返回

响应体是配置文件的原文，`Content-Type` 按格式设置。没有变化时（带 `releaseKey`）返回 `304`。

## 常见错误

- `403`：Token 无效、已过期、应用未启用、接口未授权、来源 IP 不在白名单，或请求超出业务范围；
- `429`：超过应用的每分钟额度或每日配额。
