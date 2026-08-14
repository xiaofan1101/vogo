package service

import (
	"fmt"
	"os"
	"testing"

	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"

	"vogo/internal/testutil/pgtest"
)

func TestMain(m *testing.M) {
	restore, err := pgtest.ConfigureGoFrameDefaultFromEnv()
	if err != nil {
		fmt.Fprintf(os.Stderr, "configure PostgreSQL integration database: %v\n", err)
		os.Exit(1)
	}
	code := m.Run()
	if err = restore(); err != nil {
		fmt.Fprintf(os.Stderr, "restore PostgreSQL integration database configuration: %v\n", err)
		code = 1
	}
	os.Exit(code)
}
