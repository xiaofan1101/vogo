package service

import (
	"strings"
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

func TestMemberAdjustPointsUpdateSQLDoesNotUseReturning(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		sql := memberAdjustPointsUpdateSQL()
		upper := strings.ToUpper(sql)

		t.Assert(strings.Contains(upper, "UPDATE TENANT_MEMBER"), true)
		t.Assert(strings.Contains(upper, "POINTS = POINTS + $1"), true)
		t.Assert(strings.Contains(upper, "RETURNING"), false)
		t.Assert(strings.Contains(upper, "LIMIT"), false)
	})
}
