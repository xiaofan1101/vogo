package pgtest

import (
	"os"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/test/pgtest/pgdsn"
)

func TestActualTargetMustMatchBeforeChangesPostgres(t *testing.T) {
	RequireDB(t)
	target, err := parsePostgresURL(os.Getenv(PostgresDSNEnv))
	if err != nil {
		t.Fatal(err)
	}
	db, err := g.DB().Master()
	if err != nil {
		t.Fatal(err)
	}
	if err = pgdsn.Check(t.Context(), db, target.Name, target.User, false); err != nil {
		t.Fatal(err)
	}
	if pgdsn.Check(t.Context(), db, target.Name+"_other", target.User, false) == nil ||
		pgdsn.Check(t.Context(), db, target.Name, target.User+"_other", false) == nil {
		t.Fatal("accepted an unexpected database or login")
	}
}
