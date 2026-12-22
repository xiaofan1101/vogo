package cmd

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"runtime"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcfg"
	"gopkg.in/yaml.v3"

	"vogo/internal/library/token"
	"vogo/utility/runmode"
)

// 配置只由运维挂载。允许 Secret 卷的符号链接，权限和内容均从同一打开文件读取。
func loadReleaseConfig(ctx context.Context, path string) error {
	file, err := os.Open(path)
	if err != nil {
		return gerror.New("无法读取可执行文件同目录的 config.yaml")
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return gerror.New("config.yaml 必须是普通文件")
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o027 != 0 {
		return gerror.New("config.yaml 权限过宽，请以 0400 或 0440 只读挂载")
	}
	var data map[string]any
	decoder := yaml.NewDecoder(file)
	if decoder.Decode(&data) != nil || len(data) == 0 || decoder.Decode(new(any)) != io.EOF {
		// YAML 语法错误可能带出整行凭据，不能附加解析器错误。
		return gerror.New("config.yaml 必须包含一份有效的 YAML 配置")
	}
	return applyStartupConfig(ctx, data, true)
}

// applyStartupConfig 在日志和连接池初始化前冻结配置。发布版及只读诊断共用同一入口。
func applyStartupConfig(ctx context.Context, data map[string]any, release bool) error {
	system, _ := data["system"].(map[string]any)
	value, ok := system["mode"].(string)
	if !ok && system["mode"] != nil {
		return gerror.New("system.mode 必须为字符串")
	}
	mode, err := runmode.FromConfigValue(value)
	if err != nil || (release && !runmode.IsProduct(mode)) {
		return gerror.New("system.mode 无效，发布版只允许 product 模式")
	}
	if runmode.IsProduct(mode) {
		if err := prepareProductionConnections(data); err != nil {
			return err
		}
	}
	content, err := json.Marshal(data)
	if err != nil {
		return gerror.New("Server 配置格式无效")
	}
	adapter, err := gcfg.NewAdapterContent(string(content))
	if err != nil {
		return gerror.New("加载 Server 配置失败")
	}
	g.Cfg().SetAdapter(adapter)
	if _, err := runmode.Apply(ctx, g.Cfg()); err != nil {
		return gerror.New("应用 system.mode 失败")
	}
	if err := token.ValidateSigningSecrets(ctx, mode); err != nil {
		return err
	}
	return validateRedisPasswordForMode(ctx, mode)
}
