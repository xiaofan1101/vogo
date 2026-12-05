package system

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/test/gtest"

	commonv1 "vogo/api/admin/common"
	"vogo/internal/bizctx"
	"vogo/internal/i18n"
	"vogo/internal/inputerror"
	"vogo/internal/model"
	"vogo/internal/testutil/uploadtest"
)

func TestLocalAttachmentDownloadTokenRejectsTamperingExpiryAndCrossTenant(t *testing.T) {
	key := []byte("attachment-download-test-key-32bytes")
	now := time.Date(2026, 8, 30, 10, 0, 0, 0, time.UTC)
	token, err := encodeLocalAttachmentDownloadToken(key, "tenant-a", 42, now.Add(5*time.Minute).Unix(), "")
	if err != nil {
		t.Fatalf("encode token: %v", err)
	}

	payload, err := decodeLocalAttachmentDownloadToken(key, token, now)
	if err != nil {
		t.Fatalf("decode token: %v", err)
	}
	if payload.TenantID != "tenant-a" || payload.AttachmentID != 42 {
		t.Fatalf("unexpected payload: %#v", payload)
	}

	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		t.Fatalf("unexpected token format: %q", token)
	}
	var raw map[string]interface{}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	if err := json.Unmarshal(payloadBytes, &raw); err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}
	raw["tenantId"] = "tenant-b"
	tamperedPayload, err := json.Marshal(raw)
	if err != nil {
		t.Fatalf("marshal tampered payload: %v", err)
	}
	tampered := base64.RawURLEncoding.EncodeToString(tamperedPayload) + "." + parts[1]
	if _, err := decodeLocalAttachmentDownloadToken(key, tampered, now); err == nil {
		t.Fatal("tenant tampering must invalidate the signature")
	}
	if _, err := decodeLocalAttachmentDownloadToken(key, token, now.Add(6*time.Minute)); err == nil {
		t.Fatal("expired download token must be rejected")
	}
	if _, err := decodeLocalAttachmentDownloadToken([]byte("different-tenant-or-purpose-key-32"), token, now); err == nil {
		t.Fatal("a token signed for another key/domain must be rejected")
	}
}

func TestLocalAttachmentDownloadPathIsTenantBoundAndCanonical(t *testing.T) {
	root := t.TempDir()
	tenantRoot := filepath.Join(root, "tenant-a")
	if err := os.MkdirAll(tenantRoot, 0o700); err != nil {
		t.Fatalf("create tenant root: %v", err)
	}
	inside := filepath.Join(tenantRoot, "file.txt")
	if err := os.WriteFile(inside, []byte("ok"), 0o600); err != nil {
		t.Fatalf("write inside file: %v", err)
	}
	resolved, err := ResolveLocalAttachmentDownloadPath(inside, root, "tenant-a")
	if err != nil {
		t.Fatalf("resolve tenant attachment: %v", err)
	}
	want, err := canonicalAttachmentPath(inside)
	if err != nil {
		t.Fatalf("canonicalize expected path: %v", err)
	}
	if resolved != want {
		t.Fatalf("resolved path = %q, want %q", resolved, want)
	}

	otherTenant := filepath.Join(root, "tenant-b")
	if err := os.MkdirAll(otherTenant, 0o700); err != nil {
		t.Fatalf("create other tenant root: %v", err)
	}
	outside := filepath.Join(otherTenant, "file.txt")
	if err := os.WriteFile(outside, []byte("private"), 0o600); err != nil {
		t.Fatalf("write other tenant file: %v", err)
	}
	for _, candidate := range []string{outside, filepath.Join(tenantRoot, "..", "tenant-b", "file.txt")} {
		if _, err := ResolveLocalAttachmentDownloadPath(candidate, root, "tenant-a"); err == nil {
			t.Fatalf("cross-tenant path was accepted: %s", candidate)
		}
	}
}

