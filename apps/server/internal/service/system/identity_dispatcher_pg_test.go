package system

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/security/directory"
	"vogo/internal/tenancy"
	"vogo/utility"
)

func TestIdentityAdmissionAcrossWorkersPostgres(t *testing.T) {
	if os.Getenv("VOGO_RUN_DB_TESTS") != "1" {
		t.Skip("requires isolated PostgreSQL")
	}
	t.Setenv("VOGO_JOB_CENTER_AES_KEY", strings.Repeat("a", 32))
	tenant := fmt.Sprintf("ids_%d", utility.GenID())
	other := tenant + "b"
	for _, id := range []string{tenant, other} {
		if _, err := dbmodel.Public(context.Background(), dao.Tenant).Data(do.Tenant{Id: id, Name: "身份调度测试", SchemaMode: "shared", SchemaName: "shared", Status: 1}).Insert(); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		for _, id := range []string{tenant, other} {
			for _, table := range []string{"shared.admin_identity_sync_item", "shared.admin_identity_sync_run", "shared.admin_identity_source"} {
				_, _ = g.DB().Exec(context.Background(), "DELETE FROM "+table+" WHERE tenant_id=$1", id)
			}
			_, _ = g.DB().Exec(context.Background(), "DELETE FROM public.tenant WHERE id=$1", id)
		}
	})
	ids := make([]int64, 4)
	for i := range ids {
		id := utility.GenID()
		ids[i] = id
		target := tenant
		if i == 3 {
			target = other
		}
		ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: target})
		cfg, err := identityJSON(ctx, target, id, IdentityConfigPurpose, directory.Config{Kind: "moka", Organization: &directory.OrganizationConfig{Mode: "independent", Mappings: []directory.OrganizationMapping{}}})
		if err != nil {
			t.Fatal(err)
		}
		err = tenancy.Service().WithTenantContext(ctx, target, func(ctx context.Context, tx gdb.TX) error {
			if _, err := dao.AdminIdentitySource.Ctx(ctx).TX(tx).Data(do.AdminIdentitySource{Id: id, TenantId: target, Name: "来源", Kind: "moka", Status: 1, Version: 1, Settings: cfg, NextSyncAt: gtime.New(time.Now().Add(time.Hour))}).Insert(); err != nil {
				return err
			}
			_, err := enqueueIdentitySyncTx(ctx, tx, entity.AdminIdentitySource{Id: id, TenantId: target, Version: 1, Kind: "moka"}, "preview")
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenant})
	release := make(chan struct{})
	defer close(release)
	started := make(chan struct{}, 2)
	done := make(chan error, 2)
	read := func(ctx context.Context, _ directory.Config) (directory.Snapshot, error) {
		started <- struct{}{}
		select {
		case <-release:
		case <-ctx.Done():
		}
		return directory.Snapshot{}, nil
	}
	for _, i := range []int{0, 1} {
		go func(id int64) { done <- IdentitySource().processIdentitySyncWithReader(ctx, id, read) }(ids[i])
		select {
		case <-started:
		case err := <-done:
			t.Fatalf("worker returned before directory read: %v", err)
		case <-time.After(2 * time.Second):
			t.Fatal("worker not admitted")
		}
	}
	var unexpected atomic.Int32
	blocked := func(context.Context, directory.Config) (directory.Snapshot, error) {
		unexpected.Add(1)
		return directory.Snapshot{}, nil
	}
	for _, i := range []int{0, 2} {
		if err := IdentitySource().processIdentitySyncWithReader(ctx, ids[i], blocked); err != nil {
			t.Fatal(err)
		}
	}
	if unexpected.Load() != 0 {
		t.Fatal("tenant/source concurrency limit bypassed")
	}
	otherCtx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: other})
	if err := IdentitySource().processIdentitySyncWithReader(otherCtx, ids[3], blocked); err != nil {
		t.Fatal(err)
	}
	if unexpected.Load() != 1 {
		t.Fatal("healthy tenant blocked")
	}
	// Expire one owned lease during external I/O; stale completion cannot publish a snapshot.
	if _, err := g.DB().Exec(context.Background(), "UPDATE shared.admin_identity_sync_run SET lease_until=NOW()-INTERVAL '1 second' WHERE tenant_id=$1 AND source_id=$2", tenant, ids[0]); err != nil {
		t.Fatal(err)
	}
	release <- struct{}{}
	release <- struct{}{}
	failures := 0
	for range 2 {
		select {
		case err := <-done:
			if err != nil {
				failures++
			}
		case <-time.After(3 * time.Second):
			t.Fatal("workers did not finish")
		}
	}
	if failures != 1 {
		t.Fatalf("expired completion failures=%d want 1", failures)
	}
	value, err := g.DB().GetValue(context.Background(), "SELECT count(*) FROM shared.admin_identity_sync_run WHERE tenant_id=$1 AND source_id=$2 AND status='ready'", tenant, ids[0])
	if err != nil || value.Int() != 0 {
		t.Fatalf("expired lease published result: %v %v", value, err)
	}
	// Discovery reads durable source/run state using the actual tenant/RLS query.
	cursor := ""
	found := map[int64]bool{}
	for range 10 {
		candidates, err := scanIdentityCandidates(context.Background(), &cursor)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range candidates {
			found[c.SourceID] = true
		}
		if cursor == "" {
			break
		}
	}
	if !found[ids[2]] {
		t.Fatal("queued source missing from bounded discovery")
	}
}
