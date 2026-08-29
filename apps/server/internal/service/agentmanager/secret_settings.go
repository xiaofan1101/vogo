package agentmanager

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/security/agentsecret"
)

const (
	secretSettingsStorageKey = agentsecret.ConfigurationSecretSettingsKey
	runtimeSecretsKey        = "__vogoRuntimeSecrets"
	maxSecretSettings        = 64
	maxResolvedSecretBytes   = 64 * 1024
	maxResolvedSettingsBytes = 512 * 1024
	maxStoredSecretBytes     = 1024 * 1024
)

var secretSettingKeyPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.-]{0,127}$`)

type storedSecretSettings struct {
	Version int                   `json:"version"`
	Items   []storedSecretSetting `json:"items"`
}

type storedSecretSetting struct {
	Key           string                `json:"key"`
	Provider      string                `json:"provider"`
	Ciphertext    string                `json:"ciphertext,omitempty"`
	KeyId         string                `json:"keyId,omitempty"`
	Region        string                `json:"region,omitempty"`
	Endpoint      string                `json:"endpoint,omitempty"`
	VaultUrl      string                `json:"vaultUrl,omitempty"`
	KeyVersion    string                `json:"keyVersion,omitempty"`
	Algorithm     string                `json:"algorithm,omitempty"`
	AuthMethod    string                `json:"authMethod,omitempty"`
	ValueEnvelope *agentsecret.Envelope `json:"valueEnvelope,omitempty"`
	AuthEnvelope  *agentsecret.Envelope `json:"authEnvelope,omitempty"`
}

type kmsDecryptFunc func(context.Context, agentsecret.KMSConfig, []byte) ([]byte, error)

type secretCryptor struct {
	encrypt func(string, int64, string, []byte) (agentsecret.Envelope, error)
	decrypt func(string, int64, string, agentsecret.Envelope) ([]byte, error)
}

func prepareSecretSettings(masterKey []byte, tenantID string, configurationID int64, inputs []agentmodel.SecretSettingSaveInput, existing *storedSecretSettings) (*storedSecretSettings, error) {
	return prepareSecretSettingsWithCryptor(legacySecretCryptor(masterKey), tenantID, configurationID, inputs, existing)
}

func prepareSecretSettingsWithKeyring(keyring agentsecret.Keyring, tenantID string, configurationID int64, inputs []agentmodel.SecretSettingSaveInput, existing *storedSecretSettings) (*storedSecretSettings, error) {
	return prepareSecretSettingsWithCryptor(keyringSecretCryptor(keyring), tenantID, configurationID, inputs, existing)
}

func prepareSecretSettingsWithCryptor(cryptor secretCryptor, tenantID string, configurationID int64, inputs []agentmodel.SecretSettingSaveInput, existing *storedSecretSettings) (*storedSecretSettings, error) {
	if len(inputs) > maxSecretSettings {
		return nil, adminInputError("Agent 敏感配置不能超过 64 项")
	}
	existingByKey := make(map[string]storedSecretSetting)
	if existing != nil {
		for _, item := range existing.Items {
			existingByKey[item.Key] = item
		}
	}
	seen := make(map[string]struct{}, len(inputs))
	result := &storedSecretSettings{Version: 1, Items: make([]storedSecretSetting, 0, len(inputs))}
	for _, input := range inputs {
		input.Key = strings.TrimSpace(input.Key)
		input.Provider = strings.ToLower(strings.TrimSpace(input.Provider))
		input.AuthMethod = strings.ToLower(strings.TrimSpace(input.AuthMethod))
		if input.AuthMethod == "" && input.Provider != "plaintext" {
			input.AuthMethod = "default"
		}
		if !secretSettingKeyPattern.MatchString(input.Key) || input.Key == secretSettingsStorageKey {
			return nil, adminInputError("Agent 敏感配置键必须以字母开头，且只能包含字母、数字、点、下划线和连字符")
		}
		if _, duplicated := seen[input.Key]; duplicated {
			return nil, adminInputError("Agent 敏感配置键不能重复")
		}
		seen[input.Key] = struct{}{}
		previous, hasPrevious := existingByKey[input.Key]
		stored := storedSecretSetting{
			Key: input.Key, Provider: input.Provider, Ciphertext: strings.TrimSpace(input.Ciphertext),
			KeyId: strings.TrimSpace(input.KeyId), Region: strings.TrimSpace(input.Region),
			Endpoint: strings.TrimSpace(input.Endpoint), VaultUrl: strings.TrimSpace(input.VaultUrl),
			KeyVersion: strings.TrimSpace(input.KeyVersion), Algorithm: strings.TrimSpace(input.Algorithm),
			AuthMethod: input.AuthMethod,
		}
		sameSource := hasPrevious && previous.Provider == stored.Provider
		switch stored.Provider {
		case "plaintext":
			stored.AuthMethod = ""
			if input.Value != "" {
				if err := validateResolvedSecret([]byte(input.Value)); err != nil {
					return nil, err
				}
				envelope, err := cryptor.encrypt(tenantID, configurationID, secretValuePurpose(input.Key), []byte(input.Value))
				if err != nil {
					return nil, err
				}
				stored.ValueEnvelope = &envelope
			} else if sameSource && previous.ValueEnvelope != nil {
				stored.ValueEnvelope = previous.ValueEnvelope
			} else {
				return nil, adminInputError("新增 plaintext 敏感配置时必须填写明文值")
			}
		case "aws", "gcp", "azure", "alibaba", "tencent", "huawei":
			if stored.Ciphertext == "" && sameSource {
				stored.Ciphertext = previous.Ciphertext
			}
			if stored.Ciphertext == "" {
				return nil, adminInputError("云 KMS 敏感配置必须填写 Base64 密文")
			}
			if _, err := base64.StdEncoding.DecodeString(stored.Ciphertext); err != nil {
				return nil, adminInputError("云 KMS 密文必须使用 Base64 编码")
			}
			auth := trimmedStringMap(input.AuthConfig)
			if len(auth) > 64 {
				return nil, adminInputError("云认证配置不能超过 64 个字段")
			}
			if len(auth) > 0 {
				raw, err := json.Marshal(auth)
				if err != nil || len(raw) > 64*1024 {
					return nil, adminInputError("云认证配置不能超过 64 KiB")
				}
				envelope, err := cryptor.encrypt(tenantID, configurationID, secretAuthPurpose(input.Key), raw)
				if err != nil {
					return nil, err
				}
				stored.AuthEnvelope = &envelope
			} else if sameSource && previous.AuthMethod == stored.AuthMethod && previous.AuthEnvelope != nil {
				stored.AuthEnvelope = previous.AuthEnvelope
			}
			resolvedAuth, err := decryptStoredAuthWithCryptor(cryptor, tenantID, configurationID, stored)
			if err != nil {
				return nil, err
			}
			if err = agentsecret.ValidateKMSConfig(stored.kmsConfig(resolvedAuth)); err != nil {
				return nil, adminInputError(err.Error())
			}
		default:
			return nil, adminInputError("Agent 敏感配置来源不受支持")
		}
		result.Items = append(result.Items, stored)
	}
	sort.SliceStable(result.Items, func(i, j int) bool { return result.Items[i].Key < result.Items[j].Key })
	if raw, err := json.Marshal(result); err != nil || len(raw) > maxStoredSecretBytes {
		return nil, adminInputError("Agent 敏感配置加密后不能超过 1 MiB")
	}
	return result, nil
}

func summarizeSecretSettings(stored *storedSecretSettings) []agentmodel.SecretSettingItem {
	if stored == nil {
		return []agentmodel.SecretSettingItem{}
	}
	items := make([]agentmodel.SecretSettingItem, 0, len(stored.Items))
	for _, item := range stored.Items {
		items = append(items, agentmodel.SecretSettingItem{
			Key: item.Key, Provider: item.Provider, Ciphertext: item.Ciphertext,
			KeyId: item.KeyId, Region: item.Region, Endpoint: item.Endpoint, VaultUrl: item.VaultUrl,
			KeyVersion: item.KeyVersion, Algorithm: item.Algorithm, AuthMethod: item.AuthMethod,
			Configured: item.ValueEnvelope != nil || item.Ciphertext != "", AuthConfigured: item.AuthEnvelope != nil,
		})
	}
	return items
}

func resolveSecretSettings(ctx context.Context, masterKey []byte, tenantID string, configurationID int64, stored *storedSecretSettings, decryptKMS kmsDecryptFunc) (map[string]any, error) {
	return resolveSecretSettingsWithCryptor(ctx, legacySecretCryptor(masterKey), tenantID, configurationID, stored, decryptKMS)
}

func resolveSecretSettingsWithKeyring(ctx context.Context, keyring agentsecret.Keyring, tenantID string, configurationID int64, stored *storedSecretSettings, decryptKMS kmsDecryptFunc) (map[string]any, error) {
	return resolveSecretSettingsWithCryptor(ctx, keyringSecretCryptor(keyring), tenantID, configurationID, stored, decryptKMS)
}

func resolveSecretSettingsWithCryptor(ctx context.Context, cryptor secretCryptor, tenantID string, configurationID int64, stored *storedSecretSettings, decryptKMS kmsDecryptFunc) (map[string]any, error) {
	result := make(map[string]any)
	if stored == nil {
		return result, nil
	}
	for _, item := range stored.Items {
		var plaintext []byte
		var err error
		if item.Provider == "plaintext" {
			if item.ValueEnvelope == nil {
				return nil, fmt.Errorf("Agent sensitive setting %q has no encrypted value", item.Key)
			}
			plaintext, err = cryptor.decrypt(tenantID, configurationID, secretValuePurpose(item.Key), *item.ValueEnvelope)
		} else {
			auth, decryptErr := decryptStoredAuthWithCryptor(cryptor, tenantID, configurationID, item)
			if decryptErr != nil {
				return nil, decryptErr
			}
			config := item.kmsConfig(auth)
			if validateErr := agentsecret.ValidateKMSConfig(config); validateErr != nil {
				return nil, fmt.Errorf("Agent sensitive setting %q contains unsafe KMS authentication: %w", item.Key, validateErr)
			}
			ciphertext, decodeErr := base64.StdEncoding.DecodeString(item.Ciphertext)
			if decodeErr != nil {
				return nil, fmt.Errorf("Agent sensitive setting %q contains invalid KMS ciphertext", item.Key)
			}
			plaintext, err = decryptKMS(ctx, config, ciphertext)
		}
		if err != nil {
			return nil, fmt.Errorf("resolve Agent sensitive setting %q: %w", item.Key, err)
		}
		if err = validateResolvedSecret(plaintext); err != nil {
			return nil, fmt.Errorf("resolve Agent sensitive setting %q: %w", item.Key, err)
		}
		result[item.Key] = string(plaintext)
	}
	raw, err := json.Marshal(result)
	if err != nil || len(raw) > maxResolvedSettingsBytes {
		return nil, fmt.Errorf("resolved Agent sensitive settings exceed 512 KiB")
	}
	return result, nil
}

func parseStoredSecretSettings(settings map[string]any) (*storedSecretSettings, error) {
	value, exists := settings[secretSettingsStorageKey]
	if !exists {
		return nil, nil
	}
	delete(settings, secretSettingsStorageKey)
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("marshal Agent sensitive settings: %w", err)
	}
	var stored storedSecretSettings
	if err = json.Unmarshal(raw, &stored); err != nil || stored.Version != 1 {
		return nil, fmt.Errorf("invalid Agent sensitive settings envelope")
	}
	return &stored, nil
}

func storeSecretSettings(settings map[string]any, stored *storedSecretSettings) map[string]any {
	result := make(map[string]any, len(settings)+1)
	for key, value := range settings {
		result[key] = value
	}
	if stored != nil && len(stored.Items) > 0 {
		result[secretSettingsStorageKey] = stored
	}
	return result
}

func validateSecretSettingCollisions(settings map[string]any, secrets []agentmodel.SecretSettingItem) error {
	if _, exists := settings[secretSettingsStorageKey]; exists {
		return adminInputError("远程配置包含保留键")
	}
	if _, exists := settings[runtimeSecretsKey]; exists {
		return adminInputError("远程配置包含保留键")
	}
	for _, secret := range secrets {
		if _, exists := settings[secret.Key]; exists {
			return adminInputError("远程配置与敏感配置不能使用相同的键")
		}
	}
	return nil
}

func decryptStoredAuth(masterKey []byte, tenantID string, configurationID int64, item storedSecretSetting) (map[string]string, error) {
	return decryptStoredAuthWithCryptor(legacySecretCryptor(masterKey), tenantID, configurationID, item)
}

func decryptStoredAuthWithCryptor(cryptor secretCryptor, tenantID string, configurationID int64, item storedSecretSetting) (map[string]string, error) {
	if item.AuthEnvelope == nil {
		return map[string]string{}, nil
	}
	raw, err := cryptor.decrypt(tenantID, configurationID, secretAuthPurpose(item.Key), *item.AuthEnvelope)
	if err != nil {
		return nil, err
	}
	auth := make(map[string]string)
	if err = json.Unmarshal(raw, &auth); err != nil {
		return nil, fmt.Errorf("invalid encrypted cloud authentication configuration")
	}
	return auth, nil
}

func (item storedSecretSetting) kmsConfig(auth map[string]string) agentsecret.KMSConfig {
	return agentsecret.KMSConfig{
		Provider: item.Provider, KeyID: item.KeyId, Region: item.Region, Endpoint: item.Endpoint,
		VaultURL: item.VaultUrl, KeyVersion: item.KeyVersion, Algorithm: item.Algorithm,
		AuthMethod: item.AuthMethod, Auth: auth,
	}
}

func validateResolvedSecret(value []byte) error {
	if len(value) == 0 || len(value) > maxResolvedSecretBytes {
		return adminInputError("Agent 敏感配置明文必须在 1 字节到 64 KiB 之间")
	}
	if !utf8.Valid(value) || strings.ContainsRune(string(value), '\x00') {
		return adminInputError("Agent 敏感配置明文必须是有效 UTF-8 且不能包含 NUL")
	}
	return nil
}

func trimmedStringMap(values map[string]string) map[string]string {
	result := make(map[string]string)
	for key, value := range values {
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if key != "" && value != "" {
			result[key] = value
		}
	}
	return result
}

func secretValuePurpose(key string) string { return "agent_configuration.secret_value:" + key }
func secretAuthPurpose(key string) string  { return "agent_configuration.kms_auth:" + key }

func legacySecretCryptor(key []byte) secretCryptor {
	return secretCryptor{
		encrypt: func(tenantID string, entityID int64, purpose string, plaintext []byte) (agentsecret.Envelope, error) {
			return agentsecret.Encrypt(key, tenantID, entityID, purpose, plaintext)
		},
		decrypt: func(tenantID string, entityID int64, purpose string, envelope agentsecret.Envelope) ([]byte, error) {
			return agentsecret.Decrypt(key, tenantID, entityID, purpose, envelope)
		},
	}
}

func keyringSecretCryptor(keyring agentsecret.Keyring) secretCryptor {
	return secretCryptor{
		encrypt: func(tenantID string, entityID int64, purpose string, plaintext []byte) (agentsecret.Envelope, error) {
			return agentsecret.EncryptWithKeyring(keyring, tenantID, entityID, purpose, plaintext)
		},
		decrypt: func(tenantID string, entityID int64, purpose string, envelope agentsecret.Envelope) ([]byte, error) {
			plaintext, _, err := agentsecret.DecryptWithKeyring(keyring, tenantID, entityID, purpose, envelope)
			return plaintext, err
		},
	}
}

func applySecretSettingsMode(masterKey []byte, tenantID string, configurationID int64, mode string, inputs []agentmodel.SecretSettingSaveInput, existing *storedSecretSettings) (*storedSecretSettings, error) {
	cryptor := legacySecretCryptor(masterKey)
	result, err := applySecretSettingsModeWithCryptor(cryptor, tenantID, configurationID, mode, inputs, existing, false)
	if err != nil {
		return nil, err
	}
	if err = validateStoredKMSSettingsWithCryptor(cryptor, tenantID, configurationID, result); err != nil {
		return nil, adminInputError(err.Error())
	}
	return result, nil
}

func applySecretSettingsModeWithKeyring(keyring agentsecret.Keyring, tenantID string, configurationID int64, mode string, inputs []agentmodel.SecretSettingSaveInput, existing *storedSecretSettings) (*storedSecretSettings, error) {
	cryptor := keyringSecretCryptor(keyring)
	normalizedMode := strings.ToLower(strings.TrimSpace(mode))
	var result *storedSecretSettings
	var err error
	if (normalizedMode == "" || normalizedMode == "preserve") && len(inputs) == 0 {
		result, err = rotateStoredSecretSettingsWithKeyring(keyring, tenantID, configurationID, existing)
	} else {
		result, err = applySecretSettingsModeWithCryptor(cryptor, tenantID, configurationID, mode, inputs, existing, false)
	}
	if err != nil {
		return nil, err
	}
	if err = validateStoredKMSSettingsWithCryptor(cryptor, tenantID, configurationID, result); err != nil {
		return nil, adminInputError(err.Error())
	}
	return result, nil
}

func validateStoredKMSSettingsWithCryptor(cryptor secretCryptor, tenantID string, configurationID int64, stored *storedSecretSettings) error {
	if stored == nil {
		return nil
	}
	for _, item := range stored.Items {
		if item.Provider == "plaintext" {
			continue
		}
		auth, err := decryptStoredAuthWithCryptor(cryptor, tenantID, configurationID, item)
		if err != nil {
			return fmt.Errorf("Agent sensitive setting %q authentication cannot be opened: %w", item.Key, err)
		}
		if err = agentsecret.ValidateKMSConfig(item.kmsConfig(auth)); err != nil {
			return fmt.Errorf("Agent sensitive setting %q contains unsafe KMS authentication: %w", item.Key, err)
		}
	}
	return nil
}

func applySecretSettingsModeWithCryptor(cryptor secretCryptor, tenantID string, configurationID int64, mode string, inputs []agentmodel.SecretSettingSaveInput, existing *storedSecretSettings, rotate bool) (*storedSecretSettings, error) {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", "preserve":
		if len(inputs) != 0 {
			return nil, adminInputError("保留 Agent 敏感配置时不能同时提交配置项；如需替换请使用 replace 模式")
		}
		if !rotate {
			return existing, nil
		}
		return rotateStoredSecretSettings(cryptor, tenantID, configurationID, existing)
	case "replace":
		if len(inputs) == 0 {
			return nil, adminInputError("替换 Agent 敏感配置时至少需要一项；如需清空请使用 clear 模式")
		}
		return prepareSecretSettingsWithCryptor(cryptor, tenantID, configurationID, inputs, existing)
	case "clear":
		if len(inputs) != 0 {
			return nil, adminInputError("清空 Agent 敏感配置时不能同时提交配置项")
		}
		return nil, nil
	default:
		return nil, adminInputError("Agent 敏感配置保存模式无效")
	}
}

func rotateStoredSecretSettings(cryptor secretCryptor, tenantID string, configurationID int64, existing *storedSecretSettings) (*storedSecretSettings, error) {
	if existing == nil {
		return nil, nil
	}
	raw, err := json.Marshal(existing)
	if err != nil {
		return nil, err
	}
	var result storedSecretSettings
	if err = json.Unmarshal(raw, &result); err != nil {
		return nil, err
	}
	for index := range result.Items {
		item := &result.Items[index]
		for purpose, envelope := range map[string]**agentsecret.Envelope{
			secretValuePurpose(item.Key): &item.ValueEnvelope,
			secretAuthPurpose(item.Key):  &item.AuthEnvelope,
		} {
			if *envelope == nil || (*envelope).KeyID != "" {
				continue
			}
			plaintext, decryptErr := cryptor.decrypt(tenantID, configurationID, purpose, **envelope)
			if decryptErr != nil {
				return nil, decryptErr
			}
			sealed, encryptErr := cryptor.encrypt(tenantID, configurationID, purpose, plaintext)
			if encryptErr != nil {
				return nil, encryptErr
			}
			*envelope = &sealed
		}
	}
	return &result, nil
}

func rotateStoredSecretSettingsWithKeyring(keyring agentsecret.Keyring, tenantID string, configurationID int64, existing *storedSecretSettings) (*storedSecretSettings, error) {
	if existing == nil {
		return nil, nil
	}
	raw, err := json.Marshal(existing)
	if err != nil {
		return nil, err
	}
	var result storedSecretSettings
	if err = json.Unmarshal(raw, &result); err != nil {
		return nil, err
	}
	for index := range result.Items {
		item := &result.Items[index]
		for purpose, envelope := range map[string]**agentsecret.Envelope{
			secretValuePurpose(item.Key): &item.ValueEnvelope,
			secretAuthPurpose(item.Key):  &item.AuthEnvelope,
		} {
			if *envelope == nil || (*envelope).KeyID == keyring.PrimaryID {
				continue
			}
			plaintext, needsRotation, decryptErr := agentsecret.DecryptWithKeyring(keyring, tenantID, configurationID, purpose, **envelope)
			if decryptErr != nil {
				return nil, decryptErr
			}
			if !needsRotation {
				continue
			}
			sealed, encryptErr := agentsecret.EncryptWithKeyring(keyring, tenantID, configurationID, purpose, plaintext)
			if encryptErr != nil {
				return nil, encryptErr
			}
			*envelope = &sealed
		}
	}
	return &result, nil
}

func rotateConfigurationSecretSettings(keyring agentsecret.Keyring, tenantID string, configurationID int64, settings map[string]any) (map[string]any, bool, error) {
	existing, err := parseStoredSecretSettings(settings)
	if err != nil {
		return nil, false, err
	}
	if existing == nil {
		return settings, false, nil
	}
	before, err := json.Marshal(existing)
	if err != nil {
		return nil, false, err
	}
	rotated, err := rotateStoredSecretSettingsWithKeyring(keyring, tenantID, configurationID, existing)
	if err != nil {
		return nil, false, err
	}
	after, err := json.Marshal(rotated)
	if err != nil {
		return nil, false, err
	}
	return storeSecretSettings(settings, rotated), string(before) != string(after), nil
}
