package system

import (
	"context"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeMultipartStore 模拟对象存储的分片上传接口，记录收到的请求。
type fakeMultipartStore struct {
	mu        sync.Mutex
	requests  []string
	parts     map[int]string
	completed []completeMultipartUploadPart
	// completeBody 非空时完成请求返回 200 和这个响应体（S3 会这样报错）。
	completeBody string
	missing      bool
	objectSize   int64
}

func (f *fakeMultipartStore) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, r.Method+" "+r.URL.RawQuery)
	if r.Header.Get("Authorization") == "" {
		http.Error(w, "unsigned", http.StatusForbidden)
		return
	}
	query := r.URL.Query()
	switch {
	case r.Method == http.MethodPost && query.Has("uploads"):
		_, _ = io.WriteString(w, `<?xml version="1.0"?><InitiateMultipartUploadResult><Bucket>b</Bucket><Key>k</Key><UploadId>upload-1</UploadId></InitiateMultipartUploadResult>`)
	case r.Method == http.MethodPut && query.Get("uploadId") != "":
		body, _ := io.ReadAll(r.Body)
		number := len(f.parts) + 1
		if f.parts == nil {
			f.parts = map[int]string{}
		}
		f.parts[number] = string(body)
		w.Header().Set("ETag", `"etag-`+query.Get("partNumber")+`"`)
	case r.Method == http.MethodPost && query.Get("uploadId") != "":
		if f.missing {
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `<Error><Code>NoSuchUpload</Code></Error>`)
			return
		}
		var payload completeMultipartUploadBody
		body, _ := io.ReadAll(r.Body)
		if err := xml.Unmarshal(body, &payload); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		f.completed = payload.Parts
		_, _ = io.WriteString(w, f.completeBody)
	case r.Method == http.MethodDelete:
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `<Error><Code>NoSuchUpload</Code></Error>`)
	case r.Method == http.MethodHead:
		if f.objectSize == 0 {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Length", "11")
		w.WriteHeader(http.StatusOK)
	default:
		http.Error(w, "unexpected", http.StatusBadRequest)
	}
}

func newFakeMultipartClient(t *testing.T, driver string, store *fakeMultipartStore) objectMultipartClient {
	t.Helper()
	server := httptest.NewServer(store)
	t.Cleanup(server.Close)
	return objectMultipartClient{
		locator: AttachmentObjectLocator{Driver: driver, Endpoint: server.URL, Bucket: "bucket", Region: "us-east-1", Path: "tenant_a/20261207/1.txt"},
		creds:   s3Credentials{AccessKey: "ak", SecretKey: "sk"},
		client:  server.Client(),
		now:     func() time.Time { return time.Unix(1_700_000_000, 0) },
	}
}

// 分片上传按 开始 → 逐片上传 → 按编号顺序完成 的顺序请求对象存储，S3 和 OSS 走同样的接口。
func TestObjectMultipartUploadRoundTrip(t *testing.T) {
	for _, driver := range []string{"minio", "oss"} {
		t.Run(driver, func(t *testing.T) {
			store := &fakeMultipartStore{}
			client := newFakeMultipartClient(t, driver, store)
			ctx := context.Background()

			uploadID, err := client.Create(ctx, "text/plain")
			if err != nil || uploadID != "upload-1" {
				t.Fatalf("create must return the upload id, got %q err=%v", uploadID, err)
			}
			etags := map[int]string{}
			for _, number := range []int{2, 1} {
				etag, err := client.UploadPart(ctx, uploadID, number, strings.NewReader("part"), 4, emptyPayloadSHA256)
				if err != nil {
					t.Fatalf("upload part %d: %v", number, err)
				}
				etags[number] = etag
			}
			if err := client.Complete(ctx, uploadID, []objectPart{{Number: 2, ETag: etags[2]}, {Number: 1, ETag: etags[1]}}); err != nil {
				t.Fatalf("complete: %v", err)
			}
			if len(store.completed) != 2 || store.completed[0].PartNumber != 1 || store.completed[0].ETag != `"etag-1"` || store.completed[1].PartNumber != 2 {
				t.Fatalf("complete must list parts in ascending order with their ETags, got %+v", store.completed)
			}
			if store.requests[0] != "POST uploads" || store.requests[1] != "PUT partNumber=2&uploadId=upload-1" {
				t.Fatalf("unexpected request sequence %v", store.requests)
			}
		})
	}
}

// S3 的完成请求可能返回 200 但响应体是错误；不能当作成功。完成请求重试时对象存储已没有这次上传，返回专门的错误。
func TestObjectMultipartCompleteDetectsFailures(t *testing.T) {
	ctx := context.Background()
	store := &fakeMultipartStore{completeBody: `<Error><Code>InternalError</Code></Error>`}
	if err := newFakeMultipartClient(t, "s3", store).Complete(ctx, "upload-1", []objectPart{{Number: 1, ETag: "e"}}); err == nil {
		t.Fatal("a 200 response carrying an error must fail the merge")
	}
	missing := &fakeMultipartStore{missing: true}
	if err := newFakeMultipartClient(t, "s3", missing).Complete(ctx, "upload-1", []objectPart{{Number: 1, ETag: "e"}}); !errors.Is(err, errObjectMultipartUploadMissing) {
		t.Fatalf("a missing upload must be reported as such, got %v", err)
	}
}

