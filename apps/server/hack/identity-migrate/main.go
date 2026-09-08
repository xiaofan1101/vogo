// Explicit, additive schema maintenance. The server does not migrate a live database at startup.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"regexp"
	"strings"

	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"vogo/internal/security/safelog"
)

func main() {
	schema := flag.String("schema", "", "one reviewed shared or tenant_* schema")
	apply := flag.Bool("apply", false, "apply the additive enterprise identity migration; default is read-only")
	flag.Parse()
	ctx := context.Background()
	if !regexp.MustCompile(`^(shared|tenant_[a-z0-9_]+)$`).MatchString(*schema) {
		g.Log().Error(ctx, "specify one valid -schema")
		os.Exit(1)
	}
	err := g.DB("admin").Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if !*apply {
			if _, err := tx.ExecContext(ctx, "SET TRANSACTION READ ONLY"); err != nil {
				return err
			}
			row, err := tx.GetOne("SELECT current_database() AS database, to_regnamespace(?) IS NOT NULL AS schema_exists, to_regclass(?||'.admin_identity_source') IS NOT NULL AS identity_ready", *schema, *schema)
			if err != nil {
				return err
			}
			g.Log().Info(ctx, "Identity migration target (read only)", row.Map())
			return nil
		}
		exists, err := tx.GetValue("SELECT to_regclass(?||'.admin_user') IS NOT NULL AND to_regclass(?||'.admin_dept') IS NOT NULL", *schema, *schema)
		if err != nil {
			return err
		}
		if !exists.Bool() {
			return fmt.Errorf("target schema has not been initialized")
		}
		data, err := os.ReadFile("manifest/sql/migrations/20260908_enterprise_identity.sql")
		if err != nil {
			return err
		}
		sql := strings.ReplaceAll(string(data), "__SCHEMA_NAME__", *schema)
		sql = strings.ReplaceAll(sql, "__SCHEMA__", `"`+*schema+`"`)
		if _, err = tx.ExecContext(ctx, "SET LOCAL lock_timeout='5s'"); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "SET LOCAL statement_timeout='120s'"); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, sql)
		return err
	})
	if err != nil {
		g.Log().Error(ctx, "Identity migration failed", safelog.DiagnosticError(err))
		os.Exit(1)
	}
	if *apply {
		g.Log().Info(ctx, "Identity migration applied", *schema)
	}
}
