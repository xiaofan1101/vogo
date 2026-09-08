// Explicit maintenance command for one reviewed schema. Never run at startup.
package main

import (
	"context"
	"flag"
	"fmt"
	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"os"
	"regexp"
	"strings"
	"vogo/internal/security/safelog"
	"vogo/internal/service"
)

func main() {
	schema := flag.String("schema", "", "reviewed existing schema")
	expand := flag.Bool("expand", false, "apply reviewed eight-channel and template expansion")
	consolidate := flag.Bool("consolidate", false, "merge legacy notice/SMS menus and grants for one tenant; reuse existing channel configuration")
	tenant := flag.String("tenant", "default", "reviewed tenant for -consolidate")
	check := flag.Bool("check", false, "read-only database and schema readiness check")
	flag.Parse()
	if !regexp.MustCompile(`^(shared|tenant_[a-z0-9_]+)$`).MatchString(*schema) {
		g.Log().Error(context.Background(), "specify one valid -schema")
		os.Exit(1)
	}
	ctx := context.Background()
	err := g.DB("admin").Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if *consolidate {
			if *expand || *check {
				return fmt.Errorf("-consolidate cannot be combined with -expand or -check")
			}
			row, err := tx.GetOne("SELECT schema_mode,schema_name FROM public.tenant WHERE id=? AND deleted_at IS NULL", *tenant)
			if err != nil {
				return err
			}
			if row.IsEmpty() {
				return fmt.Errorf("tenant does not exist")
			}
			expected := "shared"
			if row["schema_mode"].String() == "isolated" {
				expected = row["schema_name"].String()
			}
			if expected != *schema {
				return fmt.Errorf("tenant/schema mismatch")
			}
			if _, err = tx.ExecContext(ctx, "SET LOCAL lock_timeout='5s'"); err != nil {
				return err
			}
			if _, err = tx.ExecContext(ctx, "SELECT set_config('app.tenant_id', $1, true)", *tenant); err != nil {
				return err
			}
			if _, err = tx.ExecContext(ctx, `SET LOCAL search_path TO "`+*schema+`",public`); err != nil {
				return err
			}
			return service.ConsolidateNotificationMenusTx(ctx, tx, *tenant)
		}
		if *check {
			if _, err := tx.ExecContext(ctx, "SET TRANSACTION READ ONLY"); err != nil {
				return err
			}
			row, err := tx.GetOne("SELECT current_database() AS database, inet_server_addr() AS address, to_regnamespace(?) IS NOT NULL AS schema_exists, to_regclass(?||'.notification_channel') IS NOT NULL AS channels_ready, to_regclass(?||'.notification_delivery') IS NOT NULL AS deliveries_ready, to_regclass(?||'.notification_message_template') IS NOT NULL AS templates_ready", *schema, *schema, *schema, *schema)
			if err != nil {
				return err
			}
			g.Log().Info(ctx, "Notification target (read only)", row.Map())
			tenants, err := tx.GetAll("SELECT id,schema_mode,schema_name FROM public.tenant WHERE deleted_at IS NULL AND (CASE WHEN schema_mode='isolated' THEN schema_name ELSE 'shared' END)=? ORDER BY id", *schema)
			if err != nil {
				return err
			}
			g.Log().Info(ctx, "Tenants requiring individual consolidation (read only)", tenants.List())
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
		file := "manifest/sql/migrations/20260908_notification_center.sql"
		if *expand {
			file = "manifest/sql/migrations/20260908_notification_channels_expand.sql"
		}
		data, err := os.ReadFile(file)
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