func TestLocalAttachmentDownloadRejectsSymlinkedTenantRootEscape(t *testing.T) {
	uploadRoot := t.TempDir()
	outsideRoot := t.TempDir()
	outsideFile := filepath.Join(outsideRoot, "secret.txt")
	if err := os.WriteFile(outsideFile, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outsideRoot, filepath.Join(uploadRoot, "tenant-a")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, err := ResolveLocalAttachmentDownloadPath(outsideFile, uploadRoot, "tenant-a"); err == nil {
		t.Fatal("symlinked tenant root escaped the configured upload root")
	}
}

func TestAttachmentObjectLocatorSnapshotSurvivesConfigurationChanges(t *testing.T) {
	oldRoot := t.TempDir()
	newRoot := t.TempDir()
	tenantID := "tenant-a"
	oldTenantRoot := filepath.Join(oldRoot, tenantID)
	newTenantRoot := filepath.Join(newRoot, tenantID)
	if err := os.MkdirAll(oldTenantRoot, 0o700); err != nil {
		t.Fatalf("create old root: %v", err)
	}
	if err := os.MkdirAll(newTenantRoot, 0o700); err != nil {
		t.Fatalf("create new root: %v", err)
	}
	oldFile := filepath.Join(oldTenantRoot, "old.txt")
	newFile := filepath.Join(newTenantRoot, "new.txt")
	if err := os.WriteFile(oldFile, []byte("old"), 0o600); err != nil {
		t.Fatalf("write old file: %v", err)
	}
	if err := os.WriteFile(newFile, []byte("new"), 0o600); err != nil {
		t.Fatalf("write new file: %v", err)
	}

	locator := AttachmentObjectLocator{Version: 1, Driver: "local", Path: oldFile, LocalRoot: oldRoot, CredentialRef: "none"}
	raw, err := encodeAttachmentObjectLocator(locator)
	if err != nil {
		t.Fatalf("encode locator: %v", err)
	}
	decoded, err := decodeAttachmentObjectLocator(raw)
	if err != nil {
		t.Fatalf("decode locator: %v", err)
	}
	if decoded.LocalRoot != oldRoot {
		t.Fatalf("locator root changed: %#v", decoded)
	}
	resolvedRoot, ok := localAttachmentRootFromLocator(raw, oldFile)
	if !ok || resolvedRoot != oldRoot {
		t.Fatalf("download did not retain the upload-time root: root=%q ok=%v", resolvedRoot, ok)
	}
	if _, err := ResolveLocalAttachmentDownloadPath(oldFile, resolvedRoot, tenantID); err != nil {
		t.Fatalf("historical attachment became unavailable after localPath changed: %v", err)
	}
	if err := deleteAttachmentObjectByLocatorOutsideTransaction(context.Background(), tenantID, decoded); err != nil {
		t.Fatalf("delete from snapshotted root: %v", err)
	}
	if _, err := os.Stat(oldFile); !os.IsNotExist(err) {
		t.Fatalf("old object was not removed: %v", err)
	}
	if content, err := os.ReadFile(newFile); err != nil || string(content) != "new" {
		t.Fatalf("new-root object was modified: content=%q err=%v", content, err)
	}
}

func TestAttachmentRemoteSignUsesUploadTimeLocatorAfterConfigurationChanges(t *testing.T) {
	now := time.Date(2026, 8, 30, 10, 0, 0, 0, time.UTC)
	uploadTimeLocator := AttachmentObjectLocator{
		Version:       attachmentLocatorVersion,
		Driver:        "s3",
		Path:          "tenant-a/20260830/invoice.pdf",
		Endpoint:      "https://old-objects.example",
		Bucket:        "old-bucket",
		Region:        "ap-southeast-1",
		CredentialRef: storageCredentialRef(1),
	}
	currentLocator := uploadTimeLocator
	currentLocator.Endpoint = "https://new-objects.example"
	currentLocator.Bucket = "new-bucket"

	signedURL, err := buildAttachmentPresignedURLFromLocator(
		uploadTimeLocator,
		s3Credentials{AccessKey: "AK", SecretKey: "SK"},
		nil,
		300,
		now,
	)
	if err != nil {
		t.Fatalf("sign historical attachment: %v", err)
	}
	parsed, err := url.Parse(signedURL)
	if err != nil {
		t.Fatalf("parse signed URL: %v", err)
	}
	if parsed.Host != "old-objects.example" || parsed.EscapedPath() != "/old-bucket/tenant-a/20260830/invoice.pdf" {
		t.Fatalf("signed URL did not use upload-time locator: %s", signedURL)
	}
	if strings.Contains(signedURL, currentLocator.Endpoint) || strings.Contains(signedURL, "/"+currentLocator.Bucket+"/") {
		t.Fatalf("signed URL unexpectedly used current storage configuration: %s", signedURL)
	}
}

func TestStageMultipartUploadHasBoundedMemoryAndCleansTemporaryFiles(t *testing.T) {
	const (
		payloadSize = 8 << 20
		workers     = 4
	)
	payload := bytes.Repeat([]byte("attachment-payload"), payloadSize/len("attachment-payload")+1)[:payloadSize]
	header := testAttachmentMultipartFileHeader(t, "large.bin", payload)
	wantHash := sha256.Sum256(payload)

	runtime.GC()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)

	errorsCh := make(chan error, workers)
	var wait sync.WaitGroup
	for index := 0; index < workers; index++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			staged, payloadHash, cleanup, err := stageMultipartUpload(header)
			if err != nil {
				errorsCh <- err
				return
			}
			path := staged.Name()
			if payloadHash != hex.EncodeToString(wantHash[:]) {
				cleanup()
				errorsCh <- errors.New("staged payload hash mismatch")
				return
			}
			info, err := staged.Stat()
			if err != nil || info.Mode().Perm() != 0o600 {
				cleanup()
				errorsCh <- errors.New("staged file permissions are not 0600")
				return
			}
			cleanup()
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				errorsCh <- errors.New("staged file was not removed")
			}
		}()
	}
	wait.Wait()
	close(errorsCh)
	for err := range errorsCh {
		if err != nil {
			t.Fatal(err)
		}
	}

	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated >= 2*payloadSize {
		t.Fatalf("staging allocated %d bytes for %d concurrent %d-byte uploads", allocated, workers, payloadSize)
	}
}

