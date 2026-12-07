package system

import (
	"errors"
	"regexp"
	"strings"
	"testing"

	"vogo/internal/i18n"
	"vogo/internal/inputerror"
)

// probeErrorText 按指定语言渲染连通性测试的报错。
func probeErrorText(t *testing.T, err error, lang i18n.Lang) string {
	t.Helper()
	message, ok := inputerror.Message(err)
	if !ok {
		t.Fatalf("probe error %v must be created from a translation key", err)
	}
	return i18n.Text(lang, message.Key, message.Params)
}

func TestStorageProbeErrorKeepsTheProviderReasonOnOneLine(t *testing.T) {
	rejected := storageRejectedError("storage.object_upload_rejected", storageRejectedResponse(403,
		"<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<Error><Code>AccessDenied</Code><Message>Access Denied</Message><RequestId>abc</RequestId><AWSAccessKeyId>AKIAEXAMPLE</AWSAccessKeyId></Error>"))
	err := storageProbeError("storage.probe_write_failed", rejected)
	if got, want := probeErrorText(t, err, i18n.ZhCN), "写入探测文件失败：对象存储上传失败：HTTP 403 AccessDenied: Access Denied"; got != want {
		t.Fatalf("probe error = %q, want %q", got, want)
	}
	if got, want := probeErrorText(t, err, i18n.EnUS), "Failed to write the probe file: The object storage rejected the upload: HTTP 403 AccessDenied: Access Denied"; got != want {
		t.Fatalf("probe error = %q, want %q", got, want)
	}
	long := probeErrorText(t, storageProbeError("storage.probe_write_failed", errors.New(strings.Repeat("x\n", 400))), i18n.ZhCN)
	if strings.ContainsAny(long, "\r\n") || len([]rune(long)) > storageProbeReasonMaxRunes+len([]rune("写入探测文件失败：")) {
		t.Fatalf("probe errors must stay short and on one line so the response layer shows them: %q", long)
	}
}

// 底层报错按编码创建，英文界面下原因也是英文；系统返回的原文（数据）原样带出。
func TestStorageProbeErrorTranslatesTheUnderlyingReason(t *testing.T) {
	cause := inputerror.Wrap(errors.New("mkdir /data/.vogo-probe: permission denied"), "attachment.local_dir_create_failed")
	err := storageConnectivityError(t.Context(), storageProbeError("storage.probe_write_failed", cause))
	en := probeErrorText(t, err, i18n.EnUS)
	if want := "The connectivity test failed: Failed to write the probe file: Could not create the local attachment directory: mkdir /data/.vogo-probe: permission denied"; en != want {
		t.Fatalf("probe error = %q, want %q", en, want)
	}
	if regexp.MustCompile(`\p{Han}`).MatchString(en) {
		t.Fatalf("english probe error must not contain Chinese: %q", en)
	}
	if zh := probeErrorText(t, err, i18n.ZhCN); zh != "连通性测试未通过：写入探测文件失败：创建本地附件目录失败：mkdir /data/.vogo-probe: permission denied" {
		t.Fatalf("probe error = %q", zh)
	}
}

// 对象存储的 XML 错误里，错误码和说明按 XML 转义（&apos;、&quot;、&amp;）；摘要要还原成原文，页面上不显示转义符。
// 转义的单引号写成双引号（单引号里的内容会被脱敏规则当成凭据隐藏）；原样的单引号照常隐藏。
func TestStorageResponseSummaryUnescapesXMLText(t *testing.T) {
	raw := []byte(`<?xml version="1.0" encoding="UTF-8"?><Error><Code>XAmzContentSHA256Mismatch</Code>` +
		`<Message>The provided &apos;x-amz-content-sha256&apos; header does not match &quot;what&quot; &amp; was computed.</Message></Error>`)
	want := `XAmzContentSHA256Mismatch: The provided "x-amz-content-sha256" header does not match "what" & was computed.`
	if got := storageResponseSummary(raw); got != want {
		t.Fatalf("summary = %q, want %q", got, want)
	}
	raw = []byte(`<Error><Code>AccessDenied</Code><Message>password='plain-secret'</Message></Error>`)
	if got := storageResponseSummary(raw); strings.Contains(got, "plain-secret") {
		t.Fatalf("raw single-quoted text must stay redacted, got %q", got)
	}
}
