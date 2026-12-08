package pgmodel

import (
	"context"
	"regexp"
	"strings"

	"github.com/gogf/gf/contrib/drivers/pgsql/v2"
	"github.com/gogf/gf/v2/database/gdb"
)

// GoFrame 2.10 quotes qualified tables before converting UPDATE values, then
// DriverWrapperDB.TableFields trims the outer quotes only. PostgreSQL receives
// schema"."table as a regclass and aborts the transaction. Restore the identifier
// quotes at this single driver boundary; actual SQL stays schema-qualified and
// continues to use the original transaction/connection.
type postgresMetadataDriver struct{ *pgsql.Driver }

func init() {
	if err := gdb.Register("pgsql", &postgresMetadataDriver{Driver: &pgsql.Driver{}}); err != nil {
		panic(err)
	}
}

func (d *postgresMetadataDriver) New(core *gdb.Core, _ *gdb.ConfigNode) (gdb.DB, error) {
	return &postgresMetadataDriver{Driver: &pgsql.Driver{Core: core}}, nil
}

var postgresMetadataIdentifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func normalizePostgresMetadataTable(table string) string {
	parts := strings.Split(table, `"."`)
	if len(parts) == 2 && postgresMetadataIdentifier.MatchString(parts[0]) && postgresMetadataIdentifier.MatchString(parts[1]) {
		return `"` + table + `"`
	}
	return table
}

func (d *postgresMetadataDriver) TableFields(ctx context.Context, table string, schema ...string) (map[string]*gdb.TableField, error) {
	return d.Driver.TableFields(ctx, normalizePostgresMetadataTable(table), schema...)
}
