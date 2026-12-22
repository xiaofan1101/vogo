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

func TestRenewBaseStartsFromTheLaterOfExpiryAndNow(t *testing.T) {
	now := time.Date(2026, 12, 16, 8, 0, 0, 0, time.UTC)
	future := now.AddDate(0, 3, 0)
	tests := []struct {
		name    string
		current string
		want    time.Time
	}{
		{name: "not expired yet", current: future.Format(time.RFC3339), want: future},
		{name: "already expired", current: now.AddDate(0, -1, 0).Format(time.RFC3339), want: now},
		{name: "never expires", current: "", want: now},
	}
	for _, test := range tests {
		got, err := RenewBase(test.current, now)
		if err != nil || !got.Equal(test.want) {
			t.Errorf("%s: RenewBase = %v, %v; want %v", test.name, got, err, test.want)
		}
	}
}

func TestValidateRenewTargetRejectsShorteningAndFarDates(t *testing.T) {
	base := time.Date(2027, 9, 16, 8, 16, 7, 0, time.UTC)
	// 页面按天选、取界面时区当天最后一秒：任何时区里选「10 年后那天」都要放行。
	lastDayIn := func(offsetHours int) time.Time {
		local := base.In(time.FixedZone("", offsetHours*3600)).AddDate(RenewMaxYears, 0, 0)
		return time.Date(local.Year(), local.Month(), local.Day(), 23, 59, 59, 0, local.Location())
	}
	tests := []struct {
		name   string
		target time.Time
		key    string
	}{
		{name: "one second later", target: base.Add(time.Second)},
		{name: "end of the tenth year day (UTC+14)", target: lastDayIn(14)},
		{name: "end of the tenth year day (UTC+8)", target: lastDayIn(8)},
		{name: "end of the tenth year day (UTC-12)", target: lastDayIn(-12)},
		{name: "empty", target: time.Time{}, key: "tenant.renew_expire_at_required"},
		{name: "same as current", target: base, key: "tenant.renew_expire_at_not_after_current"},
		{name: "earlier than current", target: base.AddDate(0, -1, 0), key: "tenant.renew_expire_at_not_after_current"},
		{name: "the day after the tenth year", target: base.AddDate(RenewMaxYears, 0, 1).Add(time.Second), key: "tenant.renew_expire_at_too_far"},
	}
	for _, test := range tests {
		err := ValidateRenewTarget(base, test.target)
		if test.key == "" {
			if err != nil {
				t.Errorf("%s: unexpected error %v", test.name, err)
			}
			continue
		}
		if message, ok := inputerror.Message(err); !ok || message.Key != test.key {
			t.Errorf("%s: error key = %q, want %q; err=%v", test.name, message.Key, test.key, err)
		}
	}
}
