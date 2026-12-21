# 客户端 IP 与反向代理

默认以 TCP 直连地址作为客户端 IP，忽略 X-Forwarded-For、X-Real-IP 和 Forwarded。审计、会员短信与企业登录限流、配置中心客户端信息统一使用 BusinessContext 中的已解析 IP。后台登录限流、登录失败锁定和全站统一请求限流（`internal/library/ratelimit`）按来源计数时，IPv6 聚合到所在 /64（`clientip.Bucket`），IPv4 不变；登录日志仍记录完整地址。一个站点或免费隧道通常拿到整个 /48（65536 个 /64），开放接口公开凭据的额度和配置长轮询的公开名额在 /64 之外再按网络桶计数（`clientip.NetworkBucket`：IPv6 按所在 /48，IPv4 就是单个地址本身），一个网络桶最多占 `clientip.NetworkBucketIPShares`（4）个 IP 桶的份额，IPv4 行为不变。

后台登录 IP 白名单、全局 IP 黑名单、登录日志的归属地和异常登录提醒也使用这个已解析的 IP（见 [登录安全](login-security.md)）：没有配置可信代理时，所有请求的 IP 都是代理地址，白名单要么全放、要么全挡。

反向代理部署时，平台管理员在后台「安全中心 → 网络安全 → 网络访问 → 可信反向代理」每行填一个 **Server 实际看到的代理出口地址**。例如仅本机 Nginx 访问 Server：

```text
127.0.0.1/32
::1/128
```

留空表示不信任代理。CIDR 必须有效，禁止信任所有地址的 `/0`。保存时按新设置重新识别保存人这次请求的 IP，识别出的 IP 不在平台的后台登录 IP 白名单里、或在全局 IP 黑名单里时拒绝保存，避免把自己锁在后台外面。本机保存后立即生效，其他服务器最迟一分钟后生效。此项属于部署信任边界，只有平台能改，租户看不到。

单层边缘代理建议覆盖客户端提供的转发头：

```nginx
location /api/ {
    proxy_pass http://127.0.0.1:8888;
    proxy_set_header Host $http_host;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_set_header X-Forwarded-For $remote_addr;
}
```

多层代理应由可信节点维护 X-Forwarded-For 链，Server 先验证直连节点，再从右向左跳过可信节点，遇到第一个非可信地址立即停止，不能从左侧取值。客户端 IP 只处理 X-Forwarded-For；不混用其他头。空项、非 IP、超过 32 跳或 8 KiB 的链一律忽略，回到直连地址。IPv4 映射 IPv6 统一为 IPv4。

请求协议由 `clientip.Resolver.Scheme` 判断。TLS 直连为 `https`。直连地址可信时取最后一个 `X-Forwarded-Proto` 头的最后一项，也就是直连可信代理写入的值，等于 `https`（不区分大小写）才是 `https`。其余都是 `http`。这个协议用于[浏览器会话](browser-session.md)的 HTTPS 和同源检查、是否发送 HSTS，以及 robots.txt、sitemap.xml 里绝对地址的协议。代理要覆盖该头，保留外部 Host 和非默认端口，并把 `/robots.txt`、`/sitemap.xml` 一并转发给 Server。

网络仍应限制后端只被预期代理访问。生产代理 CIDR 和网络可达性须按实际部署核验，本地单元测试不能替代网络拓扑验收。

验证包含直接访问伪造头、可信代理、多跳伪造前缀、IPv6、坏头、超长链、保存时拒绝全网信任和无效网段、改可信代理时防止保存人把自己锁在后台外面，以及库里的值无效时（例如从旧备份恢复）沿用当前设置并记警告。主动补充的逻辑是拒绝全网信任及转发链大小限制，用于维持明确且有界的安全边界。
