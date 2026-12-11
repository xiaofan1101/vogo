package runmode

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/os/gcfg"
	"github.com/gogf/gf/v2/util/gmode"
)

// system.mode 的 product、production 两种写法都按生产模式处理；各处生产检查共用这一个判断，
// 否则只认其中一种写法的检查会被另一种写法绕过。
func TestIsProductAcceptsBothSpellings(t *testing.T) {
	for mode, want := range map[string]bool{
		"product":      true,
		"production":   true,
		" Production ": true,
		"PRODUCT":      true,
		"develop":      false,
		"testing":      false,
		"staging":      false,
		"":             false,
	} {
		if got := IsProduct(mode); got != want {
			t.Errorf("IsProduct(%q) = %v, want %v", mode, got, want)
		}
	}
}

// 运行模式由配置文件的 system.mode 决定，不读环境变量：发布包里打的是哪个环境的配置，就按那份配置的模式运行。
// 没写时按生产模式，打开全部生产检查；写错时启动失败，不能悄悄落到开发模式放开代码生成等开发功能。
func TestFromConfigValue(t *testing.T) {
	for value, want := range map[string]string{
		"":           "product",
		"develop":    "develop",
		" Develop ":  "develop",
		"testing":    "testing",
		"product":    "product",
		"production": "product",
		"PRODUCTION": "product",
	} {
		got, err := FromConfigValue(value)
		if err != nil || got != want {
			t.Errorf("FromConfigValue(%q) = %q, %v; want %q", value, got, err, want)
		}
	}
	for _, value := range []string{"dev", "prod", "staging", "release"} {
		if got, err := FromConfigValue(value); err == nil {
			t.Errorf("FromConfigValue(%q) = %q, want an error for an unknown mode", value, got)
		}
	}
}

func TestApplySetsTheGoFrameModeFromConfig(t *testing.T) {
	previous := gmode.Mode()
	t.Cleanup(func() { gmode.Set(previous) })
	for content, want := range map[string]string{
		"system:\n  mode: develop\n":    "develop",
		"system:\n  mode: product\n":    "product",
		"server:\n  address: ':8888'\n": "product",
	} {
		adapter, err := gcfg.NewAdapterContent(content)
		if err != nil {
			t.Fatal(err)
		}
		mode, err := Apply(context.Background(), gcfg.NewWithAdapter(adapter))
		if err != nil || mode != want || gmode.Mode() != want {
			t.Errorf("Apply(%q) = %q, %v and gmode %q; want %q", content, mode, err, gmode.Mode(), want)
		}
	}
	adapter, err := gcfg.NewAdapterContent("system:\n  mode: staging\n")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = Apply(context.Background(), gcfg.NewWithAdapter(adapter)); err == nil {
		t.Error("Apply must reject an unknown system.mode")
	}
}
