package service

import (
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

func TestBuildCreateTableSQLReturnsCodedClientErrors(t *testing.T) {
	for _, input := range []model.GenCreateTableInput{
		{SchemaName: "bad-schema", TableName: "demo", Columns: []model.GenCreateTableColumn{{Name: "id", SqlType: "bigint"}}},
		{SchemaName: "shared", TableName: "demo"},
	} {
		_, err := buildCreateTableSQL(input)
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

func TestBuildCreateTableSQLQuotesIdentifiersAndComments(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		stmts, err := buildCreateTableSQL(model.GenCreateTableInput{
			SchemaName:   "shared",
			TableName:    "demo_order",
			TableComment: "订单'测试",
			Columns: []model.GenCreateTableColumn{
				{Name: "id", SqlType: "bigserial", Comment: "主键", IsPrimary: true},
				{Name: "name", SqlType: "varchar(64)", Comment: "名称", Nullable: false, DefaultValue: "'new'"},
				{Name: "created_at", SqlType: "timestamp", Comment: "创建时间", Nullable: false, DefaultValue: "now()"},
			},
		})

		t.AssertNil(err)
		t.AssertGT(len(stmts), 1)
		createTableSQL := stmts[1]
		t.Assert(strings.Contains(createTableSQL, `CREATE TABLE "shared"."demo_order"`), true)
		t.Assert(strings.Contains(createTableSQL, `"id" bigserial PRIMARY KEY`), true)
		t.Assert(strings.Contains(createTableSQL, `"name" varchar(64) NOT NULL DEFAULT 'new'`), true)
		t.Assert(strings.Contains(createTableSQL, `"created_at" timestamp NOT NULL DEFAULT now()`), true)
		t.Assert(strings.Contains(strings.Join(stmts, "\n"), `COMMENT ON TABLE "shared"."demo_order" IS '订单''测试'`), true)
	})
}

func TestBuildCreateTableSQLCreatesSchemaIfMissing(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		stmts, err := buildCreateTableSQL(model.GenCreateTableInput{
			SchemaName: "custom_schema",
			TableName:  "demo_order",
			Columns: []model.GenCreateTableColumn{
				{Name: "id", SqlType: "bigserial", IsPrimary: true},
			},
		})

		t.AssertNil(err)
		t.AssertGT(len(stmts), 1)
		t.Assert(stmts[0], `CREATE SCHEMA IF NOT EXISTS "custom_schema"`)
		t.Assert(strings.Contains(stmts[1], `CREATE TABLE "custom_schema"."demo_order"`), true)
	})
}
