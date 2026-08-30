package service

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
)

type flushingCSVBuffer struct {
	bytes.Buffer
	flushes int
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
	writer, err := newCSVDownloadWriter(output)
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

func TestCSVImportClientErrorHidesParserDetailsAndKeepsCode(t *testing.T) {
	cause := fmt.Errorf("csv parser failed near secret-looking payload")
	err := csvImportClientError(cause)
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
	rows, err := decodeCSVImport(
		strings.NewReader("\ufeffusername,password,remark\r\nalice,Secret123!,hello\r\n"),
		[]string{"username", "password"},
		10,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0]["username"] != "alice" || rows[0]["remark"] != "hello" {
		t.Fatalf("unexpected rows: %#v", rows)
	}
}

func TestDecodeCSVImportRejectsInvalidInput(t *testing.T) {
	t.Run("missing required header", func(t *testing.T) {
		_, err := decodeCSVImport(strings.NewReader("username\nalice\n"), []string{"username", "password"}, 10)
		if err == nil || !strings.Contains(err.Error(), "password") {
			t.Fatalf("expected missing password header error, got %v", err)
		}
	})

	t.Run("too many rows", func(t *testing.T) {
		_, err := decodeCSVImport(strings.NewReader("username\nalice\nbob\n"), []string{"username"}, 1)
		if err == nil || !strings.Contains(err.Error(), "1") {
			t.Fatalf("expected row limit error, got %v", err)
		}
	})
}

func TestCSVImportScalarParsing(t *testing.T) {
	ids, err := parseCSVInt64List("12, 34")
	if err != nil || len(ids) != 2 || ids[0] != 12 || ids[1] != 34 {
		t.Fatalf("unexpected id list: %#v, %v", ids, err)
	}
	if _, err := parseCSVInt64List("12,broken"); err == nil {
		t.Fatal("invalid identifier must be rejected")
	}
	if status, err := parseCSVStatus("", 1); err != nil || status != 1 {
		t.Fatalf("unexpected default status: %d, %v", status, err)
	}
	if _, err := parseCSVStatus("0", 1); err == nil {
		t.Fatal("status outside 1 and 2 must be rejected")
	}
}

func TestParseCSVOptionalTime(t *testing.T) {
	value, err := parseCSVOptionalTime("2026-08-12 09:30:00")
	if err != nil {
		t.Fatalf("valid timestamp should pass: %v", err)
	}
	if value == nil || value.Time.Year() != 2026 || value.Time.Month() != time.August || value.Time.Day() != 12 {
		t.Fatalf("unexpected parsed timestamp: %v", value)
	}
	value, err = parseCSVOptionalTime("")
	if err != nil || value != nil {
		t.Fatalf("empty timestamp should be treated as unlimited: %v, %v", value, err)
	}
	if _, err = parseCSVOptionalTime("not-a-time"); err == nil {
		t.Fatal("invalid timestamp must be rejected")
	}
}
