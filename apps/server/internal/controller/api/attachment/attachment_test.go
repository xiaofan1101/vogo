package attachment

import (
	"os"
	"strings"
	"testing"
)

// 下载响应头由服务端按附件类型决定：只有安全的图片和 PDF 可以内联预览，其余一律下载并保留原文件名。
func TestDownloadUsesServerDecidedHeadersWithoutSniffing(t *testing.T) {
	source, err := os.ReadFile("attachment.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(source)
	for _, expected := range []string{
		`Header().Set("Content-Type", file.ContentType)`,
		`Header().Set("Content-Disposition", file.Disposition)`,
		`Header().Set("X-Content-Type-Options", "nosniff")`,
		"response.ServeFile(file.Path)",
	} {
		if !strings.Contains(text, expected) {
			t.Fatalf("attachment download is missing %q", expected)
		}
	}
}
