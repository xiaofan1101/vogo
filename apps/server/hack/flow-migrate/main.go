// Explicit maintenance command for one reviewed schema. Never run at startup.
package main

import (
	"context"
	"flag"
	"os"
	"regexp"
	"strings"

	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/security/safelog"
)

func main() {
	schema := flag.String("schema", "", "reviewed existing schema")
	check := flag.Bool("check", false, "read-only database and schema readiness check")
	flag.Parse()
	if !regexp.MustCompile(`^(shared|tenant_[a-z0-9_]+)$`).MatchString(*schema) {
		g.Log().Error(context.Background(), "specify one valid -schema")
		os.Exit(1)
	}
	ctx := context.Background()
	err := g.DB("admin").Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if *check {
			if _, err := tx.ExecContext(ctx, "SET TRANSACTION READ ONLY"); err != nil {
				return err
			}
			row, err := tx.GetOne("SELECT current_database() AS database, inet_server_addr() AS address, to_regnamespace(?) IS NOT NULL AS schema_exists, to_regclass(?||'.flow_definition') IS NOT NULL AS definitions_ready, to_regclass(?||'.flow_instance') IS NOT NULL AS instances_ready", *schema, *schema, *schema)
			if err != nil {
				return err
			}
			g.Log().Info(ctx, "Flow center target (read only)", row.Map())
			return nil
		}
		data, err := os.ReadFile("manifest/sql/migrations/20260908_flow_center.sql")
		if err != nil {
			return err
		}
		sql := string(data)
		if *schema != "shared" {
			if i := strings.Index(sql, "INSERT INTO __SCHEMA__.admin_menu"); i >= 0 {
				sql = sql[:i]
			}
		}
		sql = strings.ReplaceAll(sql, "__SCHEMA_NAME__", *schema)
		sql = strings.ReplaceAll(sql, "__SCHEMA__", `"`+*schema+`"`)
		if _, err = tx.ExecContext(ctx, "SET LOCAL lock_timeout='5s'"); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, sql)
		return err
	})
	if err != nil {
		g.Log().Error(ctx, "Flow center migration failed", safelog.DiagnosticError(err))
		os.Exit(1)
	}
	if !*check {
		g.Log().Info(ctx, "Flow center migration applied", *schema)
	}
}
