package config

import (
	"context"
	"testing"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/model"
	"vogo/utility"
)

// 请求体上限读平台的系统参数：上传接口跟随上传大小上限并留出表单余量；平台保存后立即生效。
func TestRequestBodyLimitsFollowPlatformSettingsPostgres(t *testing.T) {
	platformCtx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: utility.GenID()})
	t.Cleanup(func() {
		if err := Config().SaveSettings(platformCtx, model.ConfigSaveInput{Values: map[string]string{RequestMaxBodyMbKey: "8"}}); err != nil {
			t.Errorf("restore the request size limit: %v", err)
		}
	})
	refreshBodyLimits()
	limits := Config().RequestBodyLimits(context.Background())
	if limits.RequestBytes != 8<<20 || limits.UploadBytes != 100<<20+multipartOverheadBytes {
		t.Fatalf("limits = %+v, want 8 MB for requests and the 100 MB upload limit plus overhead", limits)
	}
	if err := Config().SaveSettings(platformCtx, model.ConfigSaveInput{Values: map[string]string{RequestMaxBodyMbKey: "16"}}); err != nil {
		t.Fatal(err)
	}
	if got := Config().RequestBodyLimits(context.Background()).RequestBytes; got != 16<<20 {
		t.Fatalf("a saved request size limit must take effect at once, got %d", got)
	}
}
