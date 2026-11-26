package system

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestDetectAttachmentContentMatchesExtension(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")
	zip := []byte("PK\x03\x04\x14\x00\x06\x00")
	for _, tc := range []struct {
		name string
		head []byte
		mime string
		ok   bool
	}{
		{"logo.png", png, "image/png", true},
		{"logo.PNG", png, "image/png", true},
		{"logo.png", []byte("<html><script>alert(1)</script>"), "", false},
		{"report.pdf", []byte("%PDF-1.7\n"), "application/pdf", true},
		{"report.pdf", png, "", false},
		{"notes.txt", []byte("hello world"), "text/plain; charset=utf-8", true},
		{"sheet.xlsx", zip, "application/zip", true},
		{"photo.jpg", zip, "", false},
		{"data.csv", []byte("a,b\n1,2\n"), "text/plain; charset=utf-8", true},
	} {
		mime, err := detectAttachmentContent(tc.name, tc.head)
		if (err == nil) != tc.ok {
			t.Fatalf("%s: want ok=%v, got %v", tc.name, tc.ok, err)
		}
		if tc.ok && mime != tc.mime {
			t.Fatalf("%s: want mime %q, got %q", tc.name, tc.mime, mime)
		}
	}
}

func TestAttachmentResponseKeepsNameAndPreviewsOnlySafeTypes(t *testing.T) {
	disposition, contentType := attachmentResponse(attachmentSignTarget{Name: "报告.pdf", MimeType: "application/pdf", Disposition: attachmentDispositionInline})
	if !strings.HasPrefix(disposition, "inline") || contentType != "application/pdf" {
		t.Fatalf("pdf must open inline, got %q %q", disposition, contentType)
	}
	disposition, contentType = attachmentResponse(attachmentSignTarget{Name: "logo.svg", MimeType: "image/svg+xml", Disposition: attachmentDispositionInline})
	if !strings.HasPrefix(disposition, "attachment") || contentType != attachmentDownloadContentType {
		t.Fatalf("svg must never open inline, got %q %q", disposition, contentType)
	}
	disposition, _ = attachmentResponse(attachmentSignTarget{Name: "报告.docx", Disposition: attachmentDispositionDownload})
	if disposition != "attachment; filename*=utf-8''%E6%8A%A5%E5%91%8A.docx" {
		t.Fatalf("download must keep the original file name, got %q", disposition)
	}
	// 没有指定或指定了未知的打开方式（例如 sign-url 传空 disposition）都按下载处理，不能沿用存储里登记的类型。
	for _, unspecified := range []string{"", "INLINE", "render"} {
		disposition, contentType = attachmentResponse(attachmentSignTarget{Name: "报告.doc", MimeType: "text/html; charset=utf-8", Disposition: unspecified})
		if !strings.HasPrefix(disposition, "attachment") || contentType != attachmentDownloadContentType {
			t.Fatalf("disposition %q must download as octet-stream, got %q %q", unspecified, disposition, contentType)
		}
	}
	if disposition, contentType = attachmentResponse(attachmentSignTarget{Name: "a.png", MimeType: "image/png"}); !strings.HasPrefix(disposition, "attachment") || contentType != "image/png" {
		t.Fatalf("a safe image without a disposition downloads and keeps its type, got %q %q", disposition, contentType)
	}
}

// 远程存储的临时链接总是覆盖响应头：伪装成 .doc 的网页即使对象登记为 text/html，打开也只会下载。
func TestRemoteSignedURLAlwaysOverridesResponseHeaders(t *testing.T) {
	signer := func(_ context.Context, _ AttachmentObjectLocator) (s3Credentials, error) {
		return s3Credentials{AccessKey: "AK", SecretKey: "SK"}, nil
	}
	for _, tc := range []struct {
		driver, mimeType, disposition string
		wantInline                    bool
		wantType                      string
	}{
		{"s3", "text/html; charset=utf-8", "", false, attachmentDownloadContentType},
		{"minio", "text/html; charset=utf-8", attachmentDispositionInline, false, attachmentDownloadContentType},
		{"oss", "text/plain; charset=utf-8", "", false, attachmentDownloadContentType},
		{"s3", "image/png", attachmentDispositionInline, true, "image/png"},
		{"oss", "application/pdf", "", false, "application/pdf"},
	} {
		locator := testRemoteAttachmentLocator(tc.driver, "report.doc")
		locator.CredentialRef = storageCredentialRef(13)
		target := attachmentSignTarget{ID: 7, Name: "报告.doc", MimeType: tc.mimeType, Driver: tc.driver, Expires: 300,
			Locator: locator, Disposition: tc.disposition}
		outputs, err := signAttachmentSignTargets(context.Background(), "tenant-a", []attachmentSignTarget{target}, signer)
		if err != nil || outputs[7] == nil {
			t.Fatalf("%s sign failed: %v", tc.driver, err)
		}
		parsed, err := url.Parse(outputs[7].URL)
		if err != nil {
			t.Fatal(err)
		}
		disposition := parsed.Query().Get("response-content-disposition")
		if strings.HasPrefix(disposition, attachmentDispositionInline) != tc.wantInline || disposition == "" {
			t.Fatalf("%s %s %q: unexpected disposition %q", tc.driver, tc.mimeType, tc.disposition, disposition)
		}
		if got := parsed.Query().Get("response-content-type"); got != tc.wantType {
			t.Fatalf("%s %s %q: response-content-type = %q, want %q", tc.driver, tc.mimeType, tc.disposition, got, tc.wantType)
		}
	}
}

