package identity

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/directory"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 较旧的预览不能覆盖之后已经应用的同步结果，否则目录里已删除的用户会被重新激活。
func TestOlderSyncPreviewCannotOverrideANewerApplyPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := bizctx.TenantID(ctx)
		sourceID := snowflake.GenID()
		cfg := directory.Config{Kind: "ldap", Organization: &directory.OrganizationConfig{Mode: "independent", Mappings: []directory.OrganizationMapping{}}}
		settings, err := identityJSON(ctx, tenant, sourceID, IdentityConfigPurpose, cfg)
		if err != nil {
			return err
		}
		if err = pgmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Data(do.AdminIdentitySource{Id: sourceID, TenantId: tenant, Name: "同步顺序", Kind: "ldap", Status: 1, Version: 1, Settings: settings}).Insert()); err != nil {
			return err
		}
		snap := directory.Snapshot{Departments: []directory.Department{{ID: "team", Name: "研发部"}}}
		insertRun := func(createdAt time.Time) (int64, error) {
			runID := snowflake.GenID()
			payload, err := identityJSON(ctx, tenant, runID, IdentitySnapshotPurpose, snap)
			if err != nil {
				return 0, err
			}
			return runID, pgmodel.RequireOne(dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Data(do.AdminIdentitySyncRun{Id: runID, TenantId: tenant, SourceId: sourceID, SourceVersion: 1, Mode: "preview", Status: "ready", CreatedAt: gtime.New(createdAt), Snapshot: payload}).Insert())
		}
		older, err := insertRun(time.Now().Add(-2 * time.Minute))
		if err != nil {
			return err
		}
		newer, err := insertRun(time.Now().Add(-time.Minute))
		if err != nil {
			return err
		}
		if err := applyIdentityRunTx(ctx, tx, newer, false); err != nil {
			return err
		}
		if err := applyIdentityRunTx(ctx, tx, older, false); err == nil || !strings.Contains(err.Error(), "更新的同步") {
			return fmt.Errorf("an older preview must not override a newer applied sync, got %v", err)
		}
		return nil
	})
}
