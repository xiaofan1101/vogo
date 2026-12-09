package devtool

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/service/devtool/generator"
	"vogo/internal/test/pgtest"
)

func TestGeneratedMenuLookupFirstAndRepeatPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	rollback := errors.New("rollback generated-menu fixtures")
	err := tenancy.Service().WithTenantContext(context.Background(), tenantID, func(ctx context.Context, tx gdb.TX) error {
		data := generator.TplData{EntityName: "ScanFixture", ModulePath: "tests", ShortTable: "scan_fixture", Resource: "tests:scan-fixture"}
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
			if count != 8 {
				return fmt.Errorf("generated menu count=%d, want one menu, four buttons and three recycle bin buttons", count)
			}
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatalf("first/repeat generated-menu lookup: %v", err)
	}
}
