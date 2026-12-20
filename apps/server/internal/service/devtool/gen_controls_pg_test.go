package devtool

import (
	"context"
	"os"
	"testing"

	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/model"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

func TestGeneratedControlMatrixPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	useTestDDLDB(t)
	copyInitSQL(t, t.TempDir())
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: snowflake.GenID()})
	in := visualTableInput(matrixTable)
	standard := in.Columns
	in.Columns = standard[:2:2]
	for _, col := range controlMatrixColumns()[1:] {
		in.Columns = append(in.Columns, model.GenCreateTableColumn{Name: col.Name, SqlType: col.SqlType, Comment: col.Dc, Nullable: !col.Required, IsMultiValue: col.IsArray()})
	}
	in.Columns = append(in.Columns, standard[6:]...)
	if _, err := New().CreateTable(ctx, in); err != nil {
		t.Fatal(err)
	}
	dropTestTable(t, matrixTable)
	cfg := primaryKeyTestConfig()
	cfg.TableName, cfg.ModuleName = matrixTable, "gencheck"
	cfg.MasterColumns = gjson.New(controlMatrixColumns())
	if err := cfg.Options.Set("presetStep.formGridCols", 3); err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(ctx, "CREATE UNIQUE INDEX matrix_unrelated ON shared.gen_control_matrix(tenant_id, name, choice)"); err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(ctx, "CREATE UNIQUE INDEX matrix_incomplete ON shared.gen_control_matrix(tenant_id, name) WHERE enabled"); err != nil {
		t.Fatal(err)
	}
	if _, err := buildGenerationData(ctx, cfg, genTableColumns); err == nil {
		t.Fatal("unrelated / partial uniqueness accepted")
	} else if msg, ok := inputerror.Message(err); !ok || msg.Key != "devtool.unique_index_required" {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(ctx, "CREATE UNIQUE INDEX uk_gen_control_matrix_name ON shared.gen_control_matrix(tenant_id,name) WHERE deleted_at IS NULL"); err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(ctx, "SELECT public.vogo_create_tenant_partitions('default')"); err != nil {
		t.Fatal(err)
	}
	data, err := buildGenerationData(ctx, cfg, genTableColumns)
	if err != nil {
		t.Fatal(err)
	}
	if len(data.UniqueIndexes) != 1 || data.UniqueIndexes["uk_gen_control_matrix_name"] == "" {
		t.Fatalf("wrong index selection %v", data.UniqueIndexes)
	}

	artifacts, err := renderGenerationArtifacts(data)
	if err != nil {
		t.Fatal(err)
	}
	source, err := os.ReadFile("testdata/controls/roundtrip_test.go")
	if err != nil {
		t.Fatal(err)
	}
	runGeneratedModuleTest(t, withMatrixDAO(t, artifacts), "TestGeneratedControlsPostgres", string(source))
}
