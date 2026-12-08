package consts

// AgentSecretSettingsKey 是 Agent 配置 settings 里存敏感配置的保留键，值里的密钥都是信封（加解密见 internal/library/envelope）。
// 任务中心（jobcenter）、Agent 中心（agentmanager）和租户备份都要识别这个键；放在 consts 里，jobcenter 不必反过来依赖 agentmanager。
const AgentSecretSettingsKey = "__vogoServerSecretSettings"
