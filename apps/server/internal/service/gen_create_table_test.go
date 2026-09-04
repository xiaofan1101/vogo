package service

import (
	"os"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/test/gtest"

	"vogo/internal/consts"
	"vogo/internal/model"
)

func TestValidateGenIdentifierRejectsUnsafeName(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(validateGenIdentifier("admin_dept"), true)
		t.Assert(validateGenIdentifier("_draft_table2"), true)
		t.Assert(validateGenIdentifier("bad-name"), false)
		t.Assert(validateGenIdentifier("admin_dept;drop table sys_user"), false)
		t.Assert(validateGenIdentifier(""), false)
	})
}

func TestNormalizeGenCreateTableInputReturnsCodedClientErrors(t *testing.T) {
	for _, input := range []model.GenCreateTableInput{
		{SchemaName: "bad-schema", TableName: "demo", Columns: []model.GenCreateTableColumn{{Name: "id", SqlType: "bigint"}}},
		{SchemaName: "shared", TableName: "demo"},
	} {
		_, _, _, err := normalizeGenCreateTableInput(input)
		if gerror.Code(err).Code() != consts.CodeParamInvalid {
			t.Fatalf("expected coded parameter error, got %v", err)
		}
	}
}

func TestNormalizeGenColumnTypeRejectsUnsafeType(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		sqlType, err := normalizeGenColumnType("varchar(64)")
		t.AssertNil(err)
		t.Assert(sqlType, "varchar(64)")

		sqlType, err = normalizeGenColumnType("NUMERIC(12,2)")
		t.AssertNil(err)
		t.Assert(sqlType, "numeric(12,2)")

		_, err = normalizeGenColumnType("text); drop table sys_user; --")
		t.AssertNE(err, nil)
	})
}

func TestNormalizeGenCreateTableInputKeepsSupportedUIColumns(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		schemaName, tableName, columns, err := normalizeGenCreateTableInput(model.GenCreateTableInput{
			SchemaName:   "shared",
			TableName:    "demo_order",
			TableComment: "订单'测试",
			Columns: []model.GenCreateTableColumn{
				{Name: "id", SqlType: "bigserial", Comment: "主键", IsPrimary: true},
				{Name: "tenant_id", SqlType: "varchar(32)", Comment: "租户"},
				{Name: "name", SqlType: "varchar(64)", Comment: "名称", Nullable: false, DefaultValue: "'new'"},
				{Name: "created_at", SqlType: "timestamp", Comment: "创建时间", Nullable: false, DefaultValue: "now()"},
			},
		})

		t.AssertNil(err)
		t.Assert(schemaName, "shared")
		t.Assert(tableName, "demo_order")
		t.Assert(len(columns), 4)
		t.Assert(columns[0].SqlType, "bigserial")
		t.Assert(columns[1].Name, "tenant_id")
		t.Assert(columns[2].DefaultValue, "'new'")
		t.Assert(columns[3].DefaultValue, "now()")
	})
}

func TestNormalizeGenCreateTableInputOnlyTargetsManagedSchemas(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		schemaName, tableName, _, err := normalizeGenCreateTableInput(model.GenCreateTableInput{
			SchemaName: "tenant_acme_01",
			TableName:  "demo_order",
			Columns: []model.GenCreateTableColumn{
				{Name: "id", SqlType: "bigserial", IsPrimary: true},
				{Name: "tenant_id", SqlType: "varchar(32)"},
			},
		})

		t.AssertNil(err)
		t.Assert(schemaName, "tenant_acme_01")
		t.Assert(tableName, "demo_order")

		_, _, _, err = normalizeGenCreateTableInput(model.GenCreateTableInput{
			SchemaName: "custom_schema",
			TableName:  "demo_order",
			Columns:    []model.GenCreateTableColumn{{Name: "id", SqlType: "bigserial", IsPrimary: true}},
		})
		t.AssertNE(err, nil)
	})
}

func TestVisualTableCreationRequiresPlatformTenantAndDedicatedDDLConnection(t *testing.T) {
	if err := validateGenCreateTableAccess("tenant_a"); gerror.Code(err).Code() != consts.CodeNoPermission {
		t.Fatalf("tenant administrator must not receive DDL capability, got %v", err)
	}
	if err := validateGenCreateTableAccess(consts.DefaultTenantId); err != nil {
		t.Fatalf("platform tenant was rejected: %v", err)
	}

	source, err := os.ReadFile("gen_create_table.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(source), `g.DB("ddl").Transaction`) {
		t.Fatal("visual table creation must use the dedicated restricted DDL connection")
	}
	if !strings.Contains(string(source), `public.vogo_create_visual_table`) {
		t.Fatal("visual table creation must run through the hardened SECURITY DEFINER function")
	}
	if strings.Contains(string(source), `tx.ExecContext(ctx, stmt)`) {
		t.Fatal("the login DDL role must not execute caller-built CREATE/ALTER/DROP statements")
	}
}

