package commerce

import (
	"context"
	"regexp"
	"sort"
	"strings"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
)

// offlinePaymentProviderCode 是线下收款渠道：客户线下转账，平台核实到账后在后台登记收款凭证确认，不对接任何第三方。
const offlinePaymentProviderCode = "offline"

// defaultPaymentProviderCode 是未指定渠道时使用的渠道。
const defaultPaymentProviderCode = offlinePaymentProviderCode

type paymentProviderConfig struct {
	Code               string
	Name               string
	CallbackSecret     string
	Enabled            bool
	ManualConfirm      bool
	AppId              string
	NotifyUrl          string
	GatewayUrl         string
	PrivateKey         string
	AlipayPublicKey    string
	AppAuthToken       string
	BaseUrl            string
	MchId              string
	MerchantSerialNo   string
	MerchantPrivateKey string
	ApiV3Key           string
	PlatformPublicKey  string
}

// paymentProviderDefinition 是后端支持的收款渠道。TypeNameKey 是渠道类型名的编码，按请求语言翻译；
// Name 是「渠道名称」的默认值，属于数据（平台可以改成给客户看的名称），不翻译。
type paymentProviderDefinition struct {
	Code                 string
	TypeNameKey          string
	Name                 string
	DefaultEnabled       bool
	DefaultManualConfirm bool
}

var (
	paymentProviderCodeCleaner = regexp.MustCompile(`[^a-z0-9]+`)
	paymentProviderDefinitions = map[string]paymentProviderDefinition{
		"alipay": {
			Code:                 "alipay",
			TypeNameKey:          "commerce.providers.alipay",
			Name:                 "支付宝",
			DefaultEnabled:       false,
			DefaultManualConfirm: false,
		},
		"generic_hmac": {
			Code:                 "generic_hmac",
			TypeNameKey:          "commerce.providers.generic_hmac",
			Name:                 "通用 HMAC 支付",
			DefaultEnabled:       false,
			DefaultManualConfirm: false,
		},
		offlinePaymentProviderCode: {
			Code:                 offlinePaymentProviderCode,
			TypeNameKey:          "commerce.providers.offline",
			Name:                 "线下收款确认",
			DefaultEnabled:       true,
			DefaultManualConfirm: true,
		},
		"wechat_pay": {
			Code:                 "wechat_pay",
			TypeNameKey:          "commerce.providers.wechat_pay",
			Name:                 "微信支付",
			DefaultEnabled:       false,
			DefaultManualConfirm: false,
		},
	}
)

// PaymentProviderTypeName 返回收款渠道的类型名，按请求语言翻译。没有渠道（如待支付订单）时为空；
// 不认识的渠道编码原样返回。
func PaymentProviderTypeName(ctx context.Context, code string) string {
	code = strings.ToLower(strings.TrimSpace(code))
	definition, ok := paymentProviderDefinitions[code]
	if !ok {
		return code
	}
	return i18n.T(ctx, definition.TypeNameKey, nil)
}

func normalizePaymentProviderCode(code string) string {
	code = strings.ToLower(strings.TrimSpace(code))
	if code == "" {
		return defaultPaymentProviderCode
	}
	code = paymentProviderCodeCleaner.ReplaceAllString(code, "_")
	return strings.Trim(code, "_")
}

func defaultPaymentProviderConfig(code string) (paymentProviderConfig, error) {
	code = normalizePaymentProviderCode(code)
	definition, ok := paymentProviderDefinitions[code]
	if !ok {
		return paymentProviderConfig{}, inputerror.New(consts.CodeParamInvalid, "commerce.provider_unsupported")
	}
	return paymentProviderConfig{
		Code:          definition.Code,
		Name:          definition.Name,
		Enabled:       definition.DefaultEnabled,
		ManualConfirm: definition.DefaultManualConfirm,
	}, nil
}

func paymentProviderConfigFromCtx(ctx context.Context, code string) (paymentProviderConfig, error) {
	cfg, err := defaultPaymentProviderConfig(code)
	if err != nil {
		return paymentProviderConfig{}, err
	}
	prefix := "payment." + cfg.Code + "."
	cfg.Name = g.Cfg().MustGet(ctx, prefix+"name", cfg.Name).String()
	cfg.Enabled = g.Cfg().MustGet(ctx, prefix+"enabled", cfg.Enabled).Bool()
	cfg.ManualConfirm = g.Cfg().MustGet(ctx, prefix+"manualConfirm", cfg.ManualConfirm).Bool()
	cfg.CallbackSecret = strings.TrimSpace(g.Cfg().MustGet(ctx, prefix+"callbackSecret", "").String())
	cfg.AppId = strings.TrimSpace(g.Cfg().MustGet(ctx, prefix+"appId", "").String())
	cfg.NotifyUrl = strings.TrimSpace(g.Cfg().MustGet(ctx, prefix+"notifyUrl", "").String())
	cfg.GatewayUrl = strings.TrimSpace(g.Cfg().MustGet(ctx, prefix+"gatewayUrl", "").String())
	cfg.PrivateKey = strings.TrimSpace(g.Cfg().MustGet(ctx, prefix+"privateKey", "").String())
	cfg.AlipayPublicKey = strings.TrimSpace(g.Cfg().MustGet(ctx, prefix+"alipayPublicKey", "").String())
	cfg.AppAuthToken = strings.TrimSpace(g.Cfg().MustGet(ctx, prefix+"appAuthToken", "").String())
	cfg.BaseUrl = strings.TrimRight(strings.TrimSpace(g.Cfg().MustGet(ctx, prefix+"baseUrl", "").String()), "/")
	cfg.MchId = strings.TrimSpace(g.Cfg().MustGet(ctx, prefix+"mchId", "").String())
	cfg.MerchantSerialNo = strings.TrimSpace(g.Cfg().MustGet(ctx, prefix+"merchantSerialNo", "").String())
	cfg.MerchantPrivateKey = strings.TrimSpace(g.Cfg().MustGet(ctx, prefix+"merchantPrivateKey", "").String())
	cfg.ApiV3Key = strings.TrimSpace(g.Cfg().MustGet(ctx, prefix+"apiV3Key", "").String())
	cfg.PlatformPublicKey = strings.TrimSpace(g.Cfg().MustGet(ctx, prefix+"platformPublicKey", "").String())
	if err := loadPaymentProviderConfigOverrides(ctx, &cfg); err != nil {
		return paymentProviderConfig{}, err
	}
	return cfg, nil
}

func enabledPaymentProviderConfigs(ctx context.Context) []paymentProviderConfig {
	codes := make([]string, 0, len(paymentProviderDefinitions))
	for code := range paymentProviderDefinitions {
		codes = append(codes, code)
	}
	sort.Strings(codes)

	items := make([]paymentProviderConfig, 0, len(codes))
	for _, code := range codes {
		cfg, err := paymentProviderConfigFromCtx(ctx, code)
		if err != nil || !cfg.Enabled {
			continue
		}
		items = append(items, cfg)
	}
	return items
}
