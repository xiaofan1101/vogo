package main

import (
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	"github.com/gogf/gf/v2/frame/g"
)

func main() {
	node := g.DB().GetConfig()
	dsn := url.URL{Scheme: "postgres", Host: node.Host + ":" + node.Port, Path: "/" + node.Name, User: url.UserPassword(node.User, node.Pass)}
	if node.Host == "" {
		os.Exit(2)
	}
	extra := node.Extra
	if strings.TrimSpace(extra) == "" {
		extra = "sslmode=disable"
	}
	dsn.RawQuery = extra
	args := []string{"test", "./internal/service/system/...", "-run", "TestRoleWorkspace|TestOpenAPIRoleRevocation|TestFieldWritePreserves|TestFieldExportRevocation", "-count=1", "-v"}
	if len(os.Args) > 1 {
		args = os.Args[1:]
	}
	cmd := exec.Command(filepath.Join(runtime.GOROOT(), "bin", "go"), args...)
	cmd.Env = append(os.Environ(), "VOGO_RUN_DB_TESTS=1", "VOGO_PG_INTEGRATION_DSN="+dsn.String())
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		os.Exit(1)
	}
}
