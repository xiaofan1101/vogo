package objectstore

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"hash/crc64"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeStorage 模拟对象存储：记录收到的请求（域名、路径、查询串、关键请求头），按 S3 / OSS / COS 共用的 XML 格式应答；
// fail 里登记的操作返回指定错误。
type fakeStorage struct {
	mu       sync.Mutex
	requests []fakeRequest
	complete []int
	fail     map[string]fakeFailure
}

type fakeRequest struct {
	Operation, Host, Path string
	Query                 url.Values
	Header                http.Header
}

type fakeFailure struct {
	Status int
	Code   string
}

func operation(r *http.Request) string {
	query := r.URL.Query()
	switch {
	case r.Method == http.MethodPost && query.Has("uploads"):
		return "create"
	case r.Method == http.MethodPut && query.Has("uploadId"):
		return "part"
	case r.Method == http.MethodPost && query.Has("uploadId"):
		return "complete"
	case r.Method == http.MethodDelete && query.Has("uploadId"):
		return "abort"
	case r.Method == http.MethodPut:
		return "put"
	case r.Method == http.MethodHead:
		return "head"
	case r.Method == http.MethodGet:
		return "get"
	case r.Method == http.MethodDelete:
		return "delete"
	}
	return r.Method
}

func (f *fakeStorage) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	op := operation(r)
	f.mu.Lock()
	f.requests = append(f.requests, fakeRequest{Operation: op, Host: r.Host, Path: r.URL.Path, Query: r.URL.Query(), Header: r.Header.Clone()})
	failure, failing := f.fail[op]
	if op == "complete" && !failing {
		var payload struct {
			Parts []struct {
				PartNumber int `xml:"PartNumber"`
			} `xml:"Part"`
		}
		_ = xml.Unmarshal(body, &payload)
		f.complete = f.complete[:0]
		for _, part := range payload.Parts {
			f.complete = append(f.complete, part.PartNumber)
		}
	}
	f.mu.Unlock()
	w.Header().Set("x-amz-request-id", "req-1")
	w.Header().Set("x-oss-request-id", "req-1")
	w.Header().Set("x-cos-request-id", "req-1")
	if failing {
		w.Header().Set("Content-Type", "application/xml")
		w.WriteHeader(failure.Status)
		if r.Method != http.MethodHead {
			_, _ = fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?><Error><Code>%s</Code><Message>rejected by fake</Message><RequestId>req-1</RequestId></Error>`, failure.Code)
		}
		return
	}
	switch op {
	case "create":
		_, _ = io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?><InitiateMultipartUploadResult><Bucket>bucket</Bucket><Key>k</Key><UploadId>upload-1</UploadId></InitiateMultipartUploadResult>`)
	case "part", "put":
		// COS、OSS 返回内容的 CRC64，SDK 默认核对。
		checksum := strconv.FormatUint(crc64.Checksum(body, crc64.MakeTable(crc64.ECMA)), 10)
		w.Header().Set("x-cos-hash-crc64ecma", checksum)
		w.Header().Set("x-oss-hash-crc64ecma", checksum)
		w.Header().Set("ETag", `"etag-`+r.URL.Query().Get("partNumber")+`"`)
	case "complete":
		_, _ = io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?><CompleteMultipartUploadResult><Location>l</Location><Bucket>bucket</Bucket><Key>k</Key><ETag>"done"</ETag></CompleteMultipartUploadResult>`)
	case "head", "get":
		w.Header().Set("Content-Length", "5")
		w.Header().Set("Content-Type", "text/plain")
		w.Header().Set("ETag", `"e"`)
		w.Header().Set("Last-Modified", time.Unix(1_700_000_000, 0).UTC().Format(http.TimeFormat))
		if op == "get" {
			_, _ = io.WriteString(w, "hello")
		}
	case "delete", "abort":
		w.WriteHeader(http.StatusNoContent)
	}
}

func (f *fakeStorage) seen() []fakeRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]fakeRequest(nil), f.requests...)
}

// openFake 用假域名 storage.test 建立客户端，连接固定接到模拟服务：OSS、COS、AWS S3 的地址写成「桶名.域名」，
// 本机地址前面加桶名后解析不了。
func openFake(t *testing.T, driver string, storage *fakeStorage) Store {
	t.Helper()
	server := httptest.NewServer(storage)
	t.Cleanup(server.Close)
	address := server.Listener.Addr().String()
	client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, address)
	}}}
	store, err := Open(context.Background(), Config{
		Driver: driver, Endpoint: "http://storage.test", Bucket: "bucket", Region: "cn-test-1", AccessKey: "ak", SecretKey: "sk",
	}, client)
	if err != nil {
		t.Fatalf("%s open: %v", driver, err)
	}
	return store
}

// 各家 SDK 发出的地址写法：AWS S3、OSS、COS 写成「桶名.域名/对象键」，MinIO、US3（S3 兼容网关）写成「域名/桶名/对象键」。
var wantAddress = map[string]struct{ host, path string }{
	"s3":    {"bucket.storage.test", "/tenant/a b.txt"},
	"oss":   {"bucket.storage.test", "/tenant/a b.txt"},
	"cos":   {"bucket.storage.test", "/tenant/a b.txt"},
	"minio": {"storage.test", "/bucket/tenant/a b.txt"},
	"us3":   {"storage.test", "/bucket/tenant/a b.txt"},
}

const testKey = "tenant/a b.txt"

// 分片上传：开始 → 乱序上传分片 → 完成时按编号升序列出；每个请求都发到各家要求的地址。
func TestMultipartUploadRoundTripForEveryDriver(t *testing.T) {
	for _, driver := range Drivers {
		t.Run(driver, func(t *testing.T) {
			storage := &fakeStorage{}
			store := openFake(t, driver, storage)
			ctx := context.Background()
			uploadID, err := store.CreateMultipart(ctx, testKey, "text/plain")
			if err != nil || uploadID != "upload-1" {
				t.Fatalf("create = %q, %v", uploadID, err)
			}
			var parts []Part
			for _, number := range []int{2, 1} {
				etag, err := store.UploadPart(ctx, testKey, uploadID, number, strings.NewReader("part"), 4)
				if err != nil || etag == "" {
					t.Fatalf("part %d = %q, %v", number, etag, err)
				}
				parts = append(parts, Part{Number: number, ETag: etag})
			}
			if err := store.CompleteMultipart(ctx, testKey, uploadID, parts); err != nil {
				t.Fatalf("complete: %v", err)
			}
			if fmt.Sprint(storage.complete) != "[1 2]" {
				t.Fatalf("complete must list parts in ascending order, got %v", storage.complete)
			}
			want := wantAddress[driver]
			for _, request := range storage.seen() {
				if request.Host != want.host || request.Path != want.path {
					t.Fatalf("%s %s went to %s%s, want %s%s", driver, request.Operation, request.Host, request.Path, want.host, want.path)
				}
			}
		})
	}
}

// 读写、查大小、删除走同一个地址；AWS SDK 不加 CRC32 尾部校验（S3 兼容的存储大多不支持）。
func TestObjectReadWriteForEveryDriver(t *testing.T) {
	for _, driver := range Drivers {
		t.Run(driver, func(t *testing.T) {
			storage := &fakeStorage{}
			store := openFake(t, driver, storage)
			ctx := context.Background()
			if err := store.Put(ctx, testKey, bytes.NewReader([]byte("hello")), 5, "text/plain"); err != nil {
				t.Fatalf("put: %v", err)
			}
			if size, err := store.Head(ctx, testKey); err != nil || size != 5 {
				t.Fatalf("head = %d, %v", size, err)
			}
			body, size, err := store.Get(ctx, testKey)
			if err != nil {
				t.Fatalf("get: %v", err)
			}
			content, _ := io.ReadAll(body)
			_ = body.Close()
			if string(content) != "hello" || size != 5 {
				t.Fatalf("get = %q (%d)", content, size)
			}
			if err := store.Delete(ctx, testKey); err != nil {
				t.Fatalf("delete: %v", err)
			}
			for _, request := range storage.seen() {
				if request.Operation == "put" && (request.Header.Get("X-Amz-Trailer") != "" || strings.Contains(request.Header.Get("Content-Encoding"), "aws-chunked") && driver != "minio") {
					t.Fatalf("%s put must not send a trailing checksum: %v", driver, request.Header)
				}
			}
		})
	}
}

// 存储的错误转成统一的结果：对象不存在、分片上传不存在；删除已不存在的对象和放弃已不存在的分片上传视为成功；
// 其他拒绝带上状态码、错误码和说明。
func TestStorageErrorsAreTranslatedForEveryDriver(t *testing.T) {
	ctx := context.Background()
	for _, driver := range Drivers {
		t.Run(driver, func(t *testing.T) {
			missing := openFake(t, driver, &fakeStorage{fail: map[string]fakeFailure{
				"head": {http.StatusNotFound, "NoSuchKey"}, "get": {http.StatusNotFound, "NoSuchKey"},
				"delete": {http.StatusNotFound, "NoSuchKey"}, "complete": {http.StatusNotFound, "NoSuchUpload"}, "abort": {http.StatusNotFound, "NoSuchUpload"},
			}})
			if _, err := missing.Head(ctx, testKey); !errors.Is(err, ErrNotFound) {
				t.Fatalf("head of a missing object = %v, want ErrNotFound", err)
			}
			if _, _, err := missing.Get(ctx, testKey); !errors.Is(err, ErrNotFound) {
				t.Fatalf("get of a missing object = %v, want ErrNotFound", err)
			}
			if err := missing.Delete(ctx, testKey); err != nil {
				t.Fatalf("deleting a missing object must succeed, got %v", err)
			}
			if err := missing.CompleteMultipart(ctx, testKey, "upload-1", []Part{{Number: 1, ETag: "e"}}); !errors.Is(err, ErrUploadNotFound) {
				t.Fatalf("completing a missing upload = %v, want ErrUploadNotFound", err)
			}
			if err := missing.AbortMultipart(ctx, testKey, "upload-1"); err != nil {
				t.Fatalf("aborting a missing upload must succeed, got %v", err)
			}
			denied := openFake(t, driver, &fakeStorage{fail: map[string]fakeFailure{"put": {http.StatusForbidden, "AccessDenied"}}})
			err := denied.Put(ctx, testKey, bytes.NewReader([]byte("hello")), 5, "text/plain")
			var rejected *ServiceError
			if !errors.As(err, &rejected) || rejected.Status != http.StatusForbidden || rejected.Code != "AccessDenied" || rejected.Message != "rejected by fake" {
				t.Fatalf("a rejected put = %#v (%v), want 403 AccessDenied", rejected, err)
			}
		})
	}
}

// 限时下载地址带上响应的下载方式和内容类型，并有签名；地址写法与请求一致。
func TestPresignedDownloadCarriesResponseOverridesForEveryDriver(t *testing.T) {
	signatureParam := map[string]string{"s3": "X-Amz-Signature", "us3": "X-Amz-Signature", "minio": "X-Amz-Signature", "oss": "x-oss-signature", "cos": "q-signature"}
	options := PresignOptions{ContentDisposition: `attachment; filename*=utf-8''%E6%8A%A5%E5%91%8A.pdf`, ContentType: "application/octet-stream"}
	for _, driver := range Drivers {
		t.Run(driver, func(t *testing.T) {
			store := openFake(t, driver, &fakeStorage{})
			signed, err := store.PresignGet(context.Background(), testKey, 5*time.Minute, options)
			if err != nil {
				t.Fatal(err)
			}
			parsed, err := url.Parse(signed)
			if err != nil {
				t.Fatal(err)
			}
			query := parsed.Query()
			want := wantAddress[driver]
			if parsed.Host != want.host || parsed.Path != want.path {
				t.Fatalf("presigned URL %s, want %s%s", signed, want.host, want.path)
			}
			if query.Get("response-content-disposition") != options.ContentDisposition || query.Get("response-content-type") != options.ContentType {
				t.Fatalf("presigned URL must carry the response overrides: %s", signed)
			}
			if !strings.Contains(strings.ToLower(parsed.RawQuery), strings.ToLower(signatureParam[driver])) {
				t.Fatalf("presigned URL must be signed with %s: %s", signatureParam[driver], signed)
			}
		})
	}
}

// 配置规则：OSS、COS、US3 必须填密钥；OSS、COS 必须填地域；US3 一次上传最大 1 GB；不认识的驱动报错。
func TestDriverRulesAndOpenValidation(t *testing.T) {
	for _, driver := range []string{"oss", "cos", "us3"} {
		if !Rules(driver).KeysRequired {
			t.Errorf("%s must require keys", driver)
		}
		if _, err := Open(context.Background(), Config{Driver: driver, Endpoint: "https://e.test", Bucket: "b", Region: "r"}, http.DefaultClient); err == nil {
			t.Errorf("%s without keys must not open", driver)
		}
	}
	if !Rules("oss").RegionRequired || !Rules("cos").RegionRequired || Rules("us3").RegionRequired || Rules("s3").KeysRequired {
		t.Error("unexpected region or key rules")
	}
	if MaxSinglePut("us3") != 1<<30 || MaxSinglePut("s3") != 5<<30 || MaxSinglePut("unknown") != 5<<30 {
		t.Error("unexpected single put limits")
	}
	if _, err := Open(context.Background(), Config{Driver: "ftp", Endpoint: "https://e.test", Bucket: "b"}, http.DefaultClient); !errors.Is(err, ErrUnsupportedDriver) {
		t.Errorf("unknown driver = %v, want ErrUnsupportedDriver", err)
	}
	if IsDriver("local") || !IsDriver(" COS ") {
		t.Error("IsDriver must know only object storage drivers")
	}
}
