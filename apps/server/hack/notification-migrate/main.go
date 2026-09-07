// Explicit maintenance command for one reviewed schema. Never run at startup.
package main

import (
	"context"
	"flag"
	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"os"
	"regexp"
	"strings"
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
			row, err := tx.GetOne("SELECT current_database() AS database, inet_server_addr() AS address, to_regnamespace(?) IS NOT NULL AS schema_exists, to_regclass(?||'.notification_channel') IS NOT NULL AS channels_ready, to_regclass(?||'.notification_delivery') IS NOT NULL AS deliveries_ready", *schema, *schema, *schema)
			if err != nil {
				return err
			}
			g.Log().Info(ctx, "Notification target (read only)", row.Map())
			if row["channels_ready"].Bool() && row["deliveries_ready"].Bool() {
				// schema has passed the strict identifier allowlist above.
				counts, err := tx.GetOne(`SELECT (SELECT count(*) FROM "` + *schema + `".notification_channel WHERE status=1) AS enabled_channels, (SELECT count(*) FROM "` + *schema + `".notification_delivery WHERE status IN ('queued','sending')) AS pending_deliveries`)
				if err != nil {
					return err
				}
				g.Log().Info(ctx, "Notification queue readiness (read only)", counts.Map())
			}
			return nil
		}
		data, err := os.ReadFile("manifest/sql/migrations/20260908_notification_center.sql")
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
		g.Log().Error(ctx, "Notification migration failed", safelog.DiagnosticError(err))
		os.Exit(1)
	}
	if !*check {
		g.Log().Info(ctx, "Notification migration applied", *schema)
	}
}
