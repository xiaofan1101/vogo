package config

import (
	"context"
	"testing"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/model"
)

// 全局 IP 黑名单是平台专属配置，与后台登录 IP 白名单用同一种名单格式，页面用黑名单模式的编辑器。
func TestIPBlocklistDefinitionIsPlatformOnly(t *testing.T) {
	def, ok := DefinitionFor(IPBlocklistKey)
	if !ok || !def.Platform || def.Kind != KindIPBlocklist || def.Default != "" {
		t.Fatalf("%s definition = %+v", IPBlocklistKey, def)
	}
	if err := def.Validate("203.0.113.0/24 # 扫描器\n2001:db8::1"); err != nil {
		t.Fatalf("a valid list must pass, got %v", err)
	}
	if err := def.Validate("203.0.113.300"); err == nil {
		t.Fatal("an invalid address must be rejected")
	}
}

// 保存时名单不能包含保存人当前的 IP，否则保存后自己马上就访问不了；取不到当前 IP 时照常保存。
func TestIPBlocklistSavingRefusesTheSaversOwnAddress(t *testing.T) {
	at := func(ip string) context.Context {
		return bizctx.WithValues(context.Background(), bizctx.Values{ClientIP: ip})
	}
	input := model.ConfigUpdateInput{Values: map[string]string{IPBlocklistKey: "203.0.113.0/24"}}
	err := checkIPBlocklistSetting(at("203.0.113.25"), input)
	if message, ok := inputerror.Message(err); !ok || message.Key != "config.ip_blocklist_contains_current" || message.Params["ip"] != "203.0.113.25" {
		t.Fatalf("a list containing the saver's IP must be refused, got %v", err)
	}
	for _, ip := range []string{"198.51.100.7", ""} {
		if err := checkIPBlocklistSetting(at(ip), input); err != nil {
			t.Fatalf("saving from %q must be allowed, got %v", ip, err)
		}
	}
	if err := checkIPBlocklistSetting(at("203.0.113.25"), model.ConfigUpdateInput{Values: map[string]string{"other.key": "x"}}); err != nil {
		t.Fatalf("saving other settings must not check the blocklist, got %v", err)
	}
}
