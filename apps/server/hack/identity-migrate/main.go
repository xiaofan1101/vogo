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
	providers := flag.Bool("providers", false, "extend an existing identity installation with enterprise providers")
	federation := flag.Bool("federation", false, "add generic OAuth 2.0, OIDC 1.0 and SAML 2.0 support")
	flag.Parse()
	if *providers && *federation {
		g.Log().Error(context.Background(), "choose only one migration")
		os.Exit(1)
	}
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
		filename := "manifest/sql/migrations/20260908_enterprise_identity.sql"
		if *providers {
			filename = "manifest/sql/migrations/20260909_enterprise_identity_providers.sql"
		}
		if *federation {
			filename = "manifest/sql/migrations/20260909_generic_federation.sql"
		}
		data, err := os.ReadFile(filename)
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
