package attachment

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime/multipart"
	"path/filepath"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/test/gtest"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/antivirus"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/uploadtest"
	"vogo/utility/snowflake"
)

// fakeUploadScanner 代替 clamd：记录收到的文件内容，返回预设的结论。
type fakeUploadScanner struct {
	verdict antivirus.Verdict
	err     error
	scanned [][]byte
}

func (f *fakeUploadScanner) Scan(_ context.Context, reader io.Reader, _ int64) (antivirus.Verdict, error) {
	content, err := io.ReadAll(reader)
	if err != nil {
		return antivirus.Verdict{}, err
	}
	f.scanned = append(f.scanned, content)
	return f.verdict, f.err
}

func attachmentServiceWithScanner(scanner antivirus.Scanner, factoryErr error) *Service {
	return &Service{tenantRuntimeSvc: Default().tenantRuntimeSvc, configSvc: Default().configSvc,
		checkCreatorAccess: systemaccess.CheckCreatorDataScopeAccessTx,
		uploadScanner: func(context.Context) (antivirus.Scanner, error) {
			return scanner, factoryErr
		},
	}
}

func memoryUploadSource(name string, content []byte) AttachmentUploadSource {
	return AttachmentUploadSource{
		Name: name, Size: int64(len(content)),
		Open: func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(content)), nil },
	}
}

// assertClientError 检查错误会原样展示给用户，并带有期望的错误码。
func assertClientError(t *testing.T, err error, code int, message string) {
	t.Helper()
	_, shown, ok := inputerror.ClientText(context.Background(), err)
	if !ok || shown != message || gerror.Code(err).Code() != code {
		t.Fatalf("want client error %d %q, got code=%d shown=%q ok=%v err=%v", code, message, gerror.Code(err).Code(), shown, ok, err)
	}
}

func TestScanUploadedSourceMapsScanResultsToUserMessages(t *testing.T) {
	ctx := context.Background()
	content := []byte("uploaded content")
	cases := []struct {
		name    string
		scanner *fakeUploadScanner
		code    int
		message string
	}{
		{"infected", &fakeUploadScanner{verdict: antivirus.Verdict{Infected: true, Signature: "Test.Signature"}}, consts.CodeParamInvalid, "文件包含病毒或恶意内容，已拒绝上传"},
		{"clamd unavailable or timed out", &fakeUploadScanner{err: fmt.Errorf("%w: 连接 clamd 失败", antivirus.ErrUnavailable)}, gcode.CodeServerBusy.Code(), "文件安全扫描暂不可用，请稍后重试"},
		{"file above the scan limit", &fakeUploadScanner{err: antivirus.ErrTooLarge}, consts.CodeParamInvalid, "文件超过安全扫描大小上限"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := attachmentServiceWithScanner(tc.scanner, nil).scanUploadedSource(ctx, memoryUploadSource("report.pdf", content))

			assertClientError(t, err, tc.code, tc.message)
			if len(tc.scanner.scanned) != 1 || !bytes.Equal(tc.scanner.scanned[0], content) {
				t.Fatalf("the scanner must receive the uploaded content, got %q", tc.scanner.scanned)
			}
		})
	}

	clean := &fakeUploadScanner{}
	if err := attachmentServiceWithScanner(clean, nil).scanUploadedSource(ctx, memoryUploadSource("report.pdf", content)); err != nil || len(clean.scanned) != 1 {
		t.Fatalf("a clean file must pass after one scan, err=%v scans=%d", err, len(clean.scanned))
	}
}

func TestScanUploadedSourceFailsClosedWhenConfigurationIsInvalid(t *testing.T) {
	err := attachmentServiceWithScanner(nil, errors.New("upload.antivirus.address 必须是 host:port")).
		scanUploadedSource(context.Background(), memoryUploadSource("report.pdf", []byte("x")))

	assertClientError(t, err, gcode.CodeServerBusy.Code(), "文件安全扫描暂不可用，请稍后重试")
}

