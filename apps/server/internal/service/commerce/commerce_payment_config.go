package commerce

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/util/gmode"

	"vogo/internal/bizctx"
	"vogo/internal/inputerror"
	"vogo/internal/model"
	"vogo/internal/runmode"
	"vogo/internal/security/safelog"
	systemservice "vogo/internal/service/system"
	"vogo/utility"
)

const (
	paymentConfigEncryptedPrefix = "aesgcm:v1:"
	paymentConfigGroupName       = "payment"
)

var paymentConfigSecretFields = map[string]bool{
	"alipayPublicKey":    true,
	"apiV3Key":           true,
	"appAuthToken":       true,
	"callbackSecret":     true,
	"merchantPrivateKey": true,
	"platformPublicKey":  true,
	"privateKey":         true,
}

// paymentConfigAuditFields 是写进平台审计的支付配置：只含非密钥字段，网关和接口地址、商户标识的变化都能追溯。
func paymentConfigAuditFields(cfg paymentProviderConfig) map[string]any {
	return map[string]any{
		"name": cfg.Name, "enabled": cfg.Enabled, "manualConfirm": cfg.ManualConfirm,
		"appId": cfg.AppId, "notifyUrl": cfg.NotifyUrl, "gatewayUrl": cfg.GatewayUrl, "baseUrl": cfg.BaseUrl,
		"mchId": cfg.MchId, "merchantSerialNo": cfg.MerchantSerialNo,
	}
}

// paymentConfigReplacedSecrets 返回本次提交了新值的密钥字段名（空值表示保留原值），审计只记字段名，不记密钥内容。
func paymentConfigReplacedSecrets(values map[string]string) []string {
	replaced := make([]string, 0)
	for field, value := range values {
		if paymentConfigSecretFields[field] && strings.TrimSpace(value) != "" {
			replaced = append(replaced, field)
		}
	}
	sort.Strings(replaced)
	return replaced
}

func (s *sCommerce) PaymentConfig(ctx context.Context, req *model.CommercePaymentConfigInput) (*model.CommercePaymentConfigOutput, error) {
	codes := make([]string, 0, len(paymentProviderDefinitions))
	for code := range paymentProviderDefinitions {
		codes = append(codes, code)
	}
	sort.Strings(codes)

	items := make([]model.CommercePaymentProviderConfigItem, 0, len(codes))
	for _, code := range codes {
		cfg, err := paymentProviderConfigFromCtx(ctx, code)
		if err != nil {
			return nil, err
		}
		items = append(items, buildPaymentProviderConfigItem(cfg))
	}
	return &model.CommercePaymentConfigOutput{Items: items}, nil
}

func (s *sCommerce) PaymentConfigSave(ctx context.Context, req *model.CommercePaymentConfigSaveInput) (*model.CommercePaymentConfigSaveOutput, error) {
	cfg, err := defaultPaymentProviderConfig(req.Code)
	if err != nil {
		return nil, err
	}
	code := cfg.Code
	for _, address := range []string{req.GatewayUrl, req.BaseUrl} {
		if err := validatePaymentProviderURL(code, address); err != nil {
			return nil, err
		}
	}
	values := paymentProviderConfigSaveValues(req)
	key, err := paymentConfigKey(ctx)
	if err != nil {
		return nil, err
	}
	before, err := paymentProviderConfigFromCtx(ctx, code)
	if err != nil {
		return nil, err
	}
	after := before
	for field, value := range values {
		if !paymentConfigSecretFields[field] {
			applyPaymentProviderConfigValue(&after, field, strings.TrimSpace(value))
		}
	}

	userId := bizctx.UserID(ctx)
	now := time.Now().UTC()
	for field, rawValue := range values {
		value := strings.TrimSpace(rawValue)
		if value == "" && paymentConfigSecretFields[field] {
			continue
		}
		if encrypted, err := encryptPaymentConfigValue(value, key, paymentProviderConfigKey(code, field)); err != nil {
			return nil, err
		} else {
			value = encrypted
		}
		if err := upsertPaymentConfigValue(ctx, code, field, value, userId, now); err != nil {
			return nil, err
		}
	}
	afterAudit := paymentConfigAuditFields(after)
	afterAudit["replacedFields"] = paymentConfigReplacedSecrets(values)
	if auditErr := systemservice.Audit().RecordPlatform(
		ctx, "commerce_payment_config", "save", code, paymentConfigAuditFields(before), afterAudit,
	); auditErr != nil {
		g.Log().Errorf(ctx, "记录支付配置平台审计失败 provider=%s error=%s", code, safelog.DiagnosticError(auditErr))
	}
	return &model.CommercePaymentConfigSaveOutput{}, nil
}

