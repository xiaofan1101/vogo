package logforward

import (
	"testing"

	"vogo/internal/library/i18n"
	forward "vogo/internal/library/logforward"
)

// 页面和通知里显示的目标类型名、日志种类名、通知标题和内容都要有中英文。
func TestEveryLogForwardNameAndNoticeHasText(t *testing.T) {
	var keys []string
	for _, kind := range forward.Kinds {
		keys = append(keys, "logforward.kinds."+string(kind))
	}
	for _, logType := range forward.AllLogTypes {
		keys = append(keys, "logforward.types."+string(logType))
	}
	for _, event := range []string{"started", "disabled", "deleted"} {
		keys = append(keys, "inbox.log_forward_"+event+"_title", "inbox.log_forward_"+event+"_content")
	}
	for _, key := range keys {
		for _, lang := range i18n.Languages {
			if i18n.Text(lang, key, nil) == key {
				t.Errorf("%s has no %s text", key, lang)
			}
		}
	}
}
