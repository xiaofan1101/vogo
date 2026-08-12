package integration

import (
	"database/sql"
	"os"
	"strings"
	"testing"
)

func TestMain(m *testing.M) {
	code := m.Run()
	if strings.TrimSpace(os.Getenv(integrationDsnEnv)) != "" && os.Getenv(integrationResetEnv) == "1" {
		if db, err := sql.Open("postgres", os.Getenv(integrationDsnEnv)); err == nil {
			_, _ = db.Exec("DROP OWNED BY " + integrationAppRole)
			_, _ = db.Exec("DROP ROLE IF EXISTS " + integrationAppRole)
			_ = db.Close()
		}
	}
	os.Exit(code)
}
