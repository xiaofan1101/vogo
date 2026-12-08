package org

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility/snowflake"
)

// 启停不存在或已删除的岗位时提示刷新，不能静默成功。
func TestPostStatusRejectsMissingPostsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := Post().SetStatus(ctx, []int64{snowflake.GenID()}, consts.StatusDisabled); err == nil {
			return fmt.Errorf("changing the status of a missing post must fail")
		}
		return nil
	})
}
