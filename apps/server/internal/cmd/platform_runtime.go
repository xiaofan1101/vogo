package cmd

import (
	"context"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/notification"
	"vogo/internal/library/outboundhttp"
	"vogo/internal/library/requestorigin"
	"vogo/internal/library/safelog"
	systemconfig "vogo/internal/service/system/config"
)

// registerPlatformRuntimeSettings 把后台「系统配置」里只有平台能改的设置交给不能引用 service 的库：跨域白名单、
// 部署允许访问的内网地址和网段在值变化时推过去（登记时先按当前值应用一次，启动时还没读库，是默认值；ApplyRuntime 读到
// 库里的值后、之后本机保存或定时刷新读到新值时再应用，不用重启）；平台发件账户每次发信时现读现解密。
func registerPlatformRuntimeSettings(ctx context.Context) {
	cfg := systemconfig.Config()
	cfg.OnPlatformRuntimeChange(ctx, []string{systemconfig.CORSAllowedOriginsKey}, applyCORSAllowedOrigins)
	cfg.OnPlatformRuntimeChange(ctx, []string{systemconfig.OutboundPrivateOriginsKey, systemconfig.OutboundPrivateCIDRsKey}, applyOutboundAllowlist)
	notification.SetPlatformSMTPSource(platformSMTPConfig)
}

func applyCORSAllowedOrigins(ctx context.Context) {
	requestorigin.SetConfiguredOrigins(ctx, systemconfig.Config().PlatformRuntimeLines(systemconfig.CORSAllowedOriginsKey))
}

// applyOutboundAllowlist 换上部署允许访问的内网地址和网段。值保存时已校验；库里的值仍无效时（例如从旧备份恢复）
// 沿用当前设置并记警告。
func applyOutboundAllowlist(ctx context.Context) {
	cfg := systemconfig.Config()
	origins := cfg.PlatformRuntimeLines(systemconfig.OutboundPrivateOriginsKey)
	cidrs := cfg.PlatformRuntimeLines(systemconfig.OutboundPrivateCIDRsKey)
	if err := outboundhttp.SetDeploymentAllowlist(origins, cidrs); err != nil {
		g.Log().Warningf(ctx, "后台配置的外连内网地址无效，沿用当前设置 error=%s", safelog.DiagnosticError(err))
	}
}

// platformSMTPConfig 读平台发件账户的当前值，密码当场解密：加密主密钥或 KMS 暂时不可用时，恢复后下一封邮件就能发，
// 不用等改配置或重启。解密失败时记警告、按没有设置密码处理：填了账号的发件账户因此不完整，发信报配置不完整，
// 找回密码不提供邮件方式。
func platformSMTPConfig(ctx context.Context) notification.SMTPConfig {
	cfg := systemconfig.Config()
	password, err := cfg.PlatformRuntimeSecret(ctx, systemconfig.MailSMTPPasswordKey)
	if err != nil {
		g.Log().Warningf(ctx, "平台发件账户的密码解密失败，按没有设置密码处理 error=%s", safelog.DiagnosticError(err))
		password = ""
	}
	return notification.SMTPConfig{
		Host:       cfg.PlatformRuntimeString(systemconfig.MailSMTPHostKey),
		Port:       cfg.PlatformRuntimeInt(systemconfig.MailSMTPPortKey),
		Username:   cfg.PlatformRuntimeString(systemconfig.MailSMTPUsernameKey),
		Password:   password,
		From:       cfg.PlatformRuntimeString(systemconfig.MailSMTPFromKey),
		TLSMode:    cfg.PlatformRuntimeString(systemconfig.MailSMTPTLSModeKey),
		ServerName: cfg.PlatformRuntimeString(systemconfig.MailSMTPServerNameKey),
	}
}
