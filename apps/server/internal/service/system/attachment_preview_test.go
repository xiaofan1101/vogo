package system

import (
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
	if !strings.HasPrefix(disposition, "attachment") || contentType != "" {
		t.Fatalf("svg must never open inline, got %q %q", disposition, contentType)
	}
	disposition, _ = attachmentResponse(attachmentSignTarget{Name: "报告.docx", Disposition: attachmentDispositionDownload})
	if disposition != "attachment; filename*=utf-8''%E6%8A%A5%E5%91%8A.docx" {
		t.Fatalf("download must keep the original file name, got %q", disposition)
	}
	if disposition, contentType = attachmentResponse(attachmentSignTarget{Name: "a.png"}); disposition != "" || contentType != "" {
		t.Fatalf("internal signing without a disposition must not override headers, got %q %q", disposition, contentType)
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
