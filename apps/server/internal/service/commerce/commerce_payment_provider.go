package commerce

import (
	"context"
	"regexp"
	"sort"
	"strings"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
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

type paymentProviderDefinition struct {
	Code                 string
	Name                 string
	DefaultEnabled       bool
	DefaultManualConfirm bool
}

var (
	paymentProviderCodeCleaner = regexp.MustCompile(`[^a-z0-9]+`)
	paymentProviderDefinitions = map[string]paymentProviderDefinition{
		"alipay": {
			Code:                 "alipay",
			Name:                 "支付宝",
			DefaultEnabled:       false,
			DefaultManualConfirm: false,
		},
		"generic_hmac": {
			Code:                 "generic_hmac",
			Name:                 "通用 HMAC 支付",
			DefaultEnabled:       false,
			DefaultManualConfirm: false,
		},
		offlinePaymentProviderCode: {
			Code:                 offlinePaymentProviderCode,
			Name:                 "线下收款确认",
			DefaultEnabled:       true,
			DefaultManualConfirm: true,
		},
		"wechat_pay": {
			Code:                 "wechat_pay",
			Name:                 "微信支付",
			DefaultEnabled:       false,
			DefaultManualConfirm: false,
		},
	}
)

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
		return paymentProviderConfig{}, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "支付渠道不支持")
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
