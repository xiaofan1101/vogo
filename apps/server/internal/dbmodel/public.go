package dbmodel

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
)

const (
	publicSchema = "public"
	sharedSchema = "shared"
)

type tableProvider interface {
	Table() string
}

type daoProvider interface {
	tableProvider
	DB() gdb.DB
}

// Public creates a safe model for a generated DAO table in PostgreSQL's public schema.
func Public(ctx context.Context, source daoProvider) *gdb.Model {
	return schemaModel(ctx, source, publicSchema)
}

// PublicTX creates a transaction-bound model for a generated DAO table in PostgreSQL's public schema.
func PublicTX(ctx context.Context, tx gdb.TX, source tableProvider) *gdb.Model {
	return tx.Model("?", gdb.Raw(schemaTable(publicSchema, source))).Ctx(ctx)
}

// Shared creates a safe model for a generated DAO table in PostgreSQL's shared schema.
func Shared(ctx context.Context, source daoProvider) *gdb.Model {
	return schemaModel(ctx, source, sharedSchema)
}

func schemaModel(ctx context.Context, source daoProvider, schema string) *gdb.Model {
	return source.DB().Model("?", gdb.Raw(schemaTable(schema, source))).Safe().Ctx(ctx)
}

func schemaTable(schema string, source tableProvider) string {
	return schema + "." + source.Table()
}
