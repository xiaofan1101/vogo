package config

import (
	"testing"

	"vogo/internal/library/i18n"
)

// 每项配置的名称、说明，每个分组的标题，每个下拉、多选选项的名称都登记在翻译表里（中英文由 i18n 包的测试保证一致）。
func TestConfigTextsAreRegistered(t *testing.T) {
	for _, def := range Definitions() {
		for _, key := range []string{NameKey(def.Key), RemarkKey(def.Key)} {
			if !i18n.Has(key) {
				t.Errorf("translation catalog has no %s", key)
			}
		}
		if def.Kind == KindSelect || def.Kind == KindMultiSelect {
			for _, option := range def.Options {
				if key := OptionKey(def.Key, option); !i18n.Has(key) {
					t.Errorf("translation catalog has no %s", key)
				}
			}
		}
	}
	for _, group := range ConfigGroups {
		if !i18n.Has(GroupKey(group)) {
			t.Errorf("translation catalog has no %s", GroupKey(group))
		}
	}
}
