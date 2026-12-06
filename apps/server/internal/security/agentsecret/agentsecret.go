// Package agentsecret 是 Agent 配置里敏感配置的存储约定。放在独立的包里，是因为任务中心（jobcenter）也要识别这个键，
// 而 agentmanager 依赖 jobcenter，jobcenter 不能反过来依赖 agentmanager。加解密见 internal/security/envelope。
package agentsecret

// ConfigurationSecretSettingsKey 是 Agent 配置 settings 里存敏感配置的保留键，值里的密钥都是信封。
const ConfigurationSecretSettingsKey = "__vogoServerSecretSettings"
