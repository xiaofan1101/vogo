package notification

import (
	"runtime"
	"strings"
	"testing"
	"unicode/utf8"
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

// 预览接口直接接收标题和正文：5000 个 ${a} 配 2000 字的变量值渲染后约 1000 万字，必须在渲染前按长度估算拒绝，
// 不能先拼出几十 MB 的字符串再检查。
func TestNotificationTemplateRejectsOversizedOutputBeforeRendering(t *testing.T) {
	content := strings.Repeat("${a}", 5000)
	values := map[string]string{"a": strings.Repeat("长", 2000)}

	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	_, _, err := renderNotificationTemplate("标题", content, values)
	runtime.ReadMemStats(&after)

	if err == nil {
		t.Fatal("rendered output beyond the content limit must be rejected")
	}
	// 竞态检测下 sync.Pool 会丢弃正则的匹配状态，分配量不代表正常构建，只断言拒绝本身。
	if allocated := after.TotalAlloc - before.TotalAlloc; !raceEnabled && allocated > 4<<20 {
		t.Fatalf("oversized preview allocated %d bytes before being rejected", allocated)
	}
}

// 估算与实际渲染结果一致：恰好在上限内的模板照常渲染，超过一个字就拒绝；未渲染的原文超长同样拒绝。
func TestNotificationTemplateLengthEstimateMatchesRenderedOutput(t *testing.T) {
	values := map[string]string{"a": strings.Repeat("字", 2000)}
	content := strings.Repeat("${a}", 10)
	_, body, err := renderNotificationTemplate("标题", content, values)
	if err != nil || utf8.RuneCountInString(body) != notificationContentMaxRunes {
		t.Fatalf("content at the limit must render, len=%d err=%v", utf8.RuneCountInString(body), err)
	}
	if _, _, err := renderNotificationTemplate("标题", content+"x", values); err == nil {
		t.Fatal("content one rune over the limit must be rejected")
	}
	if _, _, err := renderNotificationTemplate(strings.Repeat("题", notificationTitleMaxRunes+1), "正文", nil); err == nil {
		t.Fatal("an oversized title must be rejected")
	}
	if _, _, err := renderNotificationTemplate("标题", strings.Repeat("正", notificationContentMaxRunes+1), nil); err == nil {
		t.Fatal("oversized raw content must be rejected")
	}
}
