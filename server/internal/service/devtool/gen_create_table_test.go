package devtool

import (
	"strings"
	"testing"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/test/gtest"

	"vogo/internal/consts"
	"vogo/internal/model"
)

func TestNormalizeGenCreateTableInputReturnsCodedClientErrors(t *testing.T) {
	for _, input := range []model.GenCreateTableInput{
		{TableName: "bad-table", Columns: []model.GenCreateTableColumn{{Name: "id", SqlType: "bigint"}}},
		{TableName: "demo"},
	} {
		_, _, err := normalizeGenCreateTableInput(input)
		if gerror.Code(err).Code() != consts.CodeParamInvalid {
			t.Fatalf("expected coded parameter error, got %v", err)
		}
	}
}

func TestCreateTableRejectsCollidingGeneratedFieldNames(t *testing.T) {
	in := visualTableInput("demo_title")
	in.Columns[2].Name, in.Columns[3].Name = "title2", "title_2"
	if _, _, err := normalizeGenCreateTableInput(in); err == nil {
		t.Fatal("both title columns would become Title2")
	}
	in.Columns[2].Name = "title_3"
	if _, _, err := normalizeGenCreateTableInput(in); err != nil {
		t.Fatalf("distinct generated fields rejected: %v", err)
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
		in := visualTableInput("demo_order")
		in.Columns[2].DefaultValue = "'new'"
		tableName, columns, err := normalizeGenCreateTableInput(in)
		t.AssertNil(err)
		t.Assert(tableName, "demo_order")
		t.Assert(len(columns), len(in.Columns))
		t.Assert(columns[0].SqlType, "bigint")
		t.Assert(columns[1].Name, "tenant_id")
		t.Assert(columns[2].DefaultValue, "'new'")
		t.Assert(columns[9].DefaultValue, "now()")
	})
}

func TestVisualTableCreationRequiresPlatformTenantAndDedicatedDDLConnection(t *testing.T) {
	if err := validateGenCreateTableAccess("tenant_a"); gerror.Code(err).Code() != consts.CodeNoPermission {
		t.Fatalf("tenant administrator must not receive DDL capability, got %v", err)
	}
	if err := validateGenCreateTableAccess(consts.DefaultTenantId); err != nil {
		t.Fatalf("platform tenant was rejected: %v", err)
	}
}

func TestNormalizeGenCreateTableInputRequiresTenantColumn(t *testing.T) {
	for _, name := range []string{"missing", "nullable", "client default", "marked primary"} {
		in := visualTableInput("demo_order")
		switch name {
		case "missing":
			in.Columns = append(in.Columns[:1], in.Columns[2:]...)
		case "nullable":
			in.Columns[1].Nullable = true
		case "client default":
			in.Columns[1].DefaultValue = "'default'"
		case "marked primary":
			in.Columns[1].IsPrimary = true
		}
		if _, _, err := normalizeGenCreateTableInput(in); gerror.Code(err).Code() != consts.CodeParamInvalid {
			t.Errorf("%s tenant: %v", name, err)
		}
	}
}

func TestNormalizeGenCreateTableInputBoundsDDLComplexity(t *testing.T) {
	columns := make([]model.GenCreateTableColumn, 0, maxGenVisualTableColumns+1)
	columns = append(columns, model.GenCreateTableColumn{Name: "tenant_id", SqlType: "varchar(32)"})
	for index := 1; index <= maxGenVisualTableColumns; index++ {
		columns = append(columns, model.GenCreateTableColumn{Name: "field_" + strings.Repeat("x", index%10) + string(rune('A'+index%26)), SqlType: "text"})
	}
	if _, _, err := normalizeGenCreateTableInput(model.GenCreateTableInput{
		TableName: "too_many_fields", Columns: columns,
	}); gerror.Code(err).Code() != consts.CodeParamInvalid {
		t.Fatalf("column-count bound must return a coded parameter error, got %v", err)
	}

	if _, _, err := normalizeGenCreateTableInput(model.GenCreateTableInput{
		TableName: "two_primary_keys",
		Columns: []model.GenCreateTableColumn{
			{Name: "id", SqlType: "bigint", IsPrimary: true},
			{Name: "other_id", SqlType: "bigint", IsPrimary: true},
			{Name: "tenant_id", SqlType: "varchar(32)"},
		},
	}); gerror.Code(err).Code() != consts.CodeParamInvalid {
		t.Fatalf("multiple primary keys must return a coded parameter error, got %v", err)
	}

	in := visualTableInput("demo_order")
	in.Columns[2].Name = strings.Repeat("a", 64)
	if _, _, err := normalizeGenCreateTableInput(in); genParamErrorKey(err) != "devtool.column_name_not_lowercase" {
		t.Fatalf("PostgreSQL identifiers longer than 63 bytes must be rejected before truncation: %v", err)
	}
}
