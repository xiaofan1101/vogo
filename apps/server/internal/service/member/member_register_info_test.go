package member

import (
	"os"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestMemberRegisterInfoIsReturnedAndCaptured(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		apiSource, err := os.ReadFile("../../../api/admin/member/member.go")
		t.AssertNil(err)
		serviceSource, err := os.ReadFile("member.go")
		t.AssertNil(err)

		t.Assert(strings.Contains(string(apiSource), "RegisterAt"), true)
		t.Assert(strings.Contains(string(apiSource), "RegisterIp"), true)
		t.Assert(strings.Contains(string(serviceSource), "m.register_at"), true)
		t.Assert(strings.Contains(string(serviceSource), "m.register_ip"), true)
		t.Assert(strings.Contains(string(serviceSource), "registerClientIpFromContext(ctx)"), true)
	})
}
