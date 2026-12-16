package backup

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"vogo/internal/library/inputerror"
	"vogo/internal/model"
)

// archiveFixtureTable 是测试写进备份文件的一张表。
type archiveFixtureTable struct {
	schema, name string
	rows         [][]byte
}

func archiveRows(count int, width int) [][]byte {
	rows := make([][]byte, count)
	padding := strings.Repeat("x", width)
	for i := range rows {
		rows[i] = []byte(fmt.Sprintf(`{"id":%d,"pad":"%s"}`, 4000000000000000000+i, padding))
	}
	return rows
}

func writeArchiveFixture(t *testing.T, tenantId string, tables []archiveFixtureTable) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "backup.zip")
	now := time.Date(2026, 12, 15, 8, 0, 0, 0, time.UTC)
	_, err := writeBackupArchiveFile(context.Background(), path, now, func(archive *backupArchiveWriter) error {
		manifest := backupManifest{Format: backupArchiveFormat, Version: backupArchiveVersion, TenantId: tenantId, CreatedAt: now.Format(time.RFC3339)}
		for _, fixture := range tables {
			table, err := archive.createTable(fixture.schema, fixture.name)
			if err != nil {
				return err
			}
			for _, row := range fixture.rows {
				if err := table.writeRow(row); err != nil {
					return err
				}
			}
			manifest.Tables = append(manifest.Tables, table.finish())
		}
		return archive.writeManifest(manifest)
	})
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func readArchiveBatches(t *testing.T, archive *backupArchiveReader, qualified string) []int {
	t.Helper()
	table, ok := archive.table(qualified)
	if !ok {
		t.Fatalf("manifest is missing %s", qualified)
	}
	var sizes []int
	if err := archive.readTable(table, func(batch backupRowBatch) error {
		sizes = append(sizes, len(batch))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return sizes
}

// readArchiveTableRows 读出备份文件里一张表的全部行（核对行数和校验值）。
func readArchiveTableRows(t *testing.T, path, tenantId, qualified string) []map[string]any {
	t.Helper()
	archive, err := openBackupArchive(path, tenantId)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	table, ok := archive.table(qualified)
	if !ok {
		t.Fatalf("manifest is missing %s", qualified)
	}
	var rows []map[string]any
	if err := archive.readTable(table, func(batch backupRowBatch) error {
		for _, line := range batch {
			var row map[string]any
			if err := decodeRestoreJSON(line, &row); err != nil {
				return err
			}
			rows = append(rows, row)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return rows
}

func expectErrorKey(t *testing.T, err error, key string) {
	t.Helper()
	message, ok := inputerror.Message(err)
	if !ok || message.Key != key {
		t.Fatalf("expected %s, got %v", key, err)
	}
}

// 分批边界：正好一整批、多一行、空表；manifest 记下的行数和读出的一致，读的时候核对校验值。
func TestBackupArchiveBatchesAtBoundaries(t *testing.T) {
	path := writeArchiveFixture(t, "t1", []archiveFixtureTable{
		{schema: "shared", name: "full", rows: archiveRows(backupBatchRows, 1)},
		{schema: "shared", name: "plus_one", rows: archiveRows(backupBatchRows+1, 1)},
		{schema: "shared", name: "empty"},
	})
	archive, err := openBackupArchive(path, "t1")
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	if got := readArchiveBatches(t, archive, "shared.full"); fmt.Sprint(got) != fmt.Sprint([]int{backupBatchRows}) {
		t.Fatalf("a full batch must be read as one batch, got %v", got)
	}
	if got := readArchiveBatches(t, archive, "shared.plus_one"); fmt.Sprint(got) != fmt.Sprint([]int{backupBatchRows, 1}) {
		t.Fatalf("one extra row must start a second batch, got %v", got)
	}
	if got := readArchiveBatches(t, archive, "shared.empty"); len(got) != 0 {
		t.Fatalf("an empty table must not produce a batch, got %v", got)
	}
	if table, _ := archive.table("shared.plus_one"); table.Rows != backupBatchRows+1 || len(table.SHA256) != 64 || table.File != "tables/shared.plus_one.jsonl" {
		t.Fatalf("manifest entry is wrong: %+v", table)
	}
}

// 行很宽时不到 5000 行也按字节上限切批；json 列原文里的换行写出时压紧，每行仍是一个 JSON 对象。
func TestBackupArchiveSplitsWideRowsAndCompactsNewlines(t *testing.T) {
	wide := archiveRows(33, 1<<20)
	path := writeArchiveFixture(t, "t1", []archiveFixtureTable{
		{schema: "shared", name: "wide", rows: wide},
		{schema: "shared", name: "doc", rows: [][]byte{[]byte("{\"id\":1,\n \"body\":{\"text\":\"a\\nb\"}}")}},
	})
	archive, err := openBackupArchive(path, "t1")
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	if got := readArchiveBatches(t, archive, "shared.wide"); fmt.Sprint(got) != "[32 1]" {
		t.Fatalf("wide rows must be split at %d bytes, got %v", backupBatchBytes, got)
	}
	table, _ := archive.table("shared.doc")
	var line []byte
	if err := archive.readTable(table, func(batch backupRowBatch) error {
		line = batch[0]
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if string(line) != `{"id":1,"body":{"text":"a\nb"}}` {
		t.Fatalf("a row with raw newlines must be compacted, got %q", line)
	}
}

// rewriteArchiveEntry 照原样复制备份文件，只把一个文件的内容换成 content（manifest 不变），模拟文件被改坏。
func rewriteArchiveEntry(t *testing.T, path, name string, change func([]byte) []byte) string {
	t.Helper()
	source, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	var out bytes.Buffer
	writer := zip.NewWriter(&out)
	for _, entry := range source.File {
		stream, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(stream)
		_ = stream.Close()
		if err != nil {
			t.Fatal(err)
		}
		if entry.Name == name {
			content = change(content)
		}
		target, err := writer.Create(entry.Name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := target.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	changed := filepath.Join(t.TempDir(), "changed.zip")
	if err := os.WriteFile(changed, out.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return changed
}

// 改坏一行（行数不变）时校验值对不上，报出是哪张表；写库报错（fn 出错）时如果文件是好的，原样返回写库的报错。
func TestBackupArchiveReportsTheCorruptedTable(t *testing.T) {
	path := writeArchiveFixture(t, "t1", []archiveFixtureTable{{schema: "shared", name: "sys_dict_data", rows: archiveRows(3, 1)}})
	changed := rewriteArchiveEntry(t, path, "tables/shared.sys_dict_data.jsonl", func(content []byte) []byte {
		return bytes.Replace(content, []byte(`"pad":"x"`), []byte(`"pad":"y"`), 1)
	})
	archive, err := openBackupArchive(changed, "t1")
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	table, _ := archive.table("shared.sys_dict_data")
	err = archive.verifyTable(table)
	expectErrorKey(t, err, "backup.table_corrupted")
	if message, _ := inputerror.Message(err); message.Params["table"] != "shared.sys_dict_data" {
		t.Fatalf("the error must name the table, got %+v", message.Params)
	}
	writeFailed := errors.New("insert failed")
	// 改坏的行写库时报错：剩下的读完核对，报的是这张表坏了，不是写库的报错。
	expectErrorKey(t, archive.readTable(table, func(backupRowBatch) error { return writeFailed }), "backup.table_corrupted")

	intact, err := openBackupArchive(path, "t1")
	if err != nil {
		t.Fatal(err)
	}
	defer intact.Close()
	table, _ = intact.table("shared.sys_dict_data")
	if err := intact.readTable(table, func(backupRowBatch) error { return writeFailed }); !errors.Is(err, writeFailed) {
		t.Fatalf("an intact table must return the write error, got %v", err)
	}
}

// 打开时核对：文件不在、不是 zip、没有 manifest、版本不对、不是这个租户的备份、清单里的文件不在。
func TestOpenBackupArchiveRejectsForeignFiles(t *testing.T) {
	good := writeArchiveFixture(t, "t1", []archiveFixtureTable{{schema: "shared", name: "a", rows: archiveRows(1, 1)}})
	if _, err := openBackupArchive(filepath.Join(t.TempDir(), "missing.zip"), "t1"); err != nil {
		expectErrorKey(t, err, "backup.file_not_found")
	} else {
		t.Fatal("a missing file must be rejected")
	}
	notZip := filepath.Join(t.TempDir(), "not-a-zip.txt")
	if err := os.WriteFile(notZip, []byte(`{"tenantId":"t1"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := openBackupArchive(notZip, "t1")
	expectErrorKey(t, err, "backup.archive_invalid")
	_, err = openBackupArchive(good, "t2")
	expectErrorKey(t, err, "backup.tenant_mismatch")
	wrongVersion := rewriteArchiveEntry(t, good, backupManifestName, func(content []byte) []byte {
		return bytes.Replace(content, []byte(`"version": 1`), []byte(`"version": 2`), 1)
	})
	_, err = openBackupArchive(wrongVersion, "t1")
	expectErrorKey(t, err, "backup.archive_invalid")
	missingFile := rewriteArchiveEntry(t, good, backupManifestName, func(content []byte) []byte {
		return bytes.Replace(content, []byte(`"name": "a"`), []byte(`"name": "b"`), 1)
	})
	_, err = openBackupArchive(missingFile, "t1")
	expectErrorKey(t, err, "backup.archive_invalid")
}

// exportBackupNow 把租户设为维护（备份要在维护期间做），排一份人工备份并马上处理完（测试不起后台任务），返回这份备份。
// 租户留在维护中，接着可以恢复。
func exportBackupNow(ctx context.Context, tenantID, remark string) (*model.TenantBackupExportOutput, error) {
	if err := TenantBackup().SetManualMaintenance(ctx, tenantID, true); err != nil {
		return nil, err
	}
	backup, err := TenantBackup().Export(ctx, &model.TenantBackupExportInput{TenantId: tenantID, Remark: remark})
	if err != nil {
		return nil, err
	}
	return backup, TenantBackup().ProcessExports(context.WithoutCancel(ctx))
}