func TestPresignedURLsCarryResponseHeaders(t *testing.T) {
	now := time.Date(2026, 10, 25, 8, 0, 0, 0, time.UTC)
	response := url.Values{"response-content-disposition": {"attachment; filename*=utf-8''a.txt"}}
	signed, err := buildS3PresignedGetURLWithResponse("https://s3.example.com", "bucket", "t/a.txt", "us-east-1", "ak", "sk", "", response, 300, now)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := buildS3PresignedGetURLWithToken("https://s3.example.com", "bucket", "t/a.txt", "us-east-1", "ak", "sk", "", 300, now)
	if err != nil {
		t.Fatal(err)
	}
	parsed, _ := url.Parse(signed)
	if parsed.Query().Get("response-content-disposition") == "" || parsed.Query().Get("X-Amz-Signature") == "" {
		t.Fatalf("s3 url must sign the response header override: %s", signed)
	}
	plainParsed, _ := url.Parse(plain)
	if parsed.Query().Get("X-Amz-Signature") == plainParsed.Query().Get("X-Amz-Signature") {
		t.Fatal("response header override must be part of the s3 signature")
	}

	signed, err = buildOssPresignedGetURLWithResponse("https://oss.example.com", "bucket", "t/a.txt", "ak", "sk", response, 300, now)
	if err != nil {
		t.Fatal(err)
	}
	parsed, _ = url.Parse(signed)
	expires := parsed.Query().Get("Expires")
	stringToSign := "GET\n\n\n" + expires + "\n/bucket/t/a.txt?response-content-disposition=attachment; filename*=utf-8''a.txt"
	mac := hmac.New(sha1.New, []byte("sk"))
	mac.Write([]byte(stringToSign))
	if parsed.Query().Get("Signature") != base64.StdEncoding.EncodeToString(mac.Sum(nil)) {
		t.Fatal("oss signature must cover the response header override")
	}
	if parsed.Query().Get("response-content-disposition") == "" {
		t.Fatalf("oss url must carry the response header override: %s", signed)
	}
}

func TestLocalDownloadTokenCarriesDisposition(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	token, err := encodeLocalAttachmentDownloadToken(key, "tenant_a", 42, time.Now().Add(time.Minute).Unix(), attachmentDispositionInline)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := decodeLocalAttachmentDownloadToken(key, token, time.Now())
	if err != nil || payload.Disposition != attachmentDispositionInline {
		t.Fatalf("token must keep the disposition, got %+v %v", payload, err)
	}
}

// 上传到对象存储时，不可预览的类型以 application/octet-stream 登记：未登记扩展名按内容识别成 text/html 的文件，
// 即使桶公开读或被人直接访问对象地址，也不会被当成网页打开。
func TestAttachmentObjectPutStoresUnsafeTypesAsOctetStream(t *testing.T) {
	locator := testRemoteAttachmentLocator("s3", "report.doc")
	for mimeType, want := range map[string]string{
		"text/html; charset=utf-8": attachmentDownloadContentType,
		"text/csv; charset=utf-8":  attachmentDownloadContentType,
		"image/svg+xml":            attachmentDownloadContentType,
		"":                         attachmentDownloadContentType,
		"image/png":                "image/png",
		"application/pdf":          "application/pdf",
	} {
		object := &storedAttachmentObject{Name: "report.doc", Size: 4, MimeType: mimeType, Path: locator.Path}
		request, err := newAttachmentObjectPutRequest(context.Background(), locator, object, strings.NewReader("<h1>"))
		if err != nil {
			t.Fatal(err)
		}
		if got := request.Header.Get("Content-Type"); got != want {
			t.Fatalf("object Content-Type for %q = %q, want %q", mimeType, got, want)
		}
		if request.Method != "PUT" || request.ContentLength != 4 || request.URL.String() != "https://objects.example/avatars/tenant-a/avatars/report.doc" {
			t.Fatalf("unexpected object PUT request %s %s length=%d", request.Method, request.URL, request.ContentLength)
		}
	}
}
