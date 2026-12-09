package renewal

import (
	"testing"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/library/inputerror"
)

func TestParseTenantTimeAcceptsOnlyRFC3339(t *testing.T) {
	want := time.Date(2026, 8, 30, 0, 30, 0, 0, time.UTC)
	for _, value := range []string{"2026-08-30T08:30:00+08:00", "2026-08-30T00:30:00Z", " 2026-08-30T00:30:00Z "} {
		parsed, err := ParseTenantTime(value)
		if err != nil || !parsed.Equal(want) {
			t.Errorf("ParseTenantTime(%q) = %v, %v; want %v", value, parsed, err, want)
		}
	}
	if parsed, err := ParseTenantTime(""); err != nil || !parsed.IsZero() {
		t.Errorf("empty value must mean no expiry, got %v, %v", parsed, err)
	}

	// 不带时区的时间无法确定是哪个时刻：浏览器、服务器、数据库各按自己的时区理解，一律拒绝。
	for _, value := range []string{"2026-08-30 08:30:00", "2026-08-30", "2026-08-30 08:30:00+08", "2026-08-30T08:30:00", "not-a-time"} {
		_, err := ParseTenantTime(value)
		if code := gerror.Code(err).Code(); code != consts.CodeParamInvalid {
			t.Errorf("ParseTenantTime(%q) error code = %d, want %d; err=%v", value, code, consts.CodeParamInvalid, err)
		}
		if message, ok := inputerror.Message(err); !ok || message.Key != "tenant.expire_at_format_invalid" {
			t.Errorf("ParseTenantTime(%q) error key = %q, want tenant.expire_at_format_invalid; err=%v", value, message.Key, err)
		}
	}
}
