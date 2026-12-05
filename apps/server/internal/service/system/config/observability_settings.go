package config

import (
	"context"
	"maps"
	"slices"
	"strconv"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/i18n"
	"vogo/internal/inputerror"
	"vogo/internal/model"
	"vogo/internal/observability"
)

// 指标端点和链路追踪的配置（「系统配置 → 监控」，平台级）。读取和应用见 ObservabilitySettings、applyObservability。
const (
	MetricsEnabledKey       = "monitor.metricsEnabled"
	MetricsAddressKey       = "monitor.metricsAddress"
	MetricsTokenKey         = "monitor.metricsToken"
	TracingEnabledKey       = "monitor.tracingEnabled"
	TracingEndpointKey      = "monitor.tracingEndpoint"
	TracingSamplePercentKey = "monitor.tracingSamplePercent"
	TracingServiceNameKey   = "monitor.tracingServiceName"
)

var observabilitySettingKeys = []string{
	MetricsEnabledKey, MetricsAddressKey, MetricsTokenKey,
	TracingEnabledKey, TracingEndpointKey, TracingSamplePercentKey, TracingServiceNameKey,
}

// applyObservabilitySettings、applyObservabilityDefaults 把设置交给本进程的指标端点和链路追踪；测试替换。
var (
	applyObservabilitySettings = observability.Apply
	applyObservabilityDefaults = observability.ApplyDefaultsIfUnset
)

func isObservabilityKey(key string) bool {
	return slices.Contains(observabilitySettingKeys, key)
}

func checkMetricsAddress(value string) error {
	if _, err := observability.ValidateMetricsAddress(value); err != nil {
		return inputerror.Invalid(err.Error())
	}
	return nil
}

func checkMetricsToken(value string) error {
	if len(value) < observability.MinMetricsTokenLength {
		return inputerror.Invalid("config.metrics_token_too_short", i18n.Params{"min": observability.MinMetricsTokenLength})
	}
	return nil
}

func checkTracingEndpoint(value string) error {
	if err := observability.ValidateTracingEndpoint(value); err != nil {
		return inputerror.Invalid(err.Error())
	}
	return nil
}

// ObservabilitySettings 读取平台的监控配置（没有保存过的用定义里的默认值），令牌解密成明文。
func (s *sConfig) ObservabilitySettings(ctx context.Context) (observability.Settings, error) {
	values, err := s.platformValues(ctx, observabilitySettingKeys)
	if err != nil {
		return observability.Settings{}, err
	}
	return observabilitySettingsFrom(ctx, values)
}

// observabilitySettingsFrom 把配置值（键到库里的值，令牌是密文）换成设置，缺少的键用定义里的默认值。
func observabilitySettingsFrom(ctx context.Context, values map[string]string) (observability.Settings, error) {
	value := func(key string) string {
		if stored, ok := values[key]; ok {
			return stored
		}
		def, _ := DefinitionFor(key)
		return def.Default
	}
	token := ""
	if cipher, ok := values[MetricsTokenKey]; ok {
		plain, err := decryptConfigSecret(ctx, consts.DefaultTenantId, MetricsTokenKey, cipher)
		if err != nil {
			return observability.Settings{}, err
		}
		token = plain
	}
	percent, err := strconv.Atoi(value(TracingSamplePercentKey))
	if err != nil {
		return observability.Settings{}, inputerror.Invalid("config.tracing_sample_percent_invalid")
	}
	return observability.Settings{
		Metrics: observability.MetricsSettings{Enabled: value(MetricsEnabledKey) == "true", Address: value(MetricsAddressKey), Token: token},
		Tracing: observability.TracingSettings{
			Enabled: value(TracingEnabledKey) == "true", Endpoint: value(TracingEndpointKey),
			SamplePercent: percent, ServiceName: value(TracingServiceNameKey),
		},
	}, nil
}

// checkObservabilitySettings 按保存后的整体设置校验监控配置（例如监听内网地址时必须有令牌）；本次没有改监控配置时不检查。
func (s *sConfig) checkObservabilitySettings(ctx context.Context, tenant string, in model.ConfigSaveInput) error {
	if tenant != consts.DefaultTenantId || !slices.ContainsFunc(append(slices.Collect(maps.Keys(in.Values)), in.Reset...), isObservabilityKey) {
		return nil
	}
	values, err := s.platformValues(ctx, observabilitySettingKeys)
	if err != nil {
		return err
	}
	for _, key := range in.Reset {
		delete(values, key)
	}
	settings, err := observabilitySettingsFrom(ctx, values)
	if err != nil {
		return err
	}
	for key, value := range in.Values {
		applySubmittedObservabilityValue(&settings, key, value)
	}
	if err := settings.Validate(); err != nil {
		return inputerror.Invalid(err.Error())
	}
	return nil
}

// applySubmittedObservabilityValue 把本次提交的一项（明文）放进设置；单项格式已由定义校验过。
func applySubmittedObservabilityValue(settings *observability.Settings, key, value string) {
	switch key {
	case MetricsEnabledKey:
		settings.Metrics.Enabled = value == "true"
	case MetricsAddressKey:
		settings.Metrics.Address = value
	case MetricsTokenKey:
		settings.Metrics.Token = value
	case TracingEnabledKey:
		settings.Tracing.Enabled = value == "true"
	case TracingEndpointKey:
		settings.Tracing.Endpoint = value
	case TracingSamplePercentKey:
		settings.Tracing.SamplePercent, _ = strconv.Atoi(value)
	case TracingServiceNameKey:
		settings.Tracing.ServiceName = value
	}
}

// applyObservability 把平台的监控配置交给本进程的指标端点和链路追踪；读取失败时，本进程还没应用过设置就用默认设置。
func (s *sConfig) applyObservability(ctx context.Context) error {
	settings, err := s.ObservabilitySettings(ctx)
	if err != nil {
		if defaultsErr := applyObservabilityDefaults(ctx); defaultsErr != nil {
			return defaultsErr
		}
		return err
	}
	return applyObservabilitySettings(ctx, settings)
}

// ObservabilityStatus 返回本进程指标端点和链路追踪的实际状态；监控配置是平台级的，租户得到 nil。
func (s *sConfig) ObservabilityStatus(ctx context.Context) *observability.Status {
	if bizctx.TenantIDOrDefault(ctx) != consts.DefaultTenantId {
		return nil
	}
	status := observability.CurrentStatus()
	return &status
}
