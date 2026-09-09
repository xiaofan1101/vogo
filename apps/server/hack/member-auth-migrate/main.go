// Member authentication is migrated explicitly, never during a production request.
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
	schema := flag.String("schema", "", "one shared or tenant_* schema")
	apply := flag.Bool("apply", false, "apply additive platform and member authentication DDL; default is read-only")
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
			row, err := tx.GetOne("SELECT current_database() AS database, to_regclass(?||'.tenant_member') IS NOT NULL AS member_ready, to_regclass(?||'.tenant_member_oauth_flow') IS NOT NULL AS auth_ready, (SELECT count(*)=3 FROM information_schema.columns WHERE table_schema=? AND table_name='tenant_member_sms_config' AND column_name IN ('code_expire_minutes','max_attempts','resend_interval_seconds')) AS sms_rules_ready", *schema, *schema, *schema)
			if err != nil {
				return err
			}
			g.Log().Info(ctx, "Member authentication migration target", row.Map())
			return nil
		}
		exists, err := tx.GetValue("SELECT to_regclass(?||'.tenant_member') IS NOT NULL", *schema)
		if err != nil {
			return err
		}
		if !exists.Bool() {
			return fmt.Errorf("target member schema has not been initialized")
		}
		if _, err = tx.ExecContext(ctx, "SET LOCAL lock_timeout='5s'"); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "SET LOCAL statement_timeout='120s'"); err != nil {
			return err
		}
		for _, name := range []string{"20260908_member_auth_public.sql", "20260908_member_auth.sql", "20260909_member_sms_rules.sql"} {
			raw, err := os.ReadFile("manifest/sql/migrations/" + name)
			if err != nil {
				return err
			}
			sql := strings.ReplaceAll(string(raw), "__SCHEMA_NAME__", *schema)
			sql = strings.ReplaceAll(sql, "__SCHEMA__", `"`+*schema+`"`)
			if _, err = tx.ExecContext(ctx, sql); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		g.Log().Error(ctx, "Member authentication migration failed", safelog.DiagnosticError(err))
		os.Exit(1)
	}
	if *apply {
		g.Log().Info(ctx, "Member authentication additive migration applied", *schema)
	}
}
