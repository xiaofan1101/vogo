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
	"vogo/internal/i18n"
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

// storedSecretTestError 是敏感配置测试失败的分类：code 是稳定的失败类别，message 是给管理员看的提示，cause 只写服务器日志。
type storedSecretTestError struct {
	code    string
	message i18n.Message
	cause   error
}

func (e *storedSecretTestError) Error() string {
	text := i18n.Text(i18n.Default, e.message.Key, e.message.Params)
	if e.cause == nil {
		return text
	}
	return fmt.Sprintf("%s: %v", text, e.cause)
}

func (e *storedSecretTestError) Unwrap() error { return e.cause }

func (s *Service) ConfigurationSecretTest(ctx context.Context, configurationID int64, key string) (*agentmodel.ConfigurationSecretTestOutput, error) {
	if err := requireAllDataScope(ctx); err != nil {
		return nil, err
	}
	key = strings.TrimSpace(key)
	if configurationID <= 0 || !secretSettingKeyPattern.MatchString(key) {
		return nil, adminInputError("agent.secret_test_input_invalid")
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
			result.Message = i18n.T(ctx, "agent.secret_test_configuration_not_found", nil)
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
			result.Message = i18n.T(ctx, "agent.secret_test_secret_not_found", nil)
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
	code, message, _ := classifySecretTestError(testErr)
	result.Code, result.Message = code, i18n.Render(ctx, message)
	g.Log().Errorf(ctx, "测试 Agent 敏感配置失败 configuration=%d key=%s provider=%s code=%s error=%s",
		configurationID, safeLogValue(key), safeLogValue(result.Provider), result.Code, agentManagerLogDetail(testErr))
	return result, nil
}

func testStoredSecret(ctx context.Context, cryptor secretCryptor, tenantID string, configurationID int64, item storedSecretSetting, decryptKMS kmsDecryptFunc) (string, error) {
	provider := strings.ToLower(strings.TrimSpace(item.Provider))
	if provider == "plaintext" {
		if item.ValueEnvelope == nil {
			return provider, newStoredSecretTestError(secretTestCodeKMSDecryptionFailed, i18n.M("agent.secret_test_decrypt_failed"), fmt.Errorf("plaintext secret value envelope is missing"))
		}
		plaintext, err := cryptor.decrypt(tenantID, configurationID, secretValuePurpose(item.Key), *item.ValueEnvelope)
		if err != nil {
			return provider, newStoredSecretTestError(secretTestCodeKMSDecryptionFailed, i18n.M("agent.secret_test_decrypt_failed"), err)
		}
		if err = validateResolvedSecret(plaintext); err != nil {
			return provider, newStoredSecretTestError(secretTestCodeKMSDecryptionFailed, i18n.M("agent.secret_test_value_invalid"), err)
		}
		return provider, nil
	}
	if !supportedSecretTestProvider(provider) {
		return provider, newStoredSecretTestError(secretTestCodeKMSProviderUnavailable, i18n.M("agent.secret_test_provider_unavailable"), fmt.Errorf("unsupported KMS provider %q", provider))
	}
	auth, err := decryptStoredAuthWithCryptor(cryptor, tenantID, configurationID, item)
	if err != nil {
		return provider, newStoredSecretTestError(secretTestCodeKMSAuthenticationFailed, i18n.M("agent.secret_test_auth_unusable"), err)
	}
	config := item.kmsConfig(auth)
	if err = agentsecret.ValidateKMSConfig(config); err != nil {
		return provider, newStoredSecretTestError(secretTestCodeKMSAuthenticationFailed, i18n.M("agent.secret_test_auth_unusable"), err)
	}
	ciphertext, err := base64.StdEncoding.DecodeString(item.Ciphertext)
	if err != nil {
		return provider, newStoredSecretTestError(secretTestCodeKMSDecryptionFailed, i18n.M("agent.secret_test_ciphertext_invalid"), err)
	}
	plaintext, err := decryptKMS(ctx, config, ciphertext)
	if err != nil {
		return provider, newStoredSecretTestError(secretTestCodeKMSDecryptionFailed, i18n.M("agent.secret_test_kms_decrypt_failed"), err)
	}
	if err = validateResolvedSecret(plaintext); err != nil {
		return provider, newStoredSecretTestError(secretTestCodeKMSDecryptionFailed, i18n.M("agent.secret_test_plaintext_invalid"), err)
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

func newStoredSecretTestError(code string, message i18n.Message, cause error) error {
	return &storedSecretTestError{code: code, message: message, cause: cause}
}

func classifySecretTestError(err error) (string, i18n.Message, error) {
	var target *storedSecretTestError
	if errors.As(err, &target) {
		return target.code, target.message, target.cause
	}
	return secretTestCodeKMSDecryptionFailed, i18n.M("agent.secret_test_failed"), err
}