func buildPaymentProviderConfigItem(cfg paymentProviderConfig) model.CommercePaymentProviderConfigItem {
	return model.CommercePaymentProviderConfigItem{
		Code:                         cfg.Code,
		Name:                         cfg.Name,
		Enabled:                      cfg.Enabled,
		ManualConfirm:                cfg.ManualConfirm,
		AppId:                        cfg.AppId,
		NotifyUrl:                    cfg.NotifyUrl,
		GatewayUrl:                   cfg.GatewayUrl,
		BaseUrl:                      cfg.BaseUrl,
		MchId:                        cfg.MchId,
		MerchantSerialNo:             cfg.MerchantSerialNo,
		CallbackSecretConfigured:     strings.TrimSpace(cfg.CallbackSecret) != "",
		PrivateKeyConfigured:         strings.TrimSpace(cfg.PrivateKey) != "",
		AlipayPublicKeyConfigured:    strings.TrimSpace(cfg.AlipayPublicKey) != "",
		AppAuthTokenConfigured:       strings.TrimSpace(cfg.AppAuthToken) != "",
		MerchantPrivateKeyConfigured: strings.TrimSpace(cfg.MerchantPrivateKey) != "",
		ApiV3KeyConfigured:           strings.TrimSpace(cfg.ApiV3Key) != "",
		PlatformPublicKeyConfigured:  strings.TrimSpace(cfg.PlatformPublicKey) != "",
	}
}

func paymentProviderConfigSaveValues(req *model.CommercePaymentConfigSaveInput) map[string]string {
	return map[string]string{
		"alipayPublicKey":    req.AlipayPublicKey,
		"apiV3Key":           req.ApiV3Key,
		"appAuthToken":       req.AppAuthToken,
		"appId":              req.AppId,
		"baseUrl":            req.BaseUrl,
		"callbackSecret":     req.CallbackSecret,
		"enabled":            strconv.FormatBool(req.Enabled),
		"gatewayUrl":         req.GatewayUrl,
		"manualConfirm":      strconv.FormatBool(req.ManualConfirm),
		"mchId":              req.MchId,
		"merchantPrivateKey": req.MerchantPrivateKey,
		"merchantSerialNo":   req.MerchantSerialNo,
		"name":               req.Name,
		"notifyUrl":          req.NotifyUrl,
		"platformPublicKey":  req.PlatformPublicKey,
		"privateKey":         req.PrivateKey,
	}
}

func upsertPaymentConfigValue(ctx context.Context, providerCode, field, value string, userId int64, now time.Time) error {
	configKey := paymentProviderConfigKey(providerCode, field)
	name := paymentProviderConfigName(providerCode, field)
	id := utility.GenID()
	// sys_config 使用 deleted_at IS NULL 的部分唯一索引，GoFrame Save/Replace 无法表达该冲突目标，保留参数化 ON CONFLICT。
	_, err := g.DB().Ctx(ctx).Exec(ctx, `
		INSERT INTO sys_config
			(id, tenant_id, group_name, name, key, value, type, status, sort, remark, created_by, created_at, updated_by, updated_at)
		VALUES ($1, 'default', $2, $3, $4, $5, 'payment', 1, 0, '平台支付配置', $6, $7, $6, $7)
		ON CONFLICT (tenant_id, key) WHERE deleted_at IS NULL
		DO UPDATE SET value = EXCLUDED.value,
		              name = EXCLUDED.name,
		              group_name = EXCLUDED.group_name,
		              type = EXCLUDED.type,
		              status = EXCLUDED.status,
		              updated_by = EXCLUDED.updated_by,
		              updated_at = EXCLUDED.updated_at
	`, id, paymentConfigGroupName, name, configKey, value, userId, now)
	return err
}

func paymentProviderConfigKey(providerCode, field string) string {
	return "payment." + normalizePaymentProviderCode(providerCode) + "." + field
}

func paymentProviderConfigName(providerCode, field string) string {
	definition, ok := paymentProviderDefinitions[normalizePaymentProviderCode(providerCode)]
	if !ok {
		return field
	}
	return definition.Name + "." + field
}

// paymentConfigAAD 把密文绑定到所属的配置项，拷贝到其他配置项的密文无法解密。
func paymentConfigAAD(configKey string) []byte {
	return []byte("vogo:payment-config:v1\x00" + configKey)
}

// repositoryDefaultAESKey 是仓库配置文件里的开发密钥，生产环境必须覆盖。
const repositoryDefaultAESKey = "12345678901234567890123456789012"

func paymentConfigKey(ctx context.Context) (string, error) {
	return paymentConfigKeyForMode(gmode.Mode(), g.Cfg().MustGet(ctx, "payment.configAesKey", "").String())
}

func paymentConfigKeyForMode(mode, key string) (string, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return "", paymentConfigError("commerce.config_aes_key_missing")
	}
	if runmode.IsProduct(mode) && key == repositoryDefaultAESKey {
		return "", paymentConfigError("commerce.config_aes_key_default")
	}
	return key, nil
}

func encryptPaymentConfigValue(plain, key, configKey string) (string, error) {
	block, err := paymentConfigAesBlock(key)
	if err != nil {
		return "", err
	}
	aesGCM, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, aesGCM.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	cipherText := aesGCM.Seal(nil, nonce, []byte(plain), paymentConfigAAD(configKey))
	return paymentConfigEncryptedPrefix +
		base64.StdEncoding.EncodeToString(nonce) + ":" +
		base64.StdEncoding.EncodeToString(cipherText), nil
}

