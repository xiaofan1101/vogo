package tenant

import (
	"context"
	"testing"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/model"
	tenantrenewal "vogo/internal/service/tenant/renewal"
	tenantvalidation "vogo/internal/tenancy/validation"
)

func TestTenantUserFacingValidationErrorsKeepBusinessCode(t *testing.T) {
	tests := []struct {
		name string
		err  func() error
	}{
		{name: "invalid tenant id", err: func() error { return tenantvalidation.ValidateTenantId("bad-tenant") }},
		{name: "delete default tenant", err: func() error {
			return Tenant().Delete(context.Background(), []string{"default"})
		}},
		{name: "change default tenant status", err: func() error {
			return Tenant().SetStatus(context.Background(), "default", consts.TenantStatusEnabled)
		}},
		{name: "renew default tenant", err: func() error {
			_, err := Tenant().Renew(context.Background(), &model.TenantRenewInput{Id: "default", Months: 1})
			return err
		}},
		{name: "invalid renew months", err: func() error {
			_, err := tenantrenewal.CalculateRenewExpireAt("", 0, time.Now())
			return err
		}},
		{name: "invalid tenant expiry", err: func() error {
			_, err := Tenant().Edit(context.Background(), &model.TenantEditInput{ExpireAt: "not-a-time"})
			return err
		}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := test.err()
			if code := gerror.Code(err).Code(); code != consts.CodeParamInvalid {
				t.Fatalf("error code = %d, want %d; err=%v", code, consts.CodeParamInvalid, err)
			}
		})
	}
}
