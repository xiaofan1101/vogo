package org

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/model"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility/snowflake"
)

func TestPostEditReportsDuplicateCodeAndMissingPostPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		code := fmt.Sprintf("dup_post_%d", snowflake.GenID())
		err := Post().Edit(ctx, &model.PostEditInput{Id: snowflake.GenID(), Name: "不存在", Code: code + "_x", Status: 1})
		if err == nil || !strings.Contains(err.Error(), "岗位不存在") {
			t.Fatalf("updating a missing post must fail, got %v", err)
		}
		if err := Post().Edit(ctx, &model.PostEditInput{Name: "岗位一", Code: code, Status: 1}); err != nil {
			return err
		}
		// 唯一冲突会中止测试所在的外层事务，所以放在最后检查。
		err = Post().Edit(ctx, &model.PostEditInput{Name: "岗位二", Code: code, Status: 1})
		if err == nil || !strings.Contains(err.Error(), "岗位编码已存在") {
			t.Fatalf("duplicate post code must be reported in plain words, got %v", err)
		}
		return nil
	})
}
