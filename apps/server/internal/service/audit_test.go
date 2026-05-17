package service

import (
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestAuditPayloadJSONSanitizesSensitiveValues(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		payload := auditPayloadJSON(map[string]interface{}{
			"password": "secret",
			"name":     "tenant",
			"token":    "abc",
		})
		t.Assert(payload, `{"name":"tenant","password":"***","token":"***"}`)
	})
}