func TestSaveAttachmentSourceRejectsDeclaredSizeMismatch(t *testing.T) {
	destination := filepath.Join(t.TempDir(), "artifact.csv")
	source := attachmentUploadSource{
		name: "artifact.csv",
		size: 10,
		open: func() (io.ReadCloser, error) {
			return io.NopCloser(strings.NewReader("short")), nil
		},
	}
	if err := saveAttachmentSource(source, destination); err == nil {
		t.Fatal("local attachment storage must reject a source whose actual size differs from metadata")
	}
	if _, err := os.Stat(destination); !os.IsNotExist(err) {
		t.Fatalf("mismatched attachment must be removed, stat error=%v", err)
	}
	if entries, err := os.ReadDir(filepath.Dir(destination)); err != nil || len(entries) != 0 {
		t.Fatalf("no temporary file may stay behind, got %d entries %v", len(entries), err)
	}
}

// 迁移中断会在固定路径留下同一附件的文件，重试必须能覆盖它，否则迁移每次都失败直到停止。
func TestSaveAttachmentSourceReplacesALeftoverFile(t *testing.T) {
	dir := t.TempDir()
	destination := filepath.Join(dir, "1.txt")
	if err := os.WriteFile(destination, []byte("par"), 0o640); err != nil {
		t.Fatal(err)
	}
	source := attachmentUploadSource{
		name:       "1.txt",
		size:       5,
		relocating: true,
		open: func() (io.ReadCloser, error) {
			return io.NopCloser(strings.NewReader("whole")), nil
		},
	}
	if err := saveAttachmentSource(source, destination); err != nil {
		t.Fatalf("a leftover file at the destination must be replaced, got %v", err)
	}
	content, err := os.ReadFile(destination)
	if err != nil || string(content) != "whole" {
		t.Fatalf("destination must hold the new content, got %q %v", content, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("no temporary file may stay behind, got %d entries %v", len(entries), err)
	}
}

func testAttachmentMultipartFileHeader(t *testing.T, name string, content []byte) *multipart.FileHeader {
	t.Helper()
	body := bytes.NewBuffer(nil)
	writer := multipart.NewWriter(body)
	part, err := writer.CreateFormFile("file", name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest("POST", "/upload", body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	if err := request.ParseMultipartForm(int64(len(content) + 1024)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if request.MultipartForm != nil {
			_ = request.MultipartForm.RemoveAll()
		}
	})
	return request.MultipartForm.File["file"][0]
}

func TestAttachmentUploadRequiresServerManagedFile(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		err := validateAttachmentUploadRequest(&model.AttachmentUploadInput{})
		t.AssertNE(err, nil)
		upload := uploadtest.File(t, "report.txt", []byte("content"))
		t.AssertNil(validateAttachmentUploadRequest(&model.AttachmentUploadInput{File: upload}))

		typeOfRequest := reflect.TypeOf(commonv1.AttachmentUploadReq{})
		for _, forbidden := range []string{"Name", "Url", "Size", "Ext", "MimeType", "Driver", "Path"} {
			_, exposed := typeOfRequest.FieldByName(forbidden)
			t.Assert(exposed, false)
		}
	})
}

