package backup

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"hash"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/resourceguard"
)

// 备份文件是一个 zip（2026-12-15 维护人定）：
//   - manifest.json：格式、版本、租户号、备份时间，和按写入顺序排列的每张表（schema、表名、文件、行数、sha256）；
//   - tables/<schema>.<表名>.jsonl：这张表里这个租户的行，每行一个 row_to_json 写出的 JSON 对象，按主键排序。
//
// 写的时候从数据库游标一批批读、一行行写进 zip，读的时候一行行解压、一批批交出去，内存里只有一批。manifest 在全部表写完后
// 最后写进 zip（这时才知道行数和校验值）；zip 的目录在文件末尾，读的时候可以直接定位到任何一个文件。数据导出也用这里的写法
// （tables/ 下同样的 JSONL，加附件和说明文件，没有 manifest）。
const (
	backupArchiveFormat  = "vogo-tenant-backup"
	backupArchiveVersion = 1
	backupManifestName   = "manifest.json"
	// backupManifestMaxBytes 是读 manifest 的上限：几百张表的清单只有几十 KB，超过说明文件不对，不整个读进内存。
	backupManifestMaxBytes = 16 << 20
	// backupBatchRows 是一批的行数：备份时每次从游标取这么多行，恢复时每次写回这么多行。
	backupBatchRows = 5000
	// backupBatchBytes 是恢复时一批行的 JSON 总大小上限：行很宽（长文档、大 JSON 列）时不到 backupBatchRows 行也先写回一批，控制内存。
	backupBatchBytes = 32 << 20
	// backupFileWriteBuffer 是写 zip 文件的缓冲。
	backupFileWriteBuffer = 1 << 20
	// backupDiskCheckBytes 是写 zip 文件时查磁盘剩余空间的间隔：每写这么多字节查一次（查一次只是一个系统调用）。
	backupDiskCheckBytes = 64 << 20
	// backupLineReadBuffer 是逐行读表文件的缓冲；更长的行照样能读，只是多分配几次。
	backupLineReadBuffer = 1 << 20
)

// backupManifest 是 manifest.json 的内容。Tables 按写入顺序排列：租户行、平台表里这个租户的记录、全部租户业务表。
type backupManifest struct {
	Format    string                `json:"format"`
	Version   int                   `json:"version"`
	TenantId  string                `json:"tenantId"`
	CreatedAt string                `json:"createdAt"`
	Tables    []backupManifestTable `json:"tables"`
}

// backupManifestTable 是一张表的文件：Rows 是行数，SHA256 是文件解压后全部内容（含每行末尾的换行）的 sha256。
type backupManifestTable struct {
	Schema string `json:"schema"`
	Name   string `json:"name"`
	File   string `json:"file"`
	Rows   int64  `json:"rows"`
	SHA256 string `json:"sha256"`
}

func (t backupManifestTable) qualified() string {
	return t.Schema + "." + t.Name
}

// backupTableFile 是一张表在 zip 里的文件名。
func backupTableFile(schema, name string) string {
	return "tables/" + schema + "." + name + ".jsonl"
}

// backupArchiveWriter 往 zip 里一张张写表文件；heartbeat 记进展，供卡死检测（backup_heartbeat.go）。
type backupArchiveWriter struct {
	zip       *zip.Writer
	now       time.Time
	heartbeat *backupHeartbeat
}

// backupTableWriter 写一张表的 JSONL 文件，同时数行数、算校验值。
type backupTableWriter struct {
	out       io.Writer
	hash      hash.Hash
	table     backupManifestTable
	heartbeat *backupHeartbeat
}

func (w *backupArchiveWriter) createEntry(name string, method uint16) (io.Writer, error) {
	return w.zip.CreateHeader(&zip.FileHeader{Name: name, Method: method, Modified: w.now})
}

func (w *backupArchiveWriter) createTable(schema, name string) (*backupTableWriter, error) {
	file := backupTableFile(schema, name)
	out, err := w.createEntry(file, zip.Deflate)
	if err != nil {
		return nil, err
	}
	digest := sha256.New()
	w.heartbeat.mark()
	return &backupTableWriter{out: io.MultiWriter(out, digest), hash: digest, table: backupManifestTable{Schema: schema, Name: name, File: file}, heartbeat: w.heartbeat}, nil
}

// writeRow 写一行。row_to_json 把 json 类型的列按原文嵌进来，原文里可能有换行：有换行时先压紧成一行（字符串里的换行本来就是转义的）。
func (t *backupTableWriter) writeRow(line []byte) error {
	if bytes.IndexByte(line, '\n') >= 0 {
		var compact bytes.Buffer
		if err := json.Compact(&compact, line); err != nil {
			return err
		}
		line = compact.Bytes()
	}
	if _, err := t.out.Write(line); err != nil {
		return err
	}
	if _, err := t.out.Write([]byte{'\n'}); err != nil {
		return err
	}
	t.table.Rows++
	if t.table.Rows%backupHeartbeatMarkRows == 0 {
		t.heartbeat.mark()
	}
	return nil
}

