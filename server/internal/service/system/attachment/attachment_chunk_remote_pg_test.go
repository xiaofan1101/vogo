package attachment

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"slices"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/dao"
	"vogo/internal/library/objectstore"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// memoryObjectStore 是内存里的对象存储，代替 S3 兼容存储的 SDK 客户端：对象和进行中的分片上传都放在 map 里，
// 并按顺序记下开始和放弃的分片上传，供测试核对。
type memoryObjectStore struct {
	mu      sync.Mutex
	objects map[string][]byte
	uploads map[string]map[int][]byte
	created []string
	aborted []string
}

func newMemoryObjectStore() *memoryObjectStore {
	return &memoryObjectStore{objects: map[string][]byte{}, uploads: map[string]map[int][]byte{}}
}

func (s *memoryObjectStore) Put(_ context.Context, key string, body io.ReadSeeker, _ int64, _ string) error {
	content, err := io.ReadAll(body)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.objects[key] = content
	return nil
}

func (s *memoryObjectStore) Get(_ context.Context, key string) (io.ReadCloser, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	content, ok := s.objects[key]
	if !ok {
		return nil, 0, objectstore.ErrNotFound
	}
	return io.NopCloser(bytes.NewReader(content)), int64(len(content)), nil
}

func (s *memoryObjectStore) Head(_ context.Context, key string) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	content, ok := s.objects[key]
	if !ok {
		return 0, objectstore.ErrNotFound
	}
	return int64(len(content)), nil
}

func (s *memoryObjectStore) Delete(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.objects, key)
	return nil
}

func (s *memoryObjectStore) PresignGet(_ context.Context, key string, _ time.Duration, _ objectstore.PresignOptions) (string, error) {
	return "https://objects.example.invalid/" + key, nil
}

func (s *memoryObjectStore) CreateMultipart(_ context.Context, key, _ string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	uploadID := fmt.Sprintf("memory-upload-%d", len(s.created)+1)
	s.created = append(s.created, uploadID)
	s.uploads[uploadID] = map[int][]byte{}
	return uploadID, nil
}

func (s *memoryObjectStore) UploadPart(_ context.Context, _ string, uploadID string, number int, body io.ReadSeeker, _ int64) (string, error) {
	content, err := io.ReadAll(body)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	parts, ok := s.uploads[uploadID]
	if !ok {
		return "", objectstore.ErrUploadNotFound
	}
	parts[number] = content
	return fmt.Sprintf("etag-%d", number), nil
}

func (s *memoryObjectStore) CompleteMultipart(_ context.Context, key, uploadID string, parts []objectstore.Part) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	uploaded, ok := s.uploads[uploadID]
	if !ok {
		return objectstore.ErrUploadNotFound
	}
	numbers := make([]int, 0, len(parts))
	for _, part := range parts {
		numbers = append(numbers, part.Number)
	}
	sort.Ints(numbers)
	var content []byte
	for _, number := range numbers {
		content = append(content, uploaded[number]...)
	}
	s.objects[key] = content
	delete(s.uploads, uploadID)
	return nil
}

func (s *memoryObjectStore) AbortMultipart(_ context.Context, _ string, uploadID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.aborted = append(s.aborted, uploadID)
	delete(s.uploads, uploadID)
	return nil
}

func (s *memoryObjectStore) abortedUploads() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.aborted)
}

// 远端已拼好完整对象，读取时仍返回原始元数据，但本次响应的正文不可靠。
type interruptedScanStore struct {
	*memoryObjectStore
	mode         string
	blocked      *stalledScanBody
	openCanceled bool
}

type stalledScanBody struct {
	closed       chan struct{}
	readCanceled bool
}

func (b *stalledScanBody) Read([]byte) (int, error) {
	select {
	case <-b.closed:
		b.readCanceled = true
		return 0, io.ErrClosedPipe
	case <-time.After(2 * time.Second):
		// 超时中止回归时也让测试能够结束。
		return 0, io.EOF
	}
}

func (b *stalledScanBody) Close() error {
	close(b.closed)
	return nil
}

func (s *interruptedScanStore) Get(ctx context.Context, key string) (io.ReadCloser, int64, error) {
	size, err := s.Head(ctx, key)
	if err != nil {
		return nil, 0, err
	}
	switch s.mode {
	case "short":
		return io.NopCloser(bytes.NewReader(make([]byte, size-1))), size, nil
	case "long":
		return io.NopCloser(bytes.NewReader(make([]byte, size+1))), size, nil
	case "open timeout":
		select {
		case <-ctx.Done():
			s.openCanceled = true
			return nil, 0, ctx.Err()
		case <-time.After(2 * time.Second):
			return s.memoryObjectStore.Get(ctx, key)
		}
	case "read timeout":
		s.blocked = &stalledScanBody{closed: make(chan struct{})}
		return s.blocked, size, nil
	}
	return s.memoryObjectStore.Get(ctx, key)
}

