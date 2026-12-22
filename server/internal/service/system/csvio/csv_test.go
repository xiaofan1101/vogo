package csvio

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/errors/gcode"

	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/model"
)

type flushingCSVBuffer struct {
	bytes.Buffer
	flushes int
}

type failingCSVOutput struct {
	err error
}

func (w failingCSVOutput) Write([]byte) (int, error) {
	return 0, w.err
}

func (b *flushingCSVBuffer) Flush() {
	b.flushes++
}

func TestEncodeCSVForDownload(t *testing.T) {
	content, err := encodeCSVForDownload([][]string{
		{"username", "remark"},
		{"alice", "=HYPERLINK(\"https://example.com\")"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(content, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatal("CSV download must include a UTF-8 BOM")
	}
	if !strings.Contains(string(content), "'=HYPERLINK") {
		t.Fatal("CSV formulas must be neutralized")
	}
}

func TestCSVDownloadWriterFlushesBoundedOutput(t *testing.T) {
	output := &flushingCSVBuffer{}
	writer, err := newCSVDownloadWriter(output, i18n.Default)
	if err != nil {
		t.Fatal(err)
	}
	if err := writer.Write([]string{"username", "remark"}); err != nil {
		t.Fatal(err)
	}
	if err := writer.Write([]string{"alice", "=1+1"}); err != nil {
		t.Fatal(err)
	}
	if err := writer.Flush(); err != nil {
		t.Fatal(err)
	}
	if output.flushes != 1 {
		t.Fatalf("expected one downstream flush, got %d", output.flushes)
	}
	if !bytes.HasPrefix(output.Bytes(), []byte{0xEF, 0xBB, 0xBF}) || !strings.Contains(output.String(), "'=1+1") {
		t.Fatalf("unexpected streamed CSV: %q", output.String())
	}
}

func TestPrepareCSVDownloadDoesNotPublishPartialFileOnBuildFailure(t *testing.T) {
	tempDir := t.TempDir()
	t.Setenv("TMPDIR", tempDir)
	expectedErr := errors.New("database page failed")

	download, size, err := PrepareCSVDownload(context.Background(), func(writer *CsvDownloadWriter) error {
		if err := writer.Write([]string{"username"}); err != nil {
			return err
		}
		if err := writer.Flush(); err != nil {
			return err
		}
		return expectedErr
	})
	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected database error, got %v", err)
	}
	if download != nil || size != 0 {
		t.Fatal("failed export must not publish a partial download")
	}
	matches, globErr := filepath.Glob(filepath.Join(tempDir, "vogo-csv-export-*"))
	if globErr != nil {
		t.Fatal(globErr)
	}
	if len(matches) != 0 {
		t.Fatalf("failed export leaked temporary files: %v", matches)
	}
}

func TestPrepareCSVDownloadPanicStillRemovesTemporaryFile(t *testing.T) {
	tempDir := t.TempDir()
	t.Setenv("TMPDIR", tempDir)
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("expected export builder panic")
			}
		}()
		_, _, _ = PrepareCSVDownload(context.Background(), func(writer *CsvDownloadWriter) error {
			if err := writer.Write([]string{"username"}); err != nil {
				return err
			}
			panic("database driver panic")
		})
	}()
	matches, err := filepath.Glob(filepath.Join(tempDir, "vogo-csv-export-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 0 {
		t.Fatalf("panicking export leaked temporary files: %v", matches)
	}
}

func TestPrepareCSVDownloadUsesPrivateBoundedTemporaryFile(t *testing.T) {
	tempDir := t.TempDir()
	t.Setenv("TMPDIR", tempDir)

	download, size, err := PrepareCSVDownload(context.Background(), func(writer *CsvDownloadWriter) error {
		return writer.Write([]string{"username", "alice"})
	})
	if err != nil {
		t.Fatal(err)
	}
	if download == nil || size <= 0 {
		t.Fatalf("unexpected staged download: %#v, size=%d", download, size)
	}
	path := download.file.Name()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("temporary export permissions must be 0600, got %o", info.Mode().Perm())
	}
	if size > MaxCSVExportBytes {
		t.Fatalf("temporary export exceeded limit: %d", size)
	}
	content, err := io.ReadAll(download)
	if err != nil {
		t.Fatal(err)
	}
	if int64(len(content)) != size || !bytes.HasPrefix(content, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatalf("unexpected staged CSV content: size=%d content=%q", size, content)
	}
	if err := download.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("closed export must remove its temporary file, got %v", err)
	}
}

func TestBoundedCSVExportWriterRejectsContentAboveLimit(t *testing.T) {
	output := &bytes.Buffer{}
	writer := &boundedCSVExportWriter{output: output, written: MaxCSVExportBytes}
	written, err := writer.Write([]byte("x"))
	if err == nil || gerror.Code(err).Code() != consts.CodeParamInvalid {
		t.Fatalf("expected bounded export error, got written=%d err=%v", written, err)
	}
	if written != 0 || output.Len() != 0 {
		t.Fatal("CSV export limit must reject a chunk before writing partial data")
	}
}

