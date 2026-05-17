package service

import (
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestNormalizeMemberIdentity(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(normalizeMemberIdentity("  Alice "), "alice")
		t.Assert(normalizeMemberIdentity("13800138000"), "13800138000")
		t.Assert(isValidMemberIdentity(""), false)
		t.Assert(isValidMemberIdentity("alice"), true)
	})
}