func TestSanitizeUploadFilename(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(sanitizeUploadFilename("../../secret.txt"), "secret.txt")
		t.Assert(sanitizeUploadFilename(""), "file")
	})
}

func TestValidateUploadSize(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.AssertNil(validateUploadSize(1024, 1))
		t.AssertNil(validateUploadSize(0, 1))
		t.AssertNE(validateUploadSize(2*1024*1024, 1), nil)
		t.AssertNil(validateUploadSize(2*1024*1024, 0))
	})
}

func TestValidateUploadExtension(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.AssertNil(validateUploadExtension("report.pdf", []string{".pdf", ".png"}))
		t.AssertNil(validateUploadExtension("avatar.PNG", []string{".png"}))
		t.AssertNE(validateUploadExtension("shell.exe", []string{".pdf", ".png"}), nil)
		t.AssertNil(validateUploadExtension("shell.exe", nil))
	})
}

func TestSaveMultipartFileCreatesDestinationExclusively(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		upload := uploadtest.File(t, "report.txt", []byte("first"))
		destination := filepath.Join(t.TempDir(), "nested", "report.txt")
		t.AssertNil(saveMultipartFile(upload, destination))
		content, err := os.ReadFile(destination)
		t.AssertNil(err)
		t.Assert(string(content), "first")

		replacement := uploadtest.File(t, "report.txt", []byte("replacement"))
		t.AssertNE(saveMultipartFile(replacement, destination), nil)
		content, err = os.ReadFile(destination)
		t.AssertNil(err)
		t.Assert(string(content), "first")
	})
}

