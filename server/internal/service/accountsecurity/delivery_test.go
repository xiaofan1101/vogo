package accountsecurity

import (
	"testing"

	memberservice "vogo/internal/service/member"
	"vogo/internal/service/passwordreset"
)

// 导入的会员账号保留大小写，会员自己找回时输入的账号不分大小写；后台发的找回码必须落在同一个凭证上。
func TestMemberResetSubjectMatchesSelfServiceForMixedCaseUsername(t *testing.T) {
	a := target{tenant: "tenant-a", id: 7, member: true, username: "Alice.Imported", phone: "+8613800000000"}
	for _, tc := range []struct {
		sms            bool
		channel, typed string
		phone          string
	}{
		{false, passwordreset.ChannelEmail, "alice.imported", ""},
		{true, passwordreset.ChannelSMS, "", "+8613800000000"},
	} {
		got, err := a.resetSubject(tc.sms)
		if err != nil {
			t.Fatal(err)
		}
		want, err := memberservice.PasswordResetSubject(a.tenant, tc.channel, tc.phone, tc.typed)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("admin-issued subject %+v differs from self-service %+v", got, want)
		}
	}
}
