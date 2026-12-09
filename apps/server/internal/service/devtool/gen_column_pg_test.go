package devtool

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/service/devtool/parser"
	"vogo/internal/test/bizfixture"
)

// 状态字段默认绑定的字典必须是平台内置字典，否则生成的下拉框和状态标签都是空的。
func TestInferStatusColumnBindsBuiltinPlatformDictPostgres(t *testing.T) {
	columns := InferColumns("demo_order", []parser.Column{{Name: "status", Type: "smallint", GoType: "int"}}, 0)
	dictType, _ := columns[0]["dictType"].(string)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		count, err := dao.SysDictType.Ctx(ctx).TX(tx).Where(do.SysDictType{TenantId: consts.DefaultTenantId, Type: dictType, IsBuiltin: true}).Count()
		if err != nil {
			return err
		}
		if count != 1 {
			return fmt.Errorf("status columns bind dictionary %q, which is not a built-in platform dictionary", dictType)
		}
		return nil
	})
}