func TestAttachmentWriteLifecycleUsesExplicitTransactionAndCompensation(t *testing.T) {
	source, err := os.ReadFile("attachment.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(source)
	quotaIndex := strings.Index(text, `EnsureQuotaAvailable(ctx, tenantId, "max_storage", bytesToMegabytes(source.size))`)
	saveIndex := strings.Index(text, "driver.Save(ctx, object, locator, source)")
	if quotaIndex < 0 || saveIndex < 0 || quotaIndex > saveIndex {
		t.Fatal("upload must validate quota from file size before writing storage")
	}
	for _, expected := range []string{
		"gdb.PropagationRequiresNew",
		`Status:       attachmentQueueStatusProvisioning`,
		"encodeAttachmentObjectLocator(locator)",
		"dao.SysAttachment.Ctx(ctx).TX(tx)",
		"dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx)",
		"markAttachmentCompensationPending",
	} {
		if !strings.Contains(text, expected) {
			t.Fatalf("attachment lifecycle is missing %q", expected)
		}
	}
}

func TestAttachmentDeleteQueuePersistsVersionedLocatorSnapshot(t *testing.T) {
	source, err := os.ReadFile("attachment.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(source)
	for _, expected := range []string{
		"AttachmentObjectLocator",
		"CredentialRef",
		"AttachmentLocatorFromSnapshot(item.Url, item.Driver, item.Path)",
		"deleteAttachmentObjectByLocatorOutsideTransaction(ctx, scope.Id, item.Locator)",
		"attachmentQueueStatusProvisioning",
		"AttachmentLocatorFromSnapshot(queueItem.Url, item.Driver, item.Path)",
		"Url:          locatorSnapshot",
	} {
		if !strings.Contains(text, expected) {
			t.Fatalf("attachment locator/outbox lifecycle is missing %q", expected)
		}
	}
}

func TestAttachmentDeleteQueueClaimsWorkWithoutRemoteIOInTransaction(t *testing.T) {
	source, err := os.ReadFile("attachment.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(source)
	for _, expected := range []string{
		"LockUpdateSkipLocked()",
		"attachmentQueueStatusProcessing",
		"claimAttachmentDeleteQueueItem",
		"finishAttachmentDeleteQueueItem",
		"item.LeaseAt",
		`Where("processed_at", leaseAt)`,
	} {
		if !strings.Contains(text, expected) {
			t.Fatalf("attachment delete queue claiming is missing %q", expected)
		}
	}
	processStart := strings.Index(text, "func (s *sAttachment) ProcessDeleteQueue")
	claimStart := strings.Index(text, "func (s *sAttachment) claimAttachmentDeleteQueueItem")
	if processStart < 0 || claimStart < 0 || claimStart <= processStart {
		t.Fatal("attachment delete queue functions are missing")
	}
	processBody := text[processStart:claimStart]
	if strings.Contains(processBody, "func(ctx context.Context, tx gdb.TX) error {") {
		t.Fatal("remote delete processing must not run inside one tenant transaction")
	}
}

func TestValidateAttachmentTenantSegment(t *testing.T) {
	for _, tenantID := range []string{"default", "tenant_01", "tenant-01", "A1_b-2"} {
		if err := validateAttachmentTenantSegment(tenantID); err != nil {
			t.Fatalf("valid tenant segment %q was rejected: %v", tenantID, err)
		}
	}
	for _, tenantID := range []string{"", ".", "..", "tenant/a", `tenant\\a`, "/absolute", `C:\\absolute`} {
		if err := validateAttachmentTenantSegment(tenantID); err == nil {
			t.Fatalf("unsafe tenant segment %q was accepted", tenantID)
		}
	}
}

func TestRemoteDeleteValidationRejectsMissingConfiguration(t *testing.T) {
	for _, test := range []struct {
		endpoint string
		bucket   string
		key      string
	}{
		{endpoint: "", bucket: "bucket", key: "tenant/a.txt"},
		{endpoint: "https://objects.example", bucket: "", key: "tenant/a.txt"},
		{endpoint: "https://objects.example", bucket: "bucket", key: ""},
	} {
		if err := ValidateRemoteDeleteTarget(test.endpoint, test.bucket, test.key); err == nil {
			t.Fatalf("missing remote delete configuration was accepted: %+v", test)
		}
	}
	if err := ValidateRemoteDeleteTarget("https://objects.example", "bucket", "tenant/a.txt"); err != nil {
		t.Fatalf("valid remote delete configuration was rejected: %v", err)
	}
}

// storageRejectedResponse 模拟存储服务返回的失败响应。
func storageRejectedResponse(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Status: http.StatusText(status), Body: io.NopCloser(strings.NewReader(body))}
}

// 业务队列对租户可见，只保存简短原因（编码和参数）；存储服务的原始响应（AccessKeyId、桶地址）和本地路径只写服务端日志。
// 同一条原因按中文、英文读出各是什么。
func TestAttachmentDeleteQueueErrorHidesStorageDetails(t *testing.T) {
	ctx := context.Background()
	for _, test := range []struct {
		err    error
		zh, en string
	}{
		{storageRejectedError("storage.object_delete_rejected", storageRejectedResponse(403, "<Error><AWSAccessKeyId>AKIAEXAMPLE</AWSAccessKeyId><BucketName>platform-bucket</BucketName></Error>")),
			"存储服务拒绝删除（HTTP 403），详情见服务端日志", "The storage service rejected the deletion (HTTP 403). See the server log for details."},
		{storageRejectedError("storage.object_delete_rejected", storageRejectedResponse(503, "<OSSAccessKeyId>LTAIEXAMPLE</OSSAccessKeyId>")),
			"存储服务拒绝删除（HTTP 503），详情见服务端日志", "The storage service rejected the deletion (HTTP 503). See the server log for details."},
		{inputerror.Wrap(errors.New("remove /srv/vogo/storage/tenant/a.bin: permission denied"), "attachment.local_delete_failed"),
			"本地文件删除失败，详情见服务端日志", "Could not delete the local file. See the server log for details."},
		{errors.New("delete failed password=storage-secret host=objects.internal"),
			"文件清理失败，详情见服务端日志", "Could not clean up the file. See the server log for details."},
	} {
		got := attachmentDeleteQueueError(ctx, test.err)
		stored := i18n.ParamsJSON(got.Params).MustToJsonString()
		zh, en := i18n.Stored(ctx, got.Key, stored), i18n.Text(i18n.EnUS, got.Key, i18n.DecodeParams(stored))
		if zh != test.zh || en != test.en {
			t.Fatalf("queue error for %q = %q / %q, want %q / %q", test.err, zh, en, test.zh, test.en)
		}
		for _, secret := range []string{"AKIAEXAMPLE", "LTAIEXAMPLE", "platform-bucket", "/srv/vogo", "storage-secret", "objects.internal"} {
			if strings.Contains(got.Key+stored, secret) {
				t.Fatalf("queue error %q %s must not keep %q", got.Key, stored, secret)
			}
		}
	}
}

func TestObjectStoragePublicURL(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(ObjectStoragePublicURL("https://cdn.example.com/files/", "tenant/a.txt"), "https://cdn.example.com/files/tenant/a.txt")
		t.Assert(ObjectStoragePublicURL("", "tenant/a.txt"), "tenant/a.txt")
	})
}