func decryptPaymentConfigValue(value, key, configKey string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" || !strings.HasPrefix(value, paymentConfigEncryptedPrefix) {
		return value, nil
	}
	parts := strings.Split(strings.TrimPrefix(value, paymentConfigEncryptedPrefix), ":")
	if len(parts) != 2 {
		return "", paymentConfigError("commerce.config_ciphertext_invalid")
	}
	nonce, err := base64.StdEncoding.DecodeString(parts[0])
	if err != nil {
		return "", paymentConfigError("commerce.config_nonce_invalid")
	}
	cipherText, err := base64.StdEncoding.DecodeString(parts[1])
	if err != nil {
		return "", paymentConfigError("commerce.config_ciphertext_invalid")
	}
	block, err := paymentConfigAesBlock(key)
	if err != nil {
		return "", err
	}
	aesGCM, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	plain, err := aesGCM.Open(nil, nonce, cipherText, paymentConfigAAD(configKey))
	if err != nil {
		return "", paymentConfigError("commerce.config_decrypt_failed")
	}
	return string(plain), nil
}

func paymentConfigAesBlock(key string) (cipher.Block, error) {
	key = strings.TrimSpace(key)
	switch len([]byte(key)) {
	case 16, 24, 32:
		return aes.NewCipher([]byte(key))
	default:
		return nil, paymentConfigError("commerce.config_aes_key_length")
	}
}

// paymentConfigError 创建支付配置不对的报错；key 是翻译表里的编码（commerce.*）。
func paymentConfigError(key string) error {
	return inputerror.Invalid(key)
}

func paymentConfigFieldFromKey(configKey string) (string, bool) {
	parts := strings.Split(configKey, ".")
	if len(parts) != 3 || parts[0] != "payment" {
		return "", false
	}
	if _, ok := paymentProviderDefinitions[normalizePaymentProviderCode(parts[1])]; !ok {
		return "", false
	}
	return parts[2], true
}

func applyPaymentProviderConfigValue(cfg *paymentProviderConfig, field, value string) {
	switch field {
	case "alipayPublicKey":
		cfg.AlipayPublicKey = value
	case "apiV3Key":
		cfg.ApiV3Key = value
	case "appAuthToken":
		cfg.AppAuthToken = value
	case "appId":
		cfg.AppId = value
	case "baseUrl":
		cfg.BaseUrl = strings.TrimRight(value, "/")
	case "callbackSecret":
		cfg.CallbackSecret = value
	case "enabled":
		cfg.Enabled = strings.EqualFold(value, "true") || value == "1"
	case "gatewayUrl":
		cfg.GatewayUrl = value
	case "manualConfirm":
		cfg.ManualConfirm = strings.EqualFold(value, "true") || value == "1"
	case "mchId":
		cfg.MchId = value
	case "merchantPrivateKey":
		cfg.MerchantPrivateKey = value
	case "merchantSerialNo":
		cfg.MerchantSerialNo = value
	case "name":
		if strings.TrimSpace(value) != "" {
			cfg.Name = value
		}
	case "notifyUrl":
		cfg.NotifyUrl = value
	case "platformPublicKey":
		cfg.PlatformPublicKey = value
	case "privateKey":
		cfg.PrivateKey = value
	}
}

func loadPaymentProviderConfigOverrides(ctx context.Context, cfg *paymentProviderConfig) error {
	var rows []struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	}
	// 读取 shared schema 前必须在同一事务设置平台租户上下文，属于允许保留的跨 schema Raw SQL。
	if err := withPlatformPaymentConfigScope(ctx, func(ctx context.Context, tx gdb.TX) error {
		return tx.Ctx(ctx).Raw(`
			SELECT key, value
			  FROM shared.sys_config
			 WHERE tenant_id = 'default'
			   AND group_name = $1
			   AND key LIKE $2
			   AND status = 1
			   AND deleted_at IS NULL
		`, paymentConfigGroupName, "payment."+cfg.Code+".%").Scan(&rows)
	}); err != nil {
		return err
	}
	for _, row := range rows {
		field, ok := paymentConfigFieldFromKey(row.Key)
		if !ok {
			continue
		}
		value := row.Value
		if strings.HasPrefix(value, paymentConfigEncryptedPrefix) {
			key, err := paymentConfigKey(ctx)
			if err != nil {
				return err
			}
			decrypted, err := decryptPaymentConfigValue(value, key, row.Key)
			if err != nil {
				return err
			}
			value = decrypted
		}
		applyPaymentProviderConfigValue(cfg, field, value)
	}
	return nil
}

func withPlatformPaymentConfigScope(ctx context.Context, fn func(ctx context.Context, tx gdb.TX) error) error {
	return g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if _, err := tx.ExecContext(ctx, "SELECT set_config('app.tenant_id', 'default', true)"); err != nil {
			return err
		}
		return fn(ctx, tx)
	})
}