func TestScanUploadedSourceSkipsDisabledScanningAndServerFiles(t *testing.T) {
	ctx := context.Background()
	if err := attachmentServiceWithScanner(nil, nil).scanUploadedSource(ctx, memoryUploadSource("report.pdf", []byte("x"))); err != nil {
		t.Fatalf("disabled scanning must accept uploads unchanged: %v", err)
	}

	scanner := &fakeUploadScanner{verdict: antivirus.Verdict{Infected: true, Signature: "Test.Signature"}}
	service := attachmentServiceWithScanner(scanner, nil)
	generated := memoryUploadSource("export.csv", []byte("id\n1\n"))
	generated.GeneratedByServer = true
	relocated := memoryUploadSource("old.pdf", []byte("x"))
	relocated.Relocating = true
	for _, source := range []AttachmentUploadSource{generated, relocated} {
		if err := service.scanUploadedSource(ctx, source); err != nil {
			t.Fatalf("server generated or relocated files must not be scanned: %v", err)
		}
	}
	if len(scanner.scanned) != 0 {
		t.Fatalf("the scanner must not be called for server files, got %d scans", len(scanner.scanned))
	}
}

// 上传入口：clamd 判定感染时 Upload 返回病毒提示，文件不写入存储，也不留下附件记录或上传中的补偿记录。
func TestUploadRejectsInfectedFileWithoutWritingStoragePostgres(t *testing.T) {
	root := t.TempDir()
	name := fmt.Sprintf("infected-%d.txt", snowflake.GenID())
	content := []byte("pretend malware content")
	var file *multipart.FileHeader
	gtest.C(t, func(gt *gtest.T) { file = uploadtest.File(gt, name, content) })
	scanner := &fakeUploadScanner{verdict: antivirus.Verdict{Infected: true, Signature: "Test.Signature"}}

	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		// 默认存储指向本测试的临时目录（事务结束时回滚），用来确认没有文件落盘。
		if _, err := pgmodel.PublicTX(ctx, tx, dao.SysStorageConfig).Where(do.SysStorageConfig{IsDefault: true}).
			Data(do.SysStorageConfig{Driver: "local", LocalPath: root, SecretCipher: ""}).Update(); err != nil {
			return err
		}
		queueBefore, err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Where(do.SysAttachmentDeleteQueue{TenantId: consts.DefaultTenantId}).Count()
		if err != nil {
			return err
		}

		_, uploadErr := attachmentServiceWithScanner(scanner, nil).Upload(ctx, &model.AttachmentUploadInput{File: file})

		_, shown, ok := inputerror.ClientText(context.Background(), uploadErr)
		if !ok || shown != "文件包含病毒或恶意内容，已拒绝上传" {
			return fmt.Errorf("infected upload must be rejected with the virus message, got %q ok=%v err=%v", shown, ok, uploadErr)
		}
		if len(scanner.scanned) != 1 || !bytes.Equal(scanner.scanned[0], content) {
			return fmt.Errorf("the upload must be scanned once with its content, got %q", scanner.scanned)
		}
		var written []string
		if err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err == nil && !entry.IsDir() {
				written = append(written, path)
			}
			return err
		}); err != nil {
			return err
		}
		if len(written) != 0 {
			return fmt.Errorf("an infected upload must not be written to storage, found %v", written)
		}
		attachments, err := dao.SysAttachment.Ctx(ctx).TX(tx).Unscoped().Where(do.SysAttachment{TenantId: consts.DefaultTenantId, Name: name}).Count()
		if err != nil {
			return err
		}
		queueAfter, err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Where(do.SysAttachmentDeleteQueue{TenantId: consts.DefaultTenantId}).Count()
		if err != nil {
			return err
		}
		if attachments != 0 || queueAfter != queueBefore {
			return fmt.Errorf("an infected upload must leave no records, attachments=%d queue %d -> %d", attachments, queueBefore, queueAfter)
		}
		return nil
	})
}
