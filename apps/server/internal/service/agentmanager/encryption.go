package agentmanager

import (
	"context"

	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/consts"
	"vogo/internal/security/envelope"
)

// Agent 中心存数据库的密钥都用信封加密（internal/security/envelope），密文绑定租户、对象编号和下面的用途。
const (
	// PurposeCAPrivateKey 是运行环境 CA 私钥的用途，绑定租户和 CA 记录编号；
	// agent_certificate_authority.private_key_ciphertext 存 {"$vogoEncrypted": 信封}。
	PurposeCAPrivateKey = "agent_certificate_authority.private_key"
	// PurposeGatewayTLSPrivateKey 是网关 TLS 私钥的用途，绑定平台租户、对象编号 0；信封在平台系统配置的网关证书记录里。
	PurposeGatewayTLSPrivateKey = "agent_manager.gateway_tls.private_key"

	// purposeSecretValuePrefix、purposeKMSAuthPrefix 加上敏感配置的键名，分别是明文配置值和租户 KMS 访问信息的用途，
	// 绑定租户和 Agent 配置编号。
	purposeSecretValuePrefix = "agent_configuration.secret_value:"
	purposeKMSAuthPrefix     = "agent_configuration.kms_auth:"
)

func init() {
	// 存信封的字段，换主密钥后由重新加密任务按登记扫描。
	envelope.RegisterField(envelope.Field{Table: "shared.agent_certificate_authority", Column: "private_key_ciphertext", JSON: true})
	envelope.RegisterField(envelope.Field{Table: "shared.agent_configuration", Column: "settings", JSON: true})
	// 网关证书记录是平台租户 sys_config 里的一条 JSON（键 internal.agentManager.gatewayTls），私钥信封在 privateKeyEnvelope。
	envelope.RegisterField(envelope.Field{Table: "shared.sys_config", Column: "value", JSON: true})
}

func secretValuePurpose(key string) string { return purposeSecretValuePrefix + key }
func secretAuthPurpose(key string) string  { return purposeKMSAuthPrefix + key }

func secretBinding(tenantID string, configurationID int64, purpose string) envelope.Binding {
	return envelope.Binding{TenantID: tenantID, EntityID: configurationID, Purpose: purpose}
}

func caPrivateKeyBinding(tenantID string, authorityID int64) envelope.Binding {
	return envelope.Binding{TenantID: tenantID, EntityID: authorityID, Purpose: PurposeCAPrivateKey}
}

func gatewayPrivateKeyBinding() envelope.Binding {
	return envelope.Binding{TenantID: consts.DefaultTenantId, Purpose: PurposeGatewayTLSPrivateKey}
}

// sealCAPrivateKey 加密 CA 私钥，返回存进 private_key_ciphertext 的 {"$vogoEncrypted": 信封}。
func sealCAPrivateKey(ctx context.Context, tenantID string, authorityID int64, privateKeyPEM []byte) (*gjson.Json, error) {
	sealed, err := envelope.Encrypt(ctx, privateKeyPEM, caPrivateKeyBinding(tenantID, authorityID))
	if err != nil {
		return nil, err
	}
	return gjson.New(map[string]any{envelope.JSONKey: sealed}), nil
}

// caPrivateKeyEnvelope 取出 private_key_ciphertext 里的信封；结构不对时返回业务错误。
func caPrivateKeyEnvelope(value *gjson.Json) (string, error) {
	if value == nil || value.IsNil() {
		return "", adminBusinessError("agent.ca_private_key_ciphertext_invalid")
	}
	sealed, ok := envelope.JSONEnvelope(value.Map())
	if !ok {
		return "", adminBusinessError("agent.ca_private_key_ciphertext_invalid")
	}
	return sealed, nil
}
