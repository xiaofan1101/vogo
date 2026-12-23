package commerce

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/envelope"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/operlog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/utility/snowflake"
)

const (
	paymentConfigGroupName = "payment"
	// paymentConfigPurposePrefix 是支付配置的用途前缀，后接配置键：密文绑定所属的配置项，拷贝到其他配置项无法解密。
	paymentConfigPurposePrefix = "payment_config:"
)

func init() {
	// 支付配置存在平台的 sys_config.value（整列就是信封）；与系统参数密文、Agent 网关证书登记相同，只算一次。
	envelope.RegisterField(envelope.Field{Table: "shared.sys_config", Column: "value", JSON: true})
}

var paymentConfigSecretFields = map[string]bool{
	"alipayPublicKey":    true,
	"apiV3Key":           true,
	"appAuthToken":       true,
	"callbackSecret":     true,
	"merchantPrivateKey": true,
	"platformPublicKey":  true,
	"privateKey":         true,
}

// paymentConfigAuditFields 是交给操作日志的支付配置：只含非密钥字段，网关和接口地址、商户标识的变化都能追溯。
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

func (s *Service) PaymentConfig(ctx context.Context, req *model.CommercePaymentConfigInput) (*model.CommercePaymentConfigOutput, error) {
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

func (s *Service) PaymentConfigUpdate(ctx context.Context, req *model.CommercePaymentConfigUpdateInput) (*model.CommercePaymentConfigUpdateOutput, error) {
	if err := operlog.Require(ctx); err != nil {
		return nil, err
	}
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
	before, err := paymentProviderConfigFromCtx(ctx, code)
	if err != nil {
		return nil, err
	}
	after := before
	for field, value := range values {
		value = strings.TrimSpace(value)
		// 密钥留空表示保留已保存的值。
		if value != "" || !paymentConfigSecretFields[field] {
			applyPaymentProviderConfigValue(&after, field, value)
		}
	}
	if err := requirePaymentProviderCredentials(after); err != nil {
		return nil, err
	}

	userId := bizctx.UserID(ctx)
	now := time.Now().UTC()
	for field, rawValue := range values {
		value := strings.TrimSpace(rawValue)
		if value == "" && paymentConfigSecretFields[field] {
			continue
		}
		if encrypted, err := encryptPaymentConfigValue(ctx, paymentProviderConfigKey(code, field), value); err != nil {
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
	operlog.Record(ctx, "commerce_payment_config", "save", code, paymentConfigAuditFields(before), afterAudit)
	return &model.CommercePaymentConfigUpdateOutput{}, nil
}

// requirePaymentProviderCredentials 启用渠道前要先配齐下单、关单和验签用的密钥。缺了也能启用的话，
// 客户付不了款，关闭订单时还会因为没法先关渠道交易而失败。
func requirePaymentProviderCredentials(cfg paymentProviderConfig) error {
	if !cfg.Enabled {
		return nil
	}
	switch cfg.Code {
	case "alipay":
		if cfg.AppId == "" || cfg.PrivateKey == "" || cfg.AlipayPublicKey == "" {
			return paymentConfigError("commerce.alipay_config_incomplete")
		}
	case "wechat_pay":
		if cfg.MchId == "" || cfg.MerchantSerialNo == "" || cfg.MerchantPrivateKey == "" || cfg.ApiV3Key == "" || cfg.PlatformPublicKey == "" {
			return paymentConfigError("commerce.wechat_pay_config_incomplete")
		}
	case "generic_hmac":
		if cfg.CallbackSecret == "" {
			return paymentConfigError("commerce.hmac_config_incomplete")
		}
	}
	return nil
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

func paymentProviderConfigSaveValues(req *model.CommercePaymentConfigUpdateInput) map[string]string {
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
	id := snowflake.GenID()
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

func paymentConfigPurpose(configKey string) string {
	return paymentConfigPurposePrefix + configKey
}

// encryptPaymentConfigValue 加密一个支付配置值；支付配置只属于平台（默认租户）。
func encryptPaymentConfigValue(ctx context.Context, configKey, plain string) (string, error) {
	return envelope.EncryptText(ctx, consts.DefaultTenantId, 0, paymentConfigPurpose(configKey), plain)
}

// decryptPaymentConfigValue 解开支付配置值；失败时提示「支付配置解密失败」。
func decryptPaymentConfigValue(ctx context.Context, configKey, value string) (string, error) {
	plain, err := envelope.DecryptText(ctx, consts.DefaultTenantId, 0, paymentConfigPurpose(configKey), value)
	if err != nil {
		return "", paymentConfigError("commerce.config_decrypt_failed")
	}
	return plain, nil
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
		value, err := decryptPaymentConfigValue(ctx, row.Key, row.Value)
		if err != nil {
			return err
		}
		applyPaymentProviderConfigValue(cfg, field, value)
	}
	return nil
}

// withPlatformPaymentConfigScope 在独立的平台租户事务里读支付配置。不能并进调用方的请求事务：只改 app.tenant_id 会让
// 请求事务剩下的部分停在平台租户上，而 search_path 还指向请求租户的分区，两者对不上。
func withPlatformPaymentConfigScope(ctx context.Context, fn func(ctx context.Context, tx gdb.TX) error) error {
	return tenancy.WithNewTenantContext(ctx, consts.DefaultTenantId, fn)
}
