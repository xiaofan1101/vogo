package tenant

import (
	"testing"

	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"

	"vogo/internal/testutil/pgtest"
)

func TestMain(m *testing.M) { pgtest.Main(m) }
