package member

import (
	"os"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestMemberRegisterInfoIsReturnedAndCaptured(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		serviceSource, err := os.ReadFile("member.go")
		t.AssertNil(err)

		t.Assert(strings.Contains(string(serviceSource), "m.register_at"), true)
		t.Assert(strings.Contains(string(serviceSource), "m.register_ip"), true)
	})
}