func TestCSVDownloadWriteFailureStillRemovesTemporaryFile(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	download, _, err := PrepareCSVDownload(context.Background(), func(writer *CsvDownloadWriter) error {
		return writer.Write([]string{"username", "alice"})
	})
	if err != nil {
		t.Fatal(err)
	}
	path := download.file.Name()
	expectedErr := errors.New("client disconnected")
	if err := download.WriteResponse(failingCSVOutput{err: expectedErr}); !errors.Is(err, expectedErr) {
		t.Fatalf("expected response write error, got %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("response failure leaked temporary export: %v", err)
	}
}

func TestCSVExportConcurrencyStaysBoundedUntilDownloadsClose(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	downloads := make([]*CSVDownload, 0, maxConcurrentCSVExports)
	for range maxConcurrentCSVExports {
		download, _, err := PrepareCSVDownload(context.Background(), func(writer *CsvDownloadWriter) error {
			return writer.Write([]string{"username"})
		})
		if err != nil {
			t.Fatal(err)
		}
		downloads = append(downloads, download)
	}
	defer func() {
		for _, download := range downloads {
			_ = download.Close()
		}
	}()

	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	blocked, _, err := PrepareCSVDownload(canceled, func(writer *CsvDownloadWriter) error {
		return writer.Write([]string{"blocked"})
	})
	if !errors.Is(err, context.Canceled) || blocked != nil {
		t.Fatalf("expected canceled wait at concurrency limit, got download=%#v err=%v", blocked, err)
	}
	if err := downloads[0].Close(); err != nil {
		t.Fatal(err)
	}
	replacement, _, err := PrepareCSVDownload(context.Background(), func(writer *CsvDownloadWriter) error {
		return writer.Write([]string{"replacement"})
	})
	if err != nil {
		t.Fatal(err)
	}
	downloads = append(downloads, replacement)
}

func TestCSVImportClientErrorHidesParserDetailsAndKeepsCode(t *testing.T) {
	cause := fmt.Errorf("csv parser failed near secret-looking payload")
	err := CsvImportClientError(cause)
	if gerror.Code(err).Code() != consts.CodeParamInvalid {
		t.Fatalf("unexpected error code: %v", err)
	}
	if current := gerror.Current(err).Error(); current != "CSV 文件格式无效" {
		t.Fatalf("client message leaked parser details: %q", current)
	}
	if !strings.Contains(fmt.Sprintf("%+v", err), cause.Error()) {
		t.Fatal("wrapped diagnostic cause was lost")
	}
}

func TestDecodeCSVImport(t *testing.T) {
	rows, err := DecodeCSVImport(
		strings.NewReader("\ufeffusername,password,remark\r\nalice,Secret123!,hello\r\n"), nil,
		[]string{"username", "password"},
		10,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Values["username"] != "alice" || rows[0].Values["remark"] != "hello" {
		t.Fatalf("unexpected rows: %#v", rows)
	}
}

// 空行和全空的行会被跳过，错误报告仍要指向文件里的原始行号。
func TestDecodeCSVImportKeepsTheFileLineNumbers(t *testing.T) {
	rows, err := DecodeCSVImport(
		strings.NewReader("username,password,remark\nalice,a,\n\n,,\nbob,b,\"two\nlines\"\ncarol,c,\n"), nil,
		[]string{"username", "password"},
		10,
	)
	if err != nil {
		t.Fatal(err)
	}
	lines := []int{}
	for _, row := range rows {
		lines = append(lines, row.Line)
	}
	if !slices.Equal(lines, []int{2, 5, 7}) {
		t.Fatalf("rows must keep their line in the file, got %v", lines)
	}
}

func TestDecodeCSVImportRejectsInvalidInput(t *testing.T) {
	t.Run("missing required header", func(t *testing.T) {
		_, err := DecodeCSVImport(strings.NewReader("username\nalice\n"), nil, []string{"username", "password"}, 10)
		if err == nil || !strings.Contains(err.Error(), "password") {
			t.Fatalf("expected missing password header error, got %v", err)
		}
	})

	t.Run("too many columns", func(t *testing.T) {
		header := []string{"username", "password"}
		for i := len(header); i <= maxCSVImportColumns; i++ {
			header = append(header, fmt.Sprintf("c%d", i))
		}
		_, err := DecodeCSVImport(strings.NewReader(strings.Join(header, ",")+"\nalice,secret\n"), nil, []string{"username", "password"}, 10)
		if err == nil || !strings.Contains(err.Error(), "列") {
			t.Fatalf("a header wider than the column limit must be rejected before reading rows, got %v", err)
		}
	})

	t.Run("too many rows", func(t *testing.T) {
		_, err := DecodeCSVImport(strings.NewReader("username\nalice\nbob\n"), nil, []string{"username"}, 1)
		if err == nil || !strings.Contains(err.Error(), "1") {
			t.Fatalf("expected row limit error, got %v", err)
		}
	})
}

func TestCSVImportScalarParsing(t *testing.T) {
	if status, err := ParseCSVStatus("", 1); err != nil || status != 1 {
		t.Fatalf("unexpected default status: %d, %v", status, err)
	}
	if _, err := ParseCSVStatus("0", 1); err == nil {
		t.Fatal("status outside 1 and 2 must be rejected")
	}
}

func TestParseCSVOptionalTime(t *testing.T) {
	value, err := ParseCSVOptionalTime("2026-08-12 09:30:00")
	if err != nil {
		t.Fatalf("valid timestamp should pass: %v", err)
	}
	if value == nil || value.Time.Year() != 2026 || value.Time.Month() != time.August || value.Time.Day() != 12 {
		t.Fatalf("unexpected parsed timestamp: %v", value)
	}
	value, err = ParseCSVOptionalTime("")
	if err != nil || value != nil {
		t.Fatalf("empty timestamp should be treated as unlimited: %v, %v", value, err)
	}
	if _, err = ParseCSVOptionalTime("not-a-time"); err == nil {
		t.Fatal("invalid timestamp must be rejected")
	}
}

func TestCSVImportKeepsEveryFailure(t *testing.T) {
	result := model.CSVImportResult{Errors: []string{}}
	for line := 2; line < 72; line++ {
		AppendCSVImportFailure(context.Background(), &result, line, fmt.Errorf("invalid"))
	}
	if result.Failed != 70 || len(result.Errors) != 70 {
		t.Fatalf("every failed row must be reported, got failed=%d errors=%d", result.Failed, len(result.Errors))
	}
}

// 导入报告按请求语言显示：「第 N 行」和按编码创建的原因都翻译；写入时的业务报错保留编码，不带内层细节。
func TestCSVImportReportUsesTheRequestLanguage(t *testing.T) {
	english := bizctx.WithValues(context.Background(), bizctx.Values{Language: string(i18n.EnUS)})
	result := model.CSVImportResult{Errors: []string{}}
	_, statusErr := ParseCSVStatus("0", 1)
	AppendCSVImportFailure(english, &result, 3, statusErr)
	business := gerror.WrapCode(gcode.New(consts.CodeParamInvalid, "export.csv_status_invalid", nil), errors.New("inner detail"), "状态只能是 1 或 2")
	AppendCSVImportFailure(english, &result, 4, SafeCSVWriteError(english, business))
	AppendCSVImportFailure(english, &result, 5, SafeCSVWriteError(english, errors.New("pq: value too long")))
	AppendCSVImportFailure(context.Background(), &result, 6, statusErr)
	want := []string{
		"Row 3: The status must be 1 or 2.",
		"Row 4: The status must be 1 or 2.",
		"Row 5: The row could not be saved.",
		"第 6 行: 状态只能是 1 或 2",
	}
	if !slices.Equal(result.Errors, want) {
		t.Fatalf("import report = %q, want %q", result.Errors, want)
	}
}

func TestSafeCSVWriteErrorShowsOnlyClientMessages(t *testing.T) {
	ctx := context.Background()
	dbErr := gerror.WrapCode(gcode.CodeDbOperationError, errors.New("pq: value too long"), `INSERT INTO "admin_user"("password") VALUES('$2a$10$hash')`)
	if got := SafeCSVWriteError(ctx, dbErr).Error(); got != "写入失败" {
		t.Fatalf("database errors must not reach the import report, got %q", got)
	}
	business := gerror.WrapCode(gcode.New(consts.CodeParamInvalid, "", nil), errors.New("inner detail"), "用户名已存在")
	if got := SafeCSVWriteError(ctx, business).Error(); got != "用户名已存在" {
		t.Fatalf("business errors keep only their own message, got %q", got)
	}
	if got := SafeCSVWriteError(ctx, errors.New("plain failure")).Error(); got != "写入失败" {
		t.Fatalf("uncoded errors must stay hidden, got %q", got)
	}
}

// 导出文件里的内置数据编码（如内置角色名）按导出语言换成译文，用户填写的内容原样写出。
func TestCSVDownloadWriterLocalizesSeedKeys(t *testing.T) {
	var buffer bytes.Buffer
	writer, err := newCSVDownloadWriter(&buffer, i18n.EnUS)
	if err != nil {
		t.Fatal(err)
	}
	if err := writer.Write([]string{"role.seed.superadmin", "财务"}); err != nil {
		t.Fatal(err)
	}
	if err := writer.Flush(); err != nil {
		t.Fatal(err)
	}
	want := "\ufeff" + i18n.Text(i18n.EnUS, "role.seed.superadmin", nil) + ",财务\n"
	if buffer.String() != want {
		t.Fatalf("csv = %q, want %q", buffer.String(), want)
	}
}
