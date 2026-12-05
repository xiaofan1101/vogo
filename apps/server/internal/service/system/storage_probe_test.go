package system

import (
	"errors"
	"strings"
	"testing"
)

func TestStorageProbeErrorKeepsTheProviderReasonOnOneLine(t *testing.T) {
	raw := errors.New("对象存储上传失败: 403 Forbidden <?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<Error><Code>AccessDenied</Code><Message>Access Denied</Message><RequestId>abc</RequestId></Error>")
	got := storageProbeError("storage.probe_write_failed", raw).Error()
	if want := "写入探测文件失败：对象存储上传失败: 403 Forbidden AccessDenied: Access Denied"; got != want {
		t.Fatalf("probe error = %q, want %q", got, want)
	}
	long := storageProbeError("storage.probe_write_failed", errors.New(strings.Repeat("x\n", 400))).Error()
	if strings.ContainsAny(long, "\r\n") || len([]rune(long)) > storageProbeReasonMaxRunes+len([]rune("写入探测文件失败：")) {
		t.Fatalf("probe errors must stay short and on one line so the response layer shows them: %q", long)
	}
}