func TestBuildS3PresignedGetURL(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		now := time.Date(2026, 5, 17, 10, 0, 0, 0, time.UTC)
		rawURL, err := buildS3PresignedGetURL(
			"https://s3.example.com",
			"bucket",
			"tenant-a/invoice 1.pdf",
			"us-east-1",
			"AK",
			"SK",
			600,
			now,
		)
		t.AssertNil(err)

		parsed, err := url.Parse(rawURL)
		t.AssertNil(err)
		t.Assert(parsed.Scheme, "https")
		t.Assert(parsed.Host, "s3.example.com")
		t.Assert(parsed.EscapedPath(), "/bucket/tenant-a/invoice%201.pdf")
		t.Assert(parsed.Query().Get("X-Amz-Algorithm"), "AWS4-HMAC-SHA256")
		t.Assert(parsed.Query().Get("X-Amz-Expires"), "600")
		t.AssertNE(parsed.Query().Get("X-Amz-Signature"), "")
	})
}

func TestBuildOssPresignedGetURL(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		now := time.Date(2026, 5, 17, 10, 0, 0, 0, time.UTC)
		rawURL, err := buildOssPresignedGetURL(
			"https://oss-cn.example.com",
			"bucket",
			"tenant-a/invoice 1.pdf",
			"AK",
			"SK",
			600,
			now,
		)
		t.AssertNil(err)

		parsed, err := url.Parse(rawURL)
		t.AssertNil(err)
		t.Assert(parsed.Scheme, "https")
		t.Assert(parsed.Host, "oss-cn.example.com")
		t.Assert(parsed.EscapedPath(), "/bucket/tenant-a/invoice%201.pdf")
		t.Assert(parsed.Query().Get("OSSAccessKeyId"), "AK")
		t.Assert(parsed.Query().Get("Expires"), "1779012600")
		t.AssertNE(parsed.Query().Get("Signature"), "")
	})
}

func TestDeleteLocalAttachmentObjectOnlyDeletesInsideUploadRoot(t *testing.T) {
	parent := t.TempDir()
	uploadRoot := filepath.Join(parent, "uploads")
	if err := os.MkdirAll(uploadRoot, 0o700); err != nil {
		t.Fatalf("create upload root failed: %v", err)
	}
	path := filepath.Join(uploadRoot, "delete-me.txt")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatalf("write temp file failed: %v", err)
	}
	if err := deleteLocalAttachmentObject(path, uploadRoot); err != nil {
		t.Fatalf("delete local object failed: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("expected file removed, stat error: %v", err)
	}
	if err := deleteLocalAttachmentObject(path, uploadRoot); err != nil {
		t.Fatalf("delete missing local object should be idempotent: %v", err)
	}
}

