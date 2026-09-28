package logconfig

import (
	"os"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestLogConfigUsesGeneratedDao(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		raw, err := os.ReadFile("log_config.go")
		t.AssertNil(err)

		source := string(raw)
		t.Assert(strings.Contains(source, "dao.SysConfig.Ctx(ctx)"), true)
		t.Assert(strings.Contains(source, "g.DB()"), false)
	})
}