func (t *backupTableWriter) finish() backupManifestTable {
	table := t.table
	table.SHA256 = hex.EncodeToString(t.hash.Sum(nil))
	return table
}

// writeEntry 写一个整份放在内存里的小文件（manifest、说明文件）。
func (w *backupArchiveWriter) writeEntry(name string, content []byte) error {
	out, err := w.createEntry(name, zip.Deflate)
	if err != nil {
		return err
	}
	_, err = out.Write(content)
	return err
}

func (w *backupArchiveWriter) writeManifest(manifest backupManifest) error {
	raw, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	return w.writeEntry(backupManifestName, raw)
}

// diskCheckedWriter 写文件时每写 backupDiskCheckBytes 查一次所在磁盘的剩余空间，不够时报 resourceguard.ErrDiskSpaceLow 停下
// （2026-12-16 维护人定：磁盘剩不到 10% 或 5 GB 就停，免得把机器的磁盘写满）。
type diskCheckedWriter struct {
	out     io.Writer
	dir     string
	pending int64
}

func (w *diskCheckedWriter) Write(p []byte) (int, error) {
	if w.pending += int64(len(p)); w.pending >= backupDiskCheckBytes {
		w.pending = 0
		if err := resourceguard.EnsureDiskSpace(w.dir); err != nil {
			return 0, err
		}
	}
	return w.out.Write(p)
}

// writeBackupArchiveFile 新建 path 写一个 zip：fill 往里写内容，写完关闭 zip、落盘，返回文件大小。每次尝试写自己的文件
// （O_EXCL，不会截断已有的文件）；出错或任务取消时删除半成品。
func writeBackupArchiveFile(ctx context.Context, path string, now time.Time, fill func(*backupArchiveWriter) error) (size int64, err error) {
	if err = ctx.Err(); err != nil {
		return 0, err
	}
	dir := filepath.Dir(path)
	if err = os.MkdirAll(dir, 0o700); err != nil {
		return 0, err
	}
	if err = resourceguard.EnsureDiskSpace(dir); err != nil {
		return 0, err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return 0, err
	}
	defer func() {
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			_ = os.Remove(path)
		}
	}()
	buffered := bufio.NewWriterSize(&diskCheckedWriter{out: file, dir: dir}, backupFileWriteBuffer)
	archive := &backupArchiveWriter{zip: zip.NewWriter(buffered), now: now, heartbeat: backupHeartbeatFrom(ctx)}
	if err = fill(archive); err != nil {
		return 0, err
	}
	if err = archive.zip.Close(); err != nil {
		return 0, err
	}
	if err = buffered.Flush(); err != nil {
		return 0, err
	}
	if err = file.Sync(); err != nil {
		return 0, err
	}
	info, err := file.Stat()
	if err != nil {
		return 0, err
	}
	return info.Size(), ctx.Err()
}

// backupArchiveReader 读一个备份文件：打开时读出并核对 manifest，之后按表流式读。
type backupArchiveReader struct {
	file     *zip.ReadCloser
	manifest backupManifest
	entries  map[string]*zip.File
	tables   map[string]backupManifestTable
}

// backupArchiveInvalid 是文件不是本系统的备份（不是 zip、没有 manifest、格式或版本不对、清单和文件对不上）时的报错。
func backupArchiveInvalid() error {
	return inputerror.Invalid("backup.archive_invalid")
}

// backupTableCorrupted 是一张表的文件坏了（解压出错、行数或校验值和 manifest 对不上）时的报错，报出是哪张表。
func backupTableCorrupted(table backupManifestTable) error {
	return inputerror.Invalid("backup.table_corrupted", i18n.Params{"table": table.qualified()})
}

// openBackupArchive 打开 path 上的备份文件，核对它是 tenantId 的备份、manifest 列出的每个文件都在。
func openBackupArchive(path, tenantId string) (*backupArchiveReader, error) {
	file, err := zip.OpenReader(path)
	if errors.Is(err, fs.ErrNotExist) {
		// 与下载一致：记录还在、文件已经不在（被运维清理或共享卷没挂上）时告诉操作人文件不存在。
		return nil, inputerror.Invalid("backup.file_not_found")
	}
	if errors.Is(err, zip.ErrFormat) || errors.Is(err, zip.ErrAlgorithm) || errors.Is(err, zip.ErrChecksum) {
		return nil, backupArchiveInvalid()
	}
	if err != nil {
		// 读不出来（权限、磁盘出错）不是文件本身的问题，原样返回，后台任务稍后重试。
		return nil, err
	}
	reader := &backupArchiveReader{file: file, entries: map[string]*zip.File{}, tables: map[string]backupManifestTable{}}
	if err := reader.load(tenantId); err != nil {
		_ = file.Close()
		return nil, err
	}
	return reader, nil
}