func TestNormalizeGenCreateTableInputRequiresTenantColumn(t *testing.T) {
	_, _, _, err := normalizeGenCreateTableInput(model.GenCreateTableInput{
		SchemaName: "shared",
		TableName:  "demo_order",
		Columns:    []model.GenCreateTableColumn{{Name: "id", SqlType: "bigserial", IsPrimary: true}},
	})
	if gerror.Code(err).Code() != consts.CodeParamInvalid {
		t.Fatalf("shared visual tables without tenant_id must be rejected, got %v", err)
	}

	_, _, _, err = normalizeGenCreateTableInput(model.GenCreateTableInput{
		SchemaName: "shared",
		TableName:  "demo_order",
		Columns: []model.GenCreateTableColumn{
			{Name: "id", SqlType: "bigserial", IsPrimary: true},
			{Name: "tenant_id", SqlType: "varchar(32)", Nullable: true},
		},
	})
	if gerror.Code(err).Code() != consts.CodeParamInvalid {
		t.Fatalf("nullable shared tenant_id must be rejected, got %v", err)
	}

	_, _, _, err = normalizeGenCreateTableInput(model.GenCreateTableInput{
		SchemaName: "shared",
		TableName:  "demo_order",
		Columns: []model.GenCreateTableColumn{
			{Name: "id", SqlType: "bigserial", IsPrimary: true},
			{Name: "tenant_id", SqlType: "varchar(32)", Nullable: false, DefaultValue: "'default'"},
		},
	})
	if gerror.Code(err).Code() != consts.CodeParamInvalid {
		t.Fatalf("tenant_id default must be rejected instead of silently rewritten, got %v", err)
	}

	_, _, columns, err := normalizeGenCreateTableInput(model.GenCreateTableInput{
		SchemaName: "shared",
		TableName:  "demo_order",
		Columns: []model.GenCreateTableColumn{
			{Name: "id", SqlType: "bigserial", IsPrimary: true},
			{Name: "tenant_id", SqlType: "varchar(32)", Nullable: false},
		},
	})
	if err != nil || len(columns) != 2 || columns[1].DefaultValue != "" {
		t.Fatalf("trusted tenant_id without a default must pass: %+v err=%v", columns, err)
	}
}

func TestNormalizeGenCreateTableInputBoundsDDLComplexity(t *testing.T) {
	columns := make([]model.GenCreateTableColumn, 0, maxGenVisualTableColumns+1)
	columns = append(columns, model.GenCreateTableColumn{Name: "tenant_id", SqlType: "varchar(32)"})
	for index := 1; index <= maxGenVisualTableColumns; index++ {
		columns = append(columns, model.GenCreateTableColumn{Name: "field_" + strings.Repeat("x", index%10) + string(rune('A'+index%26)), SqlType: "text"})
	}
	if _, _, _, err := normalizeGenCreateTableInput(model.GenCreateTableInput{
		SchemaName: "shared", TableName: "too_many_fields", Columns: columns,
	}); gerror.Code(err).Code() != consts.CodeParamInvalid {
		t.Fatalf("column-count bound must return a coded parameter error, got %v", err)
	}

	if _, _, _, err := normalizeGenCreateTableInput(model.GenCreateTableInput{
		SchemaName: "shared",
		TableName:  "two_primary_keys",
		Columns: []model.GenCreateTableColumn{
			{Name: "id", SqlType: "bigint", IsPrimary: true},
			{Name: "other_id", SqlType: "bigint", IsPrimary: true},
			{Name: "tenant_id", SqlType: "varchar(32)"},
		},
	}); gerror.Code(err).Code() != consts.CodeParamInvalid {
		t.Fatalf("multiple primary keys must return a coded parameter error, got %v", err)
	}

	if validateGenIdentifier(strings.Repeat("a", 64)) {
		t.Fatal("PostgreSQL identifiers longer than 63 bytes must be rejected before truncation")
	}
}
