package openapi

import (
	"testing"

	"vogo/internal/library/i18n"
)

// 内置开放 API 的默认名称和所属服务名都登记在翻译表里。
func TestOpenAPICatalogTextsAreRegistered(t *testing.T) {
	for _, api := range openAPICatalog {
		for _, key := range []string{openAPIDefaultNameKey(api.Code), openAPIServiceNameKey(api.Service)} {
			if !i18n.Has(key) {
				t.Errorf("translation catalog has no %s", key)
			}
		}
	}
}
