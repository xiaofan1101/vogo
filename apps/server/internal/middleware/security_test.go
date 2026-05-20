package middleware

import (
	"errors"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestSecurityGuardFailsOpenOnDetectorError(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(securityCheckShouldFailOpen(errors.New("relation sys_security_ip_block does not exist")), true)
		t.Assert(securityCheckShouldFailOpen(nil), false)
	})
}
