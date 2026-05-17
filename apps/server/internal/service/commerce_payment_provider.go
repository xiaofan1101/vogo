package service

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

const defaultPaymentProviderCode = "mockpay"

type paymentProviderConfig struct {
	Code           string
	Name           string
	CallbackSecret string
	Enabled        bool
	ManualConfirm  bool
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
		"mockpay": {
			Code:                 "mockpay",
			Name:                 "模拟支付",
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
