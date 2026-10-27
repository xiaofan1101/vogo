package middleware

import "testing"

// GoFrame 绑定请求参数时不区分大小写并忽略 _ - 空格，权限判断必须按同样的规则识别记录编号，
// 否则只有「新增」权限的人可以把参数写成 Id 来修改已有数据。
func TestRecordIDIsRecognisedHoweverTheKeyIsSpelled(t *testing.T) {
	for _, key := range []string{"id", "Id", "ID", "i_d", "I-D", " id"} {
		if !requestCarriesRecordID(map[string]any{key: "123"}) {
			t.Fatalf("key %q must count as a record id", key)
		}
	}
	for _, params := range []map[string]any{{}, {"id": "0"}, {"id": ""}, {"ids": "1"}, {"pid": "5"}} {
		if requestCarriesRecordID(params) {
			t.Fatalf("%v must not count as editing an existing record", params)
		}
	}
}
