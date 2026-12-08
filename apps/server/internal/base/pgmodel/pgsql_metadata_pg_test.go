package pgmodel

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/testutil/pgtest"
)

type metadataFixtureDAO struct{ table string }

func (d metadataFixtureDAO) Table() string { return d.table }
func (d metadataFixtureDAO) DB() gdb.DB    { return g.DB() }

func TestQualifiedPostgresMetadataAndTransactionRollback(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires isolated PostgreSQL integration database")
	}
	restore, err := pgtest.ConfigureGoFrameDefaultFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := restore(); err != nil {
			t.Error(err)
		}
	})
	ctx := context.Background()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	table, tenantSchema := "metadata_probe_"+suffix, "metadata_tenant_"+suffix
	source := metadataFixtureDAO{table: table}
	wantRollback := errors.New("rollback isolated metadata fixture")
	err = g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		// Names are generated entirely by this test. DDL and all fixture writes
		// belong to this transaction and are rolled back, leaving no test schema.
		if _, err := tx.ExecContext(ctx, "CREATE SCHEMA "+tenantSchema); err != nil {
			return err
		}
		for _, schema := range []string{"public", "shared", tenantSchema} {
			if _, err := tx.ExecContext(ctx, "CREATE TABLE "+schema+"."+table+" (id bigint PRIMARY KEY, status varchar(64) NOT NULL, updated_at timestamptz NOT NULL DEFAULT now())"); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, "INSERT INTO "+schema+"."+table+" (id,status) VALUES (1, $1)", schema); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, "SELECT set_config('search_path',$1,true)", tenantSchema+",shared,public"); err != nil {
			return err
		}
		data := struct {
			Status    string
			UpdatedAt *gtime.Time
		}{Status: "public-updated", UpdatedAt: gtime.Now()}
		if _, err := PublicTX(ctx, tx, source).Where("id", 1).Data(data).Update(); err != nil {
			return fmt.Errorf("qualified public update: %w", err)
		}
		data.Status = "shared-updated"
		if _, err := Shared(ctx, source).TX(tx).Where("id", 1).Data(data).Update(); err != nil {
			return fmt.Errorf("qualified shared update: %w", err)
		}
		for _, check := range []struct{ schema, status string }{{"public", "public-updated"}, {"shared", "shared-updated"}, {tenantSchema, tenantSchema}} {
			value, err := tx.GetValue("SELECT status FROM "+check.schema+"."+table+" WHERE id=$1", 1)
			if err != nil {
				return err
			}
			if value.String() != check.status {
				return fmt.Errorf("wrong schema target: %s got %q", check.schema, value.String())
			}
		}
		return wantRollback
	})
	if !errors.Is(err, wantRollback) {
		t.Fatalf("cross-schema ORM execution: %v", err)
	}
	for _, schema := range []string{"public", "shared", tenantSchema} {
		value, err := g.DB().GetValue(ctx, "SELECT to_regclass($1)", schema+"."+table)
		if err != nil || !value.IsEmpty() {
			t.Fatalf("transaction escaped rollback: %s.%s: %v, %v", schema, table, value, err)
		}
	}
}
