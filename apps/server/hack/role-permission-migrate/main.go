// Explicit maintenance command; never invoked in the request/startup path.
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
)

func main() {
	schema := flag.String("schema", "shared", "existing tenant schema")
	group := flag.String("group", "admin", "configured maintenance database group")
	flag.Parse()
	ctx := context.Background()
	if !regexp.MustCompile(`^(shared|tenant_[a-z0-9_]+)$`).MatchString(*schema) {
		g.Log().Error(ctx, "invalid tenant schema")
		os.Exit(1)
	}
	content, err := os.ReadFile("manifest/sql/migrations/20260907_role_api_permissions.sql")
	if err != nil {
		g.Log().Error(ctx, "cannot read role permission migration")
		os.Exit(1)
	}
	query := strings.ReplaceAll(string(content), "__SCHEMA__", `"`+*schema+`"`)
	err = g.DB(*group).Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if _, err := tx.ExecContext(ctx, "SET LOCAL lock_timeout = '5s'"); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, query)
		return err
	})
	if err != nil {
		g.Log().Error(ctx, "role permission migration failed; transaction rolled back")
		os.Exit(1)
	}
	g.Log().Info(ctx, "role permission migration applied", *schema)
}
