package backup

import (
	"encoding/json"
	"testing"
)

func TestMemberAuthRestoreKeepsSecurityStateCurrent(t *testing.T) {
	tables := map[string]json.RawMessage{"tenant_member_identity": json.RawMessage(`[{"status":"active"}]`), "tenant_member_sms_challenge": json.RawMessage(`[{"code_mac":"old"}]`), "auth_session_version": json.RawMessage(`[{"principal_type":"member","version":3},{"principal_type":"admin","version":4}]`)}
	if err := prepareMemberAuthRestore(tables); err != nil {
		t.Fatal(err)
	}
	if _, ok := tables["tenant_member_identity"]; ok {
		t.Fatal("restore would resurrect old identity state")
	}
	var rows []map[string]any
	if err := json.Unmarshal(tables["auth_session_version"], &rows); err != nil {
		t.Fatal(err)
	}
	if rows[0]["version"].(float64) <= 3 || rows[1]["version"].(float64) != 4 {
		t.Fatal("member restore session version was reused")
	}
}

// 会员短信登录配置存在系统配置里：恢复时备份里的旧值去掉，其他系统配置照常恢复。
func TestMemberAuthRestoreDropsTheBackedUpSMSLoginSetting(t *testing.T) {
	tables := map[string]json.RawMessage{"sys_config": json.RawMessage(`[{"key":"member.smsLogin","value":"{\"enabled\":true}"},{"key":"site.template","value":"midnight"}]`)}
	if err := prepareMemberAuthRestore(tables); err != nil {
		t.Fatal(err)
	}
	var rows []map[string]any
	if err := json.Unmarshal(tables["sys_config"], &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0]["key"] != "site.template" {
		t.Fatalf("restore must keep other settings and drop the SMS login setting, got %v", rows)
	}
}
