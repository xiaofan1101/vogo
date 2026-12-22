package config

import (
	"context"
	"maps"
	"slices"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/util/gmode"

	"vogo/internal/consts"
	"vogo/internal/library/antivirus"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/safelog"
	"vogo/internal/model"
	"vogo/utility/runmode"
)

// 上传文件病毒扫描的配置（「系统配置 → 上传配置」，平台级）。每次上传时读取，改了立即生效。
const (
	UploadAntivirusEnabledKey        = "upload.antivirus.enabled"
	UploadAntivirusAddressKey        = "upload.antivirus.address"
	UploadAntivirusTimeoutSecondsKey = "upload.antivirus.timeoutSeconds"
	UploadAntivirusMaxSizeMbKey      = "upload.antivirus.maxSizeMb"
)

// antivirusPingTimeout 是保存设置前测试连接 clamd 的时限，避免 clamd 卡住时保存一直不返回。
const antivirusPingTimeout = 10 * time.Second

// clamdErrorMaxRunes 是连不上 clamd 的提示里，系统报错原文（例如 dial tcp …）的最多字符数。
const clamdErrorMaxRunes = 500

var antivirusSettingKeys = []string{UploadAntivirusEnabledKey, UploadAntivirusAddressKey, UploadAntivirusTimeoutSecondsKey, UploadAntivirusMaxSizeMbKey}

func isAntivirusKey(key string) bool {
	return slices.Contains(antivirusSettingKeys, key)
}

// checkAntivirusAddress 的报错是 antivirus 按编码创建的提示，原样返回。
func checkAntivirusAddress(value string) error {
	return antivirus.ValidateAddress(value)
}

// 生产模式不允许持久化配置关闭上传扫描。
func antivirusRequired() bool { return runmode.IsProduct(gmode.Mode()) }

// AntivirusConfig 读取平台的病毒扫描配置（没有保存过的用定义里的默认值），换成 clamd 客户端配置；未开启时 Enabled 为 false。
func (s *Service) AntivirusConfig(ctx context.Context) (antivirus.Config, error) {
	values, err := s.platformValues(ctx, antivirusSettingKeys)
	if err != nil {
		return antivirus.Config{}, err
	}
	return antivirus.NewConfig(antivirusSettingsFrom(values))
}

// antivirusSettingsFrom 把配置值换成设置，缺少的键用定义里的默认值；数字格式已在保存时校验。
func antivirusSettingsFrom(values map[string]string) antivirus.Settings {
	value := func(key string) string {
		if stored, ok := values[key]; ok {
			return stored
		}
		def, _ := DefinitionFor(key)
		return def.Default
	}
	timeout, _ := strconv.ParseInt(value(UploadAntivirusTimeoutSecondsKey), 10, 64)
	maxSize, _ := strconv.ParseInt(value(UploadAntivirusMaxSizeMbKey), 10, 64)
	return antivirus.Settings{
		Enabled: antivirusRequired() || value(UploadAntivirusEnabledKey) == "true", Address: value(UploadAntivirusAddressKey),
		TimeoutSeconds: timeout, MaxSizeMb: maxSize,
	}
}

// checkAntivirusSettings 按保存后的整体设置校验病毒扫描配置；开启扫描或改 clamd 地址时，保存前先连一次 clamd，
// 连不上就不保存，避免误开后全平台的上传都被拒绝。关闭扫描、只改超时或上限时不连 clamd。
func (s *Service) checkAntivirusSettings(ctx context.Context, tenant string, in model.ConfigUpdateInput) error {
	if tenant != consts.DefaultTenantId || !slices.ContainsFunc(append(slices.Collect(maps.Keys(in.Values)), in.Reset...), isAntivirusKey) {
		return nil
	}
	if antivirusRequired() {
		if enabled, ok := in.Values[UploadAntivirusEnabledKey]; ok && enabled != "true" {
			return inputerror.Invalid("config.antivirus_required")
		}
	}
	values, err := s.platformValues(ctx, antivirusSettingKeys)
	if err != nil {
		return err
	}
	for _, key := range in.Reset {
		delete(values, key)
	}
	for key, value := range in.Values {
		if isAntivirusKey(key) {
			values[key] = value
		}
	}
	config, err := antivirus.NewConfig(antivirusSettingsFrom(values))
	if err != nil {
		return err
	}
	_, enabling := in.Values[UploadAntivirusEnabledKey]
	_, addressChanged := in.Values[UploadAntivirusAddressKey]
	if !config.Enabled || !(enabling || addressChanged || slices.Contains(in.Reset, UploadAntivirusAddressKey)) {
		return nil
	}
	return pingClamd(ctx, config)
}

// pingClamd 保存前测试连接 clamd。失败原因是 antivirus 按编码创建的报错，转成待翻译的文字作为参数，
// 其中的系统报错原文去敏、截断后原样带出。
func pingClamd(ctx context.Context, config antivirus.Config) error {
	if config.Timeout > antivirusPingTimeout {
		config.Timeout = antivirusPingTimeout
	}
	client, err := antivirus.NewClamd(config)
	if err == nil {
		err = client.Ping(ctx)
	}
	if err != nil {
		return inputerror.Invalid("config.clamd_unreachable", i18n.Params{"address": config.Address, "error": safelog.PublicMessage(err, clamdErrorMaxRunes)})
	}
	return nil
}
