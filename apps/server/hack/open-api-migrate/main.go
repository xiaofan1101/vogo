// Explicit maintenance command; never invoked in the request/startup path.
package main

import (
	"context"
	"flag"
	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"os"
	"regexp"
	"slices"
	"strings"
	"vogo/internal/security/safelog"
)

func main() {
	schema := flag.String("schema", "shared", "existing tenant schema")
	group := flag.String("group", "admin", "configured maintenance database group")
	all := flag.Bool("all", false, "migrate shared and all existing isolated tenant schemas")
	check := flag.Bool("check", false, "inspect the database and tenant table readiness without changing data")
	flag.Parse()
	ctx := context.Background()
	if *check {
		err := g.DB(*group).Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
			if _, err := tx.ExecContext(ctx, "SET TRANSACTION READ ONLY"); err != nil {
				return err
			}
			server, err := tx.GetAll("SELECT current_database() AS database, inet_server_addr() AS address, inet_server_port() AS port")
			if err != nil {
				return err
			}
			g.Log().Info(ctx, "API migration target (read only)", server.List())
			rows, err := tx.GetAll(`SELECT s.schema_name,
				to_regclass(quote_ident(s.schema_name) || '.open_api_group') IS NOT NULL AS groups_ready,
				to_regclass(quote_ident(s.schema_name) || '.open_api_registration') IS NOT NULL AS apis_ready,
				to_regclass(quote_ident(s.schema_name) || '.open_api_token') IS NOT NULL AS tokens_ready
				FROM (SELECT 'shared' AS schema_name UNION SELECT schema_name FROM public.tenant
				WHERE schema_mode = 'isolated' AND deleted_at IS NULL) s ORDER BY s.schema_name`)
			if err != nil {
				return err
			}
			g.Log().Info(ctx, "API tenant schema readiness (read only)", rows.List())
			return nil
		})
		if err != nil {
			g.Log().Error(ctx, "cannot inspect API migration readiness", safelog.DiagnosticError(err))
			os.Exit(1)
		}
		return
	}
	schemas := []string{*schema}
	if *all {
		values, err := g.DB(*group).Model("public.tenant").Ctx(ctx).Fields("DISTINCT schema_name").Where("schema_mode", "isolated").WhereNull("deleted_at").Array()
		if err != nil {
			g.Log().Error(ctx, "cannot inspect tenant schemas", safelog.DiagnosticError(err))
			os.Exit(1)
		}
		schemas = []string{"shared"}
		for _, v := range values {
			schemas = append(schemas, v.String())
		}
		slices.Sort(schemas)
		schemas = slices.Compact(schemas)
	}
	content, err := os.ReadFile("manifest/sql/migrations/20260908_open_api_management.sql")
	if err != nil {
		g.Log().Error(ctx, "cannot read API migration")
		os.Exit(1)
	}
	for _, target := range schemas {
		if !regexp.MustCompile(`^(shared|tenant_[a-z0-9_]+)$`).MatchString(target) {
			g.Log().Error(ctx, "invalid tenant schema")
			os.Exit(1)
		}
		query := string(content)
		// Menu definitions live in the platform template. Existing tenants receive
		// menus through the existing package/role grant flow, never automatic grants.
		if target != "shared" {
			if index := strings.Index(query, "INSERT INTO __SCHEMA__.admin_menu"); index >= 0 {
				query = query[:index]
			}
		}
		query = strings.ReplaceAll(query, "__SCHEMA__", `"`+target+`"`)
		err = g.DB(*group).Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
			if _, err := tx.ExecContext(ctx, "SET LOCAL lock_timeout = '5s'"); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, query)
			return err
		})
		if err != nil {
			g.Log().Error(ctx, "API migration rolled back", target, safelog.DiagnosticError(err))
			os.Exit(1)
		}
		g.Log().Info(ctx, "API management migration applied", target)
	}
}
