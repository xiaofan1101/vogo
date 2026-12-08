package attachment

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	systemconfig "vogo/internal/service/system/config"
	"vogo/internal/testutil/bizfixture"
)

func TestRuntimeConfigUsesTenantValuesOrDefaultPostgres(t *testing.T) {
	bizfixture.UseRetiredFileConfig(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		value, err := systemconfig.Config().RuntimeStringForTenantStrict(ctx, consts.DefaultTenantId, "missing.current.config", "local")
		if err != nil {
			return err
		}
		if value != "local" {
			return fmt.Errorf("missing runtime value read a retired file key")
		}
		value, err = attachmentConfigStringTx(ctx, tx, consts.DefaultTenantId, "missing.current.config", "local")
		if err != nil {
			return err
		}
		if value != "local" {
			return fmt.Errorf("attachment runtime value read a retired file key")
		}
		return nil
	})
}
