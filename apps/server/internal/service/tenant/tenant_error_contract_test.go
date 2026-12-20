package tenant

import (
	"context"
	"testing"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/library/operlog"
	tenantvalidation "vogo/internal/library/tenancy/validation"
	"vogo/internal/model"
	tenantrenewal "vogo/internal/service/tenant/renewal"
)

func TestTenantUserFacingValidationErrorsKeepBusinessCode(t *testing.T) {
	// 与真实请求一样经过操作日志中间件，校验错误才会原样返回。
	request, _ := operlog.WithRecorder(context.Background(), 0)
	tests := []struct {
		name string
		err  func() error
	}{
		{name: "invalid tenant id", err: func() error { return tenantvalidation.ValidateTenantId("bad-tenant") }},
		{name: "delete default tenant", err: func() error {
			return Default().Delete(request, []string{"default"})
		}},
		{name: "change default tenant status", err: func() error {
			return Default().SetStatus(request, "default", consts.TenantStatusEnabled)
		}},
		{name: "renew default tenant", err: func() error {
			_, err := Default().Renew(request, &model.TenantRenewInput{Id: "default", ExpireAt: time.Now().AddDate(0, 1, 0).Format(time.RFC3339)})
			return err
		}},
		{name: "invalid renew months", err: func() error {
			_, err := tenantrenewal.CalculateRenewExpireAt("", 0, time.Now())
			return err
		}},
		{name: "invalid tenant expiry", err: func() error {
			_, err := Default().Create(request, &model.TenantCreateInput{ExpireAt: "not-a-time"})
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
