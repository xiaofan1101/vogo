package config

import (
	"context"
	"testing"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
)

func languageContext(lang i18n.Lang) context.Context {
	return bizctx.WithValues(context.Background(), bizctx.Values{Language: string(lang)})
}

// 管理员没有填写维护提示时按请求语言给默认提示；填写的提示是数据，原样显示。
func TestMaintenanceDisplayMessage(t *testing.T) {
	unset := Maintenance{Enabled: true}
	if got := unset.DisplayMessage(languageContext(i18n.ZhCN)); got != "系统维护中，请稍后再试" {
		t.Errorf("中文默认提示 = %q", got)
	}
	if got := unset.DisplayMessage(languageContext(i18n.EnUS)); got != "The system is under maintenance. Please try again later." {
		t.Errorf("English default message = %q", got)
	}
	filled := Maintenance{Enabled: true, Message: "平台升级中"}
	if got := filled.DisplayMessage(languageContext(i18n.EnUS)); got != "平台升级中" {
		t.Errorf("an administrator's message must be shown as written, got %q", got)
	}
	if def, _ := DefinitionFor(TenantMaintenanceMessageKey); def.Default != "" {
		t.Errorf("the maintenance message must default to blank, got %q", def.Default)
	}
}