func TestDeleteLocalAttachmentObjectRejectsOutsideAndTraversalPaths(t *testing.T) {
	parent := t.TempDir()
	uploadRoot := filepath.Join(parent, "uploads")
	if err := os.MkdirAll(uploadRoot, 0o700); err != nil {
		t.Fatalf("create upload root failed: %v", err)
	}
	outside := filepath.Join(parent, "outside.txt")
	if err := os.WriteFile(outside, []byte("keep"), 0o600); err != nil {
		t.Fatalf("write outside file failed: %v", err)
	}

	for _, path := range []string{outside, filepath.Join(uploadRoot, "..", "outside.txt"), uploadRoot} {
		if err := deleteLocalAttachmentObject(path, uploadRoot); err == nil {
			t.Fatalf("expected unsafe local attachment path to be rejected: %s", path)
		}
	}
	if err := deleteLocalAttachmentObject(outside, ""); err == nil {
		t.Fatal("expected empty upload root to be rejected")
	}
	if content, err := os.ReadFile(outside); err != nil || string(content) != "keep" {
		t.Fatalf("outside file was modified: content=%q err=%v", string(content), err)
	}
}

func TestDeleteLocalAttachmentObjectRejectsSymlinkEscape(t *testing.T) {
	parent := t.TempDir()
	uploadRoot := filepath.Join(parent, "uploads")
	outsideDir := filepath.Join(parent, "outside")
	if err := os.MkdirAll(uploadRoot, 0o700); err != nil {
		t.Fatalf("create upload root failed: %v", err)
	}
	if err := os.MkdirAll(outsideDir, 0o700); err != nil {
		t.Fatalf("create outside directory failed: %v", err)
	}
	outside := filepath.Join(outsideDir, "keep.txt")
	if err := os.WriteFile(outside, []byte("keep"), 0o600); err != nil {
		t.Fatalf("write outside file failed: %v", err)
	}
	link := filepath.Join(uploadRoot, "escape")
	if err := os.Symlink(outsideDir, link); err != nil {
		t.Skipf("symlink is unavailable: %v", err)
	}

	if err := deleteLocalAttachmentObject(filepath.Join(link, "keep.txt"), uploadRoot); err == nil {
		t.Fatal("expected symlink escape to be rejected")
	}
	if err := deleteLocalAttachmentObject(filepath.Join(link, "missing.txt"), uploadRoot); err == nil {
		t.Fatal("expected missing target below symlink escape to be rejected")
	}
	if content, err := os.ReadFile(outside); err != nil || string(content) != "keep" {
		t.Fatalf("outside file was modified: content=%q err=%v", string(content), err)
	}
}

func TestAttachmentSignURLRejectsSameTenantRecordOutsideDataScope(t *testing.T) {
	denied := errors.New("same tenant, different department")
	called := false
	service := &sAttachment{
		checkCreatorAccess: func(_ context.Context, _ gdb.TX, tableName, alias string, id int64) error {
			called = true
			if tableName != "sys_attachment" || alias != "a" || id != 42 {
				t.Fatalf("unexpected data-scope target: table=%s alias=%s id=%d", tableName, alias, id)
			}
			return denied
		},
	}
	request := &ghttp.Request{Request: httptest.NewRequest("GET", "/admin/attachment/sign-url?id=42", nil)}
	request.SetCtx(bizctx.WithValues(request.GetCtx(), bizctx.Values{TenantID: "tenant-a"}))

	_, err := service.loadAuthorizedAttachmentSignTargetTx(request.Context(), nil, "tenant-a", 42)
	if !errors.Is(err, denied) {
		t.Fatalf("expected data-scope denial, got %v", err)
	}
	if !called {
		t.Fatal("expected attachment creator data-scope check")
	}
}

func TestOssPresignedURLEncodesSpacesLikeTheOssSDK(t *testing.T) {
	response := url.Values{"response-content-disposition": {`attachment; filename="a b.txt"`}}
	signed, err := buildOssPresignedGetURLWithResponse("https://oss.example.com", "bucket", "a b.txt", "AK", "SK", response, 300, time.Unix(1700000000, 0))
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(signed)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(parsed.RawQuery, "+") {
		t.Fatalf("spaces must be encoded as %%20 so OSS decodes the signed value unchanged: %s", parsed.RawQuery)
	}
	if parsed.Query().Get("response-content-disposition") != response.Get("response-content-disposition") {
		t.Fatalf("response header lost in the signed URL: %s", parsed.RawQuery)
	}
}

