package devtool

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/hack/cli/generator"
	"vogo/internal/base/tenancy"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/testutil/pgtest"
)

func TestGeneratedMenuLookupFirstAndRepeatPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	rollback := errors.New("rollback generated-menu fixtures")
	err := tenancy.Service().WithTenantContext(context.Background(), tenantID, func(ctx context.Context, tx gdb.TX) error {
		data := generator.TplDataV2{EntityName: "ScanFixture", ModulePath: "tests", ShortTable: "scan_fixture"}
		var menuID int64
		for range 2 {
			var err error
			if menuID, err = ensureGeneratedMenuTx(ctx, tx, tenantID, 0, data, menuID); err != nil {
				return err
			}
			count, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: tenantID}).Count()
			if err != nil {
				return err
			}
			if count != 5 {
				return fmt.Errorf("generated menu count=%d, want one menu and four buttons", count)
			}
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatalf("first/repeat generated-menu lookup: %v", err)
	}
}
