package service

import (
	"strings"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestBuildLogModuleConfigQueryDoesNotEmbedLimit(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		query := buildLogModuleConfigQuery()

		t.Assert(strings.Contains(strings.ToLower(query), "limit 1"), false)
		t.Assert(strings.Contains(query, "sys.log.module"), true)
	})
}
