package notification

import (
	"strings"
	"testing"
)

func TestNotificationTemplateRendering(t *testing.T) {
	title, body, err := renderNotificationTemplate("你好 ${name}", "${name}: ${message}", map[string]string{"name": "张三", "message": "${name}<script>"})
	if err != nil || title != "你好 张三" || body != "张三: ${name}<script>" {
		t.Fatalf("one-pass plain-text rendering failed: %s %s %v", title, body, err)
	}
	for _, values := range []map[string]string{nil, {"name": ""}, {"name": "a", "extra": "b"}, {"name": strings.Repeat("a", 2001)}} {
		if _, _, err := renderNotificationTemplate("${name}", "正文", values); err == nil {
			t.Fatal("accepted invalid variables")
		}
	}
	if _, err := notificationTemplateVariables("${bad variable}", "正文"); err == nil {
		t.Fatal("accepted malformed placeholder")
	}
}
