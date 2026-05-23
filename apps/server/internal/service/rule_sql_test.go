package service

import (
	"strings"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestRuleMemberPointsUpdateSQLDoesNotUseReturning(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		sql := ruleMemberPointsUpdateSQL()
		upper := strings.ToUpper(sql)

		t.Assert(strings.Contains(upper, "UPDATE TENANT_MEMBER"), true)
		t.Assert(strings.Contains(upper, "POINTS = POINTS + $1"), true)
		t.Assert(strings.Contains(upper, "RETURNING"), false)
		t.Assert(strings.Contains(upper, "LIMIT"), false)
	})
}