func (r *backupArchiveReader) load(tenantId string) error {
	for _, entry := range r.file.File {
		if _, duplicate := r.entries[entry.Name]; duplicate {
			return backupArchiveInvalid()
		}
		r.entries[entry.Name] = entry
	}
	entry := r.entries[backupManifestName]
	if entry == nil || entry.UncompressedSize64 > backupManifestMaxBytes {
		return backupArchiveInvalid()
	}
	stream, err := entry.Open()
	if err != nil {
		return backupArchiveInvalid()
	}
	defer stream.Close()
	raw, err := io.ReadAll(io.LimitReader(stream, backupManifestMaxBytes+1))
	if err != nil || json.Unmarshal(raw, &r.manifest) != nil {
		return backupArchiveInvalid()
	}
	if r.manifest.Format != backupArchiveFormat || r.manifest.Version != backupArchiveVersion {
		return backupArchiveInvalid()
	}
	if r.manifest.TenantId != tenantId {
		return inputerror.Invalid("backup.tenant_mismatch")
	}
	for _, table := range r.manifest.Tables {
		_, duplicate := r.tables[table.qualified()]
		if duplicate || table.File != backupTableFile(table.Schema, table.Name) || r.entries[table.File] == nil || table.Rows < 0 {
			return backupArchiveInvalid()
		}
		r.tables[table.qualified()] = table
	}
	return nil
}

func (r *backupArchiveReader) Close() error {
	return r.file.Close()
}

// table 返回 manifest 里的一张表；qualified 是「schema.表名」。
func (r *backupArchiveReader) table(qualified string) (backupManifestTable, bool) {
	table, ok := r.tables[qualified]
	return table, ok
}

// backupRowBatch 是一批行，每行一个 JSON 对象（不带末尾换行）。
type backupRowBatch [][]byte

// jsonArray 把这批行拼成一个 JSON 数组，传给 jsonb_populate_recordset。
func (b backupRowBatch) jsonArray() string {
	size := 2 + len(b)
	for _, line := range b {
		size += len(line)
	}
	var out bytes.Buffer
	out.Grow(size)
	out.WriteByte('[')
	for i, line := range b {
		if i > 0 {
			out.WriteByte(',')
		}
		out.Write(line)
	}
	out.WriteByte(']')
	return out.String()
}

// readTable 按顺序一批批读出一张表的行交给 fn（每批最多 backupBatchRows 行、backupBatchBytes 字节），读完核对行数和校验值，
// 对不上报这张表已损坏。fn 出错时把这张表剩下的内容读完再核对一遍：对不上说明是文件坏了（例如改坏的一行写库时报格式错），
// 报这张表已损坏；对得上就原样返回 fn 的报错。
func (r *backupArchiveReader) readTable(table backupManifestTable, fn func(backupRowBatch) error) error {
	stream, err := r.entries[table.File].Open()
	if err != nil {
		return backupTableCorrupted(table)
	}
	defer stream.Close()
	digest := sha256.New()
	lines := bufio.NewReaderSize(io.TeeReader(stream, digest), backupLineReadBuffer)
	var rows int64
	fnErr := readTableBatches(lines, &rows, fn)
	if fnErr != nil && !errors.Is(fnErr, errBackupTableUnreadable) {
		// 接着数完剩下的行，再核对。
		if err := readTableBatches(lines, &rows, func(backupRowBatch) error { return nil }); err != nil || !backupTableIntact(table, digest, rows) {
			return backupTableCorrupted(table)
		}
		return fnErr
	}
	if fnErr != nil || !backupTableIntact(table, digest, rows) {
		return backupTableCorrupted(table)
	}
	return nil
}

// errBackupTableUnreadable 是表文件解压出错（包括 zip 自带的 CRC32 对不上）或格式不对（空行、最后一行没有换行）。
var errBackupTableUnreadable = errors.New("备份表文件读不出来")

// readTableBatches 逐行读、凑成批交给 fn；rows 是读到的行数（fn 出错时也算上这一批，之后接着数剩下的行）。
func readTableBatches(lines *bufio.Reader, rows *int64, fn func(backupRowBatch) error) error {
	batch, batchBytes := backupRowBatch{}, 0
	for {
		line, err := lines.ReadBytes('\n')
		if errors.Is(err, io.EOF) && len(line) == 0 {
			break
		}
		if err != nil || len(line) <= 1 {
			return errBackupTableUnreadable
		}
		*rows++
		batch = append(batch, line[:len(line)-1])
		batchBytes += len(line)
		if len(batch) >= backupBatchRows || batchBytes >= backupBatchBytes {
			if err := fn(batch); err != nil {
				return err
			}
			batch, batchBytes = backupRowBatch{}, 0
		}
	}
	if len(batch) == 0 {
		return nil
	}
	return fn(batch)
}

func backupTableIntact(table backupManifestTable, digest hash.Hash, rows int64) bool {
	return rows == table.Rows && hex.EncodeToString(digest.Sum(nil)) == table.SHA256
}

// verifyTable 读一遍一张表只核对行数和校验值。
func (r *backupArchiveReader) verifyTable(table backupManifestTable) error {
	return r.readTable(table, func(backupRowBatch) error { return nil })
}
