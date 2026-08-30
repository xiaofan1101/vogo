package agentmanager

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/dao"
	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/security/agentsecret"
)

const (
	secretTestCodeConfigurationNotFound   = "configuration_not_found"
	secretTestCodeSecretNotFound          = "secret_not_found"
	secretTestCodeKMSAuthenticationFailed = "kms_authentication_failed"
	secretTestCodeKMSDecryptionFailed     = "kms_decryption_failed"
	secretTestCodeKMSProviderUnavailable  = "kms_provider_unavailable"
)

type storedSecretTestError struct {
	code    string
	message string
	cause   error
}

func (e *storedSecretTestError) Error() string {
	if e.cause == nil {
		return e.message
	}
	return fmt.Sprintf("%s: %v", e.message, e.cause)
}

func (e *storedSecretTestError) Unwrap() error { return e.cause }

func (s *Service) ConfigurationSecretTest(ctx context.Context, configurationID int64, key string) (*agentmodel.ConfigurationSecretTestOutput, error) {
	if err := requireAllDataScope(ctx); err != nil {
		return nil, err
	}
	key = strings.TrimSpace(key)
	if configurationID <= 0 || !secretSettingKeyPattern.MatchString(key) {
		return nil, adminInputError("Agent 配置 ID 或敏感配置键无效")
	}
	result := &agentmodel.ConfigurationSecretTestOutput{
		TestedAt: time.Now().UTC().Format(time.RFC3339Nano),
		TraceId:  traceIDFromContext(ctx),
	}
	keyring, err := s.encryptionKeyring(ctx)
	if err != nil {
		return nil, err
	}
	tenantID := tenantIDFromContext(ctx)
	var selected storedSecretSetting
	selectedFound := false
	err = s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		var configuration entity.AgentConfiguration
		if scanErr := normalizeOptionalScan(tx.Model(dao.AgentConfiguration.Table()).Ctx(txCtx).
			Where(do.AgentConfiguration{Id: configurationID, TenantId: tenantID}).Scan(&configuration)); scanErr != nil {
			return scanErr
		}
		if configuration.Id == 0 {
			result.Code = secretTestCodeConfigurationNotFound
			result.Message = "Agent 配置不存在"
			return nil
		}
		settings, parseErr := jsonObject(configuration.Settings)
		if parseErr != nil {
			return parseErr
		}
		stored, parseErr := parseStoredSecretSettings(settings)
		if parseErr != nil {
			return parseErr
		}
		if stored != nil {
			for index := range stored.Items {
				if stored.Items[index].Key == key {
					selected = stored.Items[index]
					selectedFound = true
					break
				}
			}
		}
		if !selectedFound {
			result.Code = secretTestCodeSecretNotFound
			result.Message = "已保存的敏感配置不存在"
		}
		return nil
	})
	if err != nil || !selectedFound {
		return result, err
	}
	result.Provider = selected.Provider
	provider, testErr := testStoredSecret(ctx, keyringSecretCryptor(keyring), tenantID, configurationID, selected, agentsecret.DecryptKMS)
	result.Provider = provider
	if testErr == nil {
		result.Success = true
		return result, nil
	}
	result.Code, result.Message, _ = classifySecretTestError(testErr)
	g.Log().Errorf(ctx, "测试 Agent 敏感配置失败 configuration=%d key=%s provider=%s code=%s error=%s",
		configurationID, safeLogValue(key), safeLogValue(result.Provider), result.Code, agentManagerLogDetail(testErr))
	return result, nil
}

func testStoredSecret(ctx context.Context, cryptor secretCryptor, tenantID string, configurationID int64, item storedSecretSetting, decryptKMS kmsDecryptFunc) (string, error) {
	provider := strings.ToLower(strings.TrimSpace(item.Provider))
	if provider == "plaintext" {
		if item.ValueEnvelope == nil {
			return provider, newStoredSecretTestError(secretTestCodeKMSDecryptionFailed, "已保存的敏感配置无法解密", fmt.Errorf("plaintext secret value envelope is missing"))
		}
		plaintext, err := cryptor.decrypt(tenantID, configurationID, secretValuePurpose(item.Key), *item.ValueEnvelope)
		if err != nil {
			return provider, newStoredSecretTestError(secretTestCodeKMSDecryptionFailed, "已保存的敏感配置无法解密", err)
		}
		if err = validateResolvedSecret(plaintext); err != nil {
			return provider, newStoredSecretTestError(secretTestCodeKMSDecryptionFailed, "已保存的敏感配置内容无效", err)
		}
		return provider, nil
	}
	if !supportedSecretTestProvider(provider) {
		return provider, newStoredSecretTestError(secretTestCodeKMSProviderUnavailable, "KMS 提供商不可用", fmt.Errorf("unsupported KMS provider %q", provider))
	}
	auth, err := decryptStoredAuthWithCryptor(cryptor, tenantID, configurationID, item)
	if err != nil {
		return provider, newStoredSecretTestError(secretTestCodeKMSAuthenticationFailed, "KMS 认证配置无法使用", err)
	}
	config := item.kmsConfig(auth)
	if err = agentsecret.ValidateKMSConfig(config); err != nil {
		return provider, newStoredSecretTestError(secretTestCodeKMSAuthenticationFailed, "KMS 认证配置无法使用", err)
	}
	ciphertext, err := base64.StdEncoding.DecodeString(item.Ciphertext)
	if err != nil {
		return provider, newStoredSecretTestError(secretTestCodeKMSDecryptionFailed, "KMS 密文格式无效", err)
	}
	plaintext, err := decryptKMS(ctx, config, ciphertext)
	if err != nil {
		return provider, newStoredSecretTestError(secretTestCodeKMSDecryptionFailed, "KMS 解密测试失败，请检查凭据、权限、网络和密钥配置", err)
	}
	if err = validateResolvedSecret(plaintext); err != nil {
		return provider, newStoredSecretTestError(secretTestCodeKMSDecryptionFailed, "KMS 返回的明文内容无效", err)
	}
	return provider, nil
}

func supportedSecretTestProvider(provider string) bool {
	switch provider {
	case "aws", "gcp", "azure", "alibaba", "tencent", "huawei":
		return true
	default:
		return false
	}
}

func newStoredSecretTestError(code, message string, cause error) error {
	return &storedSecretTestError{code: code, message: message, cause: cause}
}

func classifySecretTestError(err error) (string, string, error) {
	var target *storedSecretTestError
	if errors.As(err, &target) {
		return target.code, target.message, target.cause
	}
	return secretTestCodeKMSDecryptionFailed, "敏感配置测试失败", err
}
