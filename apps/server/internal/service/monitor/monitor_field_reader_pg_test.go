package monitor

import (
	"context"
	"strconv"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/library/fieldpolicy"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 按编号读取告警规则的受控字段时规则不存在（传错或已删除），按无权查看拒绝，不能把数据库的「没有行」交给接口报 500。
func TestAlertRuleFieldReaderDeniesMissingRulePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		_, err := fieldpolicy.ReadProjection(ctx, tx, "monitor:alert-rule", strconv.FormatInt(snowflake.GenID(), 10))
		return bizfixture.ExpectClientError(err, "field_permission.denied")
	})
}
