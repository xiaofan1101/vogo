package config

import (
	"context"
	"strings"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/model"
	systemaccess "vogo/internal/service/system/access"
)

// 配置键只有一个管理入口。读取、保存、恢复默认和历史记录共用相同的归属判断。
// 配置定义和运行时键不随菜单分组改变，保留继承、平台约束和缓存刷新规则。
const (
	SystemPage      = "system"
	LoginPolicyPage = "login-policy"
	AllowlistPage   = "ip-allowlist"
	BlocklistPage   = "ip-blocklist"
	NetworkPage     = "network"
)

func settingPage(def Definition) string {
	switch def.Key {
	case AdminIPAllowlistKey:
		return AllowlistPage
	case IPBlocklistKey:
		return BlocklistPage
	case MemberAccessTokenExpireMinutesKey:
		return LoginPolicyPage
	}
	if def.Group == "auth" || strings.HasPrefix(def.Key, "security.login.") ||
		strings.HasPrefix(def.Key, "security.password.") || strings.HasPrefix(def.Key, "security.mfa.") {
		return LoginPolicyPage
	}
	if def.Group == "security" {
		return NetworkPage
	}
	return SystemPage
}

// 安全配置接口的路由权限是各分组的并集，在加载配置前再次校验具体分组。
func checkPage(ctx context.Context, page, action string) error {
	var prefix string
	switch page {
	case SystemPage:
		prefix = "system:config:"
	case LoginPolicyPage, AllowlistPage:
		prefix = "security:" + page + ":"
	case NetworkPage, BlocklistPage:
		if bizctx.TenantID(ctx) != consts.DefaultTenantId {
			return newPlatformConfigError()
		}
		prefix = "platform:network-security:"
		if page == BlocklistPage {
			prefix = "platform:ip-blocklist:"
		}
	default:
		return inputerror.New(consts.CodeNoPermission, "access.forbidden")
	}
	return systemaccess.RequireAccessCode(ctx, prefix+action, "access.forbidden")
}

func (s *Service) PageSettings(ctx context.Context, page string) ([]model.ConfigSetting, error) {
	if err := checkPage(ctx, page, "list"); err != nil {
		return nil, err
	}
	return s.settings(ctx, page)
}

func (s *Service) SavePage(ctx context.Context, page string, in model.ConfigUpdateInput) error {
	if err := checkPage(ctx, page, "edit"); err != nil {
		return err
	}
	// 在任何校验、外部探测和写入之前整批检查，包含 reset 和混合请求。
	allowed := func(key string) bool {
		def, ok := DefinitionFor(key)
		return ok && settingPage(def) == page
	}
	for key := range in.Values {
		if !allowed(key) {
			return inputerror.New(consts.CodeNoPermission, "access.forbidden")
		}
	}
	for _, key := range in.Reset {
		if !allowed(key) {
			return inputerror.New(consts.CodeNoPermission, "access.forbidden")
		}
	}
	return s.UpdateSettings(ctx, in)
}

func (s *Service) PageChanges(ctx context.Context, page string, in model.ConfigChangeListInput) (*model.ConfigChangeListOutput, error) {
	if err := checkPage(ctx, page, "list"); err != nil {
		return nil, err
	}
	return s.changes(ctx, page, in)
}
