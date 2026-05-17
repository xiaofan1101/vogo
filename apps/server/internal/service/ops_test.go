package service

import (
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestBuildOpsStatus(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		item := buildOpsStatus("database", true, "")
		t.Assert(item.Name, "database")
		t.Assert(item.Status, "ok")

		item = buildOpsStatus("redis", false, "dial failed")
		t.Assert(item.Status, "error")
		t.Assert(item.Message, "dial failed")
	})
}