func TestRemoteChunkScanMustReadEntireObjectBeforeRegistrationPostgres(t *testing.T) {
	for _, mode := range []string{"short", "long", "open timeout", "read timeout"} {
		t.Run(mode, func(t *testing.T) {
			tenantID, userID := chunkTestTenant(t)
			ctx := chunkTestContext(tenantID, userID)
			scanner := &fakeUploadScanner{timeout: 300 * time.Millisecond}
			service := chunkTestService(scanner, nil)
			store := &interruptedScanStore{memoryObjectStore: newMemoryObjectStore(), mode: mode}
			service.newObjectStore = func(context.Context, AttachmentObjectLocator) (objectstore.Store, error) { return store, nil }
			content := []byte("full remote document")
			state, err := service.StartChunkUpload(ctx, chunkStartInput("remote.txt", content))
			if err != nil {
				t.Fatal(err)
			}
			row := loadChunkRow(t, tenantID, state.UploadID)
			locator := AttachmentObjectLocator{Driver: "s3", Path: fmt.Sprintf("%s/2026/12/%d.txt", tenantID, row.AttachmentId), Endpoint: "https://s3.example.invalid", Bucket: "vogo", Region: "us-east-1", CredentialRef: "memory-store"}
			snapshot, err := EncodeAttachmentObjectLocator(locator)
			if err != nil {
				t.Fatal(err)
			}
			if err := WithAttachmentTenantTransaction(ctx, tenantID, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
				_, err := dao.SysAttachmentChunkUpload.Ctx(ctx).TX(tx).Where(do.SysAttachmentChunkUpload{TenantId: tenantID, Id: state.UploadID}).
					Data(do.SysAttachmentChunkUpload{Locator: snapshot}).Update()
				return err
			}); err != nil {
				t.Fatal(err)
			}
			uploadChunks(t, ctx, service, state.UploadID, content, 0)
			// 占用其余名额，只有本次扫描超时后正确释放，下一次才能重试。
			for range 3 {
				release, err := uploadScanSlots.Acquire(tenantID, "")
				if err != nil {
					t.Fatal(err)
				}
				defer release()
			}
			retry, err := service.CompleteChunkUpload(ctx, state.UploadID)
			if err != nil {
				t.Fatal(err)
			}
			if retry.Status != chunkUploadStatusUploading || retry.AttachmentID != 0 || retry.Error != "文件安全扫描暂不可用，请稍后重试" {
				t.Fatalf("incomplete scan must fail promptly and keep the upload retryable, got %+v", retry)
			}
			if mode == "open timeout" && !store.openCanceled || mode == "read timeout" && (store.blocked == nil || !store.blocked.readCanceled) {
				t.Fatal("scan deadline did not interrupt the object request")
			}
			if count, err := countAttachments(ctx, tenantID, row.AttachmentId); err != nil || count != 0 {
				t.Fatalf("incomplete scan registered %d attachments: %v", count, err)
			}
			if link, err := service.SignUrlForTenant(ctx, tenantID, row.AttachmentId); link != nil || bizfixture.ExpectClientError(err, "attachment.not_found") != nil {
				t.Fatalf("unexpected link before complete scan: %v, err=%v", link, err)
			}
			store.mode = ""
			scanner.scanned = nil
			done, err := service.CompleteChunkUpload(ctx, state.UploadID)
			if err != nil || done.Status != chunkUploadStatusDone || done.AttachmentID != row.AttachmentId || len(scanner.scanned) != 1 || !bytes.Equal(scanner.scanned[0], content) {
				t.Fatalf("retry must scan and register the complete object exactly once: %+v err=%v", done, err)
			}
		})
	}
}

