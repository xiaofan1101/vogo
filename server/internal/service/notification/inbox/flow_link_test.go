package inbox

import "testing"

// 收件箱按来源标识找到流程，直接打开它；别的系统消息、公告没有对应的流程。
func TestFlowInstanceIDComesFromTheSourceKey(t *testing.T) {
	for key, want := range map[string]string{
		FlowSourceKey(2135307372439015424, "result_1_approved", 9): "2135307372439015424",
		LoginAlertPrefix + "2135307372439015424:9":                 "",
		"": "",
	} {
		if got := FlowInstanceID(key); got != want {
			t.Errorf("FlowInstanceID(%q) = %q, want %q", key, got, want)
		}
	}
}