// 放弃已经不存在的分片上传视为成功；查不到最终对象时报告不存在。
func TestObjectMultipartAbortAndHeadTolerateMissingObjects(t *testing.T) {
	ctx := context.Background()
	client := newFakeMultipartClient(t, "s3", &fakeMultipartStore{})
	if err := client.Abort(ctx, "upload-1"); err != nil {
		t.Fatalf("aborting a finished or missing upload must succeed, got %v", err)
	}
	if _, exists, err := client.ObjectSize(ctx); err != nil || exists {
		t.Fatalf("a missing object must be reported as absent, exists=%v err=%v", exists, err)
	}
	size, exists, err := newFakeMultipartClient(t, "s3", &fakeMultipartStore{objectSize: 11}).ObjectSize(ctx)
	if err != nil || !exists || size != 11 {
		t.Fatalf("an existing object must report its size, size=%d exists=%v err=%v", size, exists, err)
	}
}

// S3 签名第 4 版的规范查询串：按名称排序、RFC 3986 编码，没有值的参数写成 name=。
func TestS3CanonicalQuery(t *testing.T) {
	for raw, want := range map[string]string{
		"":                              "",
		"uploads":                       "uploads=",
		"uploadId=a%20b+c&partNumber=2": "partNumber=2&uploadId=a%20b%20c",
		"Param2=value2&Param1=value1":   "Param1=value1&Param2=value2",
		"uploadId=x~y_z.-":              "uploadId=x~y_z.-",
	} {
		if got := s3CanonicalQuery(raw); got != want {
			t.Errorf("s3CanonicalQuery(%q) = %q, want %q", raw, got, want)
		}
	}
}

// OSS 签名的资源串要带上分片上传的子资源，按名称排序，值不编码。
func TestOssSignedSubresources(t *testing.T) {
	for _, test := range []struct {
		query url.Values
		want  string
	}{
		{url.Values{}, ""},
		{url.Values{"uploads": {""}}, "?uploads"},
		{url.Values{"uploadId": {"0004B9"}, "partNumber": {"3"}}, "?partNumber=3&uploadId=0004B9"},
		{url.Values{"response-content-type": {"text/plain"}}, ""},
	} {
		if got := ossSignedSubresources(test.query); got != test.want {
			t.Errorf("ossSignedSubresources(%v) = %q, want %q", test.query, got, test.want)
		}
	}
	request := httptest.NewRequest(http.MethodPut, "https://oss.example.com/bucket/key?partNumber=1&uploadId=abc", nil)
	SignOssRequest(request, "bucket", "key", "", "Thu, 01 Jan 2026 00:00:00 GMT", "ak", "sk")
	plain := httptest.NewRequest(http.MethodPut, "https://oss.example.com/bucket/key", nil)
	SignOssRequest(plain, "bucket", "key", "", "Thu, 01 Jan 2026 00:00:00 GMT", "ak", "sk")
	if request.Header.Get("Authorization") == plain.Header.Get("Authorization") || !strings.HasPrefix(request.Header.Get("Authorization"), "OSS ak:") {
		t.Fatal("the part upload signature must cover the uploadId and partNumber subresources")
	}
}

// 本地分片按序号依次读出，同一时间只打开一个文件。
func TestChunkFilesReaderConcatenatesInOrder(t *testing.T) {
	dir := t.TempDir()
	locator := AttachmentObjectLocator{Driver: "local", LocalRoot: dir}
	for index, content := range []string{"hello ", "chunked ", "world"} {
		temp, target, err := writeLocalChunk(locator, "tenant_a", 7, index, strings.NewReader(content), int64(len(content)))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(temp, target); err != nil {
			t.Fatal(err)
		}
	}
	chunkDir, err := localChunkDir(locator, "tenant_a", 7)
	if err != nil {
		t.Fatal(err)
	}
	reader := &chunkFilesReader{paths: []string{localChunkPath(chunkDir, 0), localChunkPath(chunkDir, 1), localChunkPath(chunkDir, 2)}}
	data, err := io.ReadAll(reader)
	if err != nil || string(data) != "hello chunked world" {
		t.Fatalf("chunks must be read in order, got %q err=%v", data, err)
	}
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
}

// 失败分类：文件或配置不合格不能重试，存储、网络、扫描服务暂时不可用可以重试合并。
func TestChunkMergeFailureClassification(t *testing.T) {
	for _, permanent := range []error{errUploadInfected, errUploadScanTooLarge, errAttachmentUploadReclaimed, errChunkPartsLost} {
		if !chunkMergeFailurePermanent(permanent) {
			t.Errorf("%v must not be retried", permanent)
		}
	}
	for _, transient := range []error{errUploadScanUnavailable, errors.New("connection reset"), errObjectMultipartUploadMissing} {
		if chunkMergeFailurePermanent(transient) {
			t.Errorf("%v must be retryable", transient)
		}
	}
}