// 对象存储的对象键以租户 ID 开头；克隆恢复出来的租户会带着源租户的对象键，删除时不能删到源租户的对象。
func TestObjectStorageDeleteRejectsAnotherTenantsKey(t *testing.T) {
	for _, driver := range []string{"s3", "minio", "oss"} {
		for _, key := range []string{"tenant_a/20260101/1.pdf", "tenant_b/../tenant_a/20260101/1.pdf", "tenant_bb/20260101/1.pdf", "/tenant_b/20260101/1.pdf"} {
			locator := AttachmentObjectLocator{Version: attachmentLocatorVersion, Driver: driver, Endpoint: "https://storage.invalid", Bucket: "bucket", CredentialRef: "credential", Path: key}
			err := deleteAttachmentObjectByLocatorOutsideTransaction(context.Background(), "tenant_b", locator)
			if err == nil || !strings.Contains(err.Error(), "不属于当前租户") {
				t.Fatalf("%s delete of %q from tenant_b must be rejected before any request, got %v", driver, key, err)
			}
		}
	}
}

// 打包下载在临时盘完整生成 zip，全站同时进行的数量有上限，名额用完时直接提示全站繁忙、稍后重试。
func TestAttachmentArchiveSlotsAreBounded(t *testing.T) {
	releases := make([]func(), 0, maxConcurrentAttachmentArchives)
	for index := range maxConcurrentAttachmentArchives {
		tenant := fmt.Sprintf("tenant_%d", index/maxTenantAttachmentArchives)
		release, err := acquireAttachmentArchiveSlot(tenant, int64(index+1))
		if err != nil {
			t.Fatalf("a free slot must be granted, got %v", err)
		}
		releases = append(releases, release)
	}
	if _, err := acquireAttachmentArchiveSlot("tenant_other", 1); err == nil || !strings.Contains(err.Error(), "全站打包下载较多，请稍后重试") {
		t.Fatalf("archives beyond the global limit must be rejected, got %v", err)
	}
	releases[0]()
	releases[0]()
	release, err := acquireAttachmentArchiveSlot("tenant_other", 1)
	if err != nil {
		t.Fatalf("a released slot must be reusable, got %v", err)
	}
	release()
	for _, release := range releases[1:] {
		release()
	}
}

// 每个租户同时最多两个打包下载，一个租户占不满全站名额，其他租户仍能打包。
func TestAttachmentArchiveSlotsArePerTenant(t *testing.T) {
	releases := make([]func(), 0, maxTenantAttachmentArchives+1)
	defer func() {
		for _, release := range releases {
			release()
		}
	}()
	for userID := range int64(maxTenantAttachmentArchives) {
		release, err := acquireAttachmentArchiveSlot("tenant_a", userID+1)
		if err != nil {
			t.Fatalf("archives within the tenant limit must be granted, got %v", err)
		}
		releases = append(releases, release)
	}
	if release, err := acquireAttachmentArchiveSlot("tenant_a", maxTenantAttachmentArchives+1); err == nil || !strings.Contains(err.Error(), "本租户") {
		if release != nil {
			releases = append(releases, release)
		}
		t.Fatalf("a third archive in the same tenant must be rejected as a tenant limit, got %v", err)
	}
	other, err := acquireAttachmentArchiveSlot("tenant_b", 1)
	if err != nil {
		t.Fatalf("another tenant must still get a slot, got %v", err)
	}
	releases = append(releases, other)
}

// 每个账号同一时刻最多一个打包下载；同一用户 ID 在不同租户是不同账号。
func TestAttachmentArchiveSlotIsOnePerAccount(t *testing.T) {
	release, err := acquireAttachmentArchiveSlot("tenant_a", 7)
	if err != nil {
		t.Fatalf("the first archive must be granted, got %v", err)
	}
	if _, err := acquireAttachmentArchiveSlot("tenant_a", 7); err == nil || !strings.Contains(err.Error(), "已有打包下载") {
		t.Fatalf("a second archive by the same account must be rejected, got %v", err)
	}
	other, err := acquireAttachmentArchiveSlot("tenant_b", 7)
	if err != nil {
		t.Fatalf("the same user ID in another tenant is another account, got %v", err)
	}
	other()
	release()
	again, err := acquireAttachmentArchiveSlot("tenant_a", 7)
	if err != nil {
		t.Fatalf("the account can archive again after releasing, got %v", err)
	}
	again()
}