// insertRemoteChunkUpload 在已提交的测试租户里插一条还没有 UploadId 的 S3 分片上传记录，返回记录编号；数据随租户分区删除。
func insertRemoteChunkUpload(t *testing.T, tenantID, status string, locator AttachmentObjectLocator) int64 {
	t.Helper()
	snapshot, err := EncodeAttachmentObjectLocator(locator)
	if err != nil {
		t.Fatal(err)
	}
	id := snowflake.GenID()
	if _, err := g.DB().Exec(context.Background(), `INSERT INTO shared.sys_attachment_chunk_upload
		(id, tenant_id, created_by, file_name, file_size, head_sha256, chunk_size, chunk_count, storage_config_id, attachment_id, locator, status, oper_log_id)
		VALUES ($1, $2, 1, $3, 16, repeat('0', 64), 8, 2, 1, $4, $5, $6, 1)`, id, tenantID, fmt.Sprintf("big-%d.bin", id), snowflake.GenID(), snapshot, status); err != nil {
		t.Fatal(err)
	}
	return id
}

// 存在对象存储里的大文件，收到第 0 片时在对象存储开始分片上传，并以「还没有 UploadId、仍在上传中」为条件登记 UploadId
// 和识别出的类型。两个第 0 片同时到达时，晚登记的一方改用已登记的 UploadId、放弃自己开始的那个；上传已经不在上传中
// （开始合并或已结束）时报 upload.chunk_upload_closed，也放弃自己开始的上传。防的是同一个文件在对象存储留下没人
// 收尾的分片上传（一直占空间、计费），或两片各自传到不同的上传里，合并时缺片。
func TestRemoteChunkUploadRegistersOneMultipartUploadPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := context.Background()
	store := newMemoryObjectStore()
	service := attachmentServiceWithScanner(nil, nil)
	service.newObjectStore = func(context.Context, AttachmentObjectLocator) (objectstore.Store, error) { return store, nil }
	locator := AttachmentObjectLocator{Driver: "s3", Path: tenantID + "/2026/12/big.bin", Endpoint: "https://s3.example.invalid", Bucket: "vogo", Region: "us-east-1", CredentialRef: "memory-store"}
	registered := func(id int64) string {
		t.Helper()
		value, err := g.DB().GetValue(ctx, "SELECT remote_upload_id FROM shared.sys_attachment_chunk_upload WHERE tenant_id=$1 AND id=$2", tenantID, id)
		if err != nil {
			t.Fatal(err)
		}
		return value.String()
	}

	first := insertRemoteChunkUpload(t, tenantID, chunkUploadStatusUploading, locator)
	row := loadChunkRow(t, tenantID, first)
	uploadID, err := service.startRemoteChunkUpload(ctx, row, locator, "image/png")
	if err != nil {
		t.Fatal(err)
	}
	mimeType, err := g.DB().GetValue(ctx, "SELECT mime_type FROM shared.sys_attachment_chunk_upload WHERE tenant_id=$1 AND id=$2", tenantID, first)
	if err != nil {
		t.Fatal(err)
	}
	if uploadID != "memory-upload-1" || registered(first) != uploadID || mimeType.String() != "image/png" || len(store.abortedUploads()) != 0 {
		t.Fatalf("starting the upload returned %q, registered %q with type %q, aborted %v; want memory-upload-1 registered as image/png",
			uploadID, registered(first), mimeType.String(), store.abortedUploads())
	}

	// 另一个第 0 片先登记了 UploadId：内存里的旧行还没有 UploadId，再开始一次要改用已登记的那个。
	if _, err := g.DB().Exec(ctx, "UPDATE shared.sys_attachment_chunk_upload SET remote_upload_id='registered-by-other' WHERE tenant_id=$1 AND id=$2", tenantID, first); err != nil {
		t.Fatal(err)
	}
	uploadID, err = service.startRemoteChunkUpload(ctx, row, locator, "image/png")
	if err != nil {
		t.Fatal(err)
	}
	if uploadID != "registered-by-other" || registered(first) != "registered-by-other" || !slices.Equal(store.abortedUploads(), []string{"memory-upload-2"}) {
		t.Fatalf("losing the registration race returned %q (registered %q, aborted %v), want the registered upload and our own aborted",
			uploadID, registered(first), store.abortedUploads())
	}

	merging := insertRemoteChunkUpload(t, tenantID, chunkUploadStatusMerging, locator)
	_, err = service.startRemoteChunkUpload(ctx, loadChunkRow(t, tenantID, merging), locator, "image/png")
	if err := bizfixture.ExpectClientError(err, "upload.chunk_upload_closed"); err != nil {
		t.Fatalf("starting an upload that is already merging: %v", err)
	}
	if registered(merging) != "" || !slices.Equal(store.abortedUploads(), []string{"memory-upload-2", "memory-upload-3"}) {
		t.Fatalf("a closed upload registered %q and aborted %v, want nothing registered and the new upload aborted", registered(merging), store.abortedUploads())
	}
}
