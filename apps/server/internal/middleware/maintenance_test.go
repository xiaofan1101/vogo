package middleware

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	systemconfig "vogo/internal/service/system/config"
)

// 管理员没有填写维护提示时返回按请求语言翻译的默认提示（带编码）；填写的提示是数据，原样返回。
func TestMaintenanceErrorShowsTheDefaultMessageInTheRequestLanguage(t *testing.T) {
	english := bizctx.WithValues(context.Background(), bizctx.Values{Language: string(i18n.EnUS)})

	err := maintenanceError(systemconfig.Maintenance{Enabled: true})
	reason, message, ok := inputerror.ClientText(english, err)
	if !ok || gerror.Code(err).Code() != consts.CodeNoPermission || reason != systemconfig.DefaultMaintenanceMessageKey ||
		message != "The system is under maintenance. Please try again later." {
		t.Fatalf("default maintenance error = %q %q %v", reason, message, ok)
	}

	err = maintenanceError(systemconfig.Maintenance{Enabled: true, Message: "平台升级中"})
	if _, message, ok := inputerror.ClientText(english, err); !ok || gerror.Code(err).Code() != consts.CodeNoPermission || message != "平台升级中" {
		t.Fatalf("an administrator's message must be returned as written, got %q %v", message, ok)
	}
}
