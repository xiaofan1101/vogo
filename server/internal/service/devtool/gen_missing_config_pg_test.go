package devtool

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 预览、执行生成遇到不存在的生成配置返回「生成配置不存在」。修复前用 fmt.Errorf 报错，没有编码，接口返回「系统内部错误」(500)。
// 执行生成只测它第一步调用的 loadGenerationData（编号不存在时在写任何文件之前返回），不调用 Execute：它会往源码目录写文件。
func TestGenerationWithAMissingConfigIsAClientErrorPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, _ gdb.TX, _ bizfixture.Fixture) error {
		missing := snowflake.GenID()
		_, err := New().Preview(ctx, missing)
		if e := bizfixture.ExpectClientError(err, "devtool.config_not_found"); e != nil {
			return fmt.Errorf("preview: %w", e)
		}
		_, _, err = New().loadGenerationData(ctx, missing)
		if e := bizfixture.ExpectClientError(err, "devtool.config_not_found"); e != nil {
			return fmt.Errorf("execute: %w", e)
		}
		return nil
	})
}
