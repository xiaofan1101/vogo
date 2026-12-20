package user

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"

	userv1 "vogo/api/admin/system/user/v1"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/envelope"
	"vogo/internal/model/do"
	"vogo/internal/service/system/credential"
	"vogo/internal/test/bizfixture"
)

func TestExternalUserMfaResetRequiresOperatorCodePostgres(t *testing.T) {
	envelope.UseProbeKeyForTest(t)
	bizfixture.WithMfaOperator(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		const tenant = consts.DefaultTenantId
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.User, TenantId: tenant}).Data(do.AdminUser{IdentitySourceId: 42, LocalLoginEnabled: false}).Update(); err != nil {
			return err
		}
		if _, err := bizfixture.EnableOperatorMfa(ctx, tx, tenant, f.User); err != nil {
			return err
		}
		req := &userv1.MfaResetReq{Id: f.User}
		if _, err := NewV1().MfaReset(ctx, req); gerror.Code(err).Code() != consts.CodeStepUpRequired {
			return fmt.Errorf("missing challenge: %v", err)
		}
		req.OperatorCode = f.OperatorCode
		if _, err := NewV1().MfaReset(ctx, req); err != nil {
			return err
		}
		state, err := credential.LoadAccountMfaStateTx(ctx, tx, tenant, f.User)
		if err != nil {
			return err
		}
		if state.Enabled() {
			return fmt.Errorf("external user's authenticator was not reset")
		}
		return nil
	})
}
