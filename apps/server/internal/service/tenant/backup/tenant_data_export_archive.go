package backup

import (
	"archive/zip"
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"vogo/internal/library/i18n"
	"vogo/internal/library/tenancy"
	systemattachment "vogo/internal/service/system/attachment"
)

const (
	dataExportWriteBuffer       = 1 << 20
	dataExportAttachmentNameMax = 120
)

type dataExportTableSummary struct {
	Name string
	Rows int
}

type dataExportAttachmentIssue struct {
	Id   int64
	Name string
	// Reason 是原因的编码，写说明文件时按导出语言渲染。
	Reason string
}

// dataExportAttachmentResult 是附件的统计：未删除的附件总数、已完整导出的数量与字节数、未能完整导出的附件。
type dataExportAttachmentResult struct {
	Total  int
	Count  int
	Bytes  int64
	Issues []dataExportAttachmentIssue
}

// dataExportSummary 是写进说明文件的统计：各表行数和附件情况；Language 是说明文件的语言。
type dataExportSummary struct {
	Language    i18n.Lang
	TenantId    string
	TenantName  string
	ExportedAt  time.Time
	Tables      []dataExportTableSummary
	Attachments dataExportAttachmentResult
}

type dataExportAttachment struct {
	Id        int64   `json:"id"`
	Name      string  `json:"name"`
	DeletedAt *string `json:"deleted_at"`
}

// writeTenantDataExport 生成一个 zip：tables/ 下每张表一个 JSON 数组（来自同一个数据库快照、已剔除密钥列），
// attachments/ 下是全部未删除附件的原文件（逐个流式写入，不整份读入内存），最后写说明文件 README.md。
// 附件缺失或读取失败不影响导出，记在说明文件里；写文件失败或任务被取消时删除半成品。说明文件按 lang 生成。
func writeTenantDataExport(ctx context.Context, tenantId, path string, now time.Time, lang i18n.Lang) (size int64, err error) {
	snapshot, err := readTenantBackupSnapshot(ctx, tenantId, now)
	if err != nil {
		return 0, err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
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
	buffered := bufio.NewWriterSize(file, dataExportWriteBuffer)
	archive := zip.NewWriter(buffered)
	summary := dataExportSummary{Language: lang, TenantId: tenantId, TenantName: dataExportTenantName(snapshot), ExportedAt: now}
	if summary.Tables, err = writeDataExportTables(archive, snapshot, now); err != nil {
		return 0, err
	}
	if summary.Attachments, err = writeDataExportAttachments(ctx, archive, tenantId, snapshot.TenantTables["sys_attachment"], now); err != nil {
		return 0, err
	}
	if err = writeDataExportEntry(archive, "README.md", now, []byte(renderDataExportReadme(summary))); err != nil {
		return 0, err
	}
	if err = archive.Close(); err != nil {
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

// dataExportTables 按固定顺序列出导出的表：租户本身、9 张平台侧的租户表，再按白名单顺序列出全部租户业务表。
func dataExportTables() ([][2]string, error) {
	tables := [][2]string{{"public.tenant", "tenant"}}
	for _, table := range tenantBackupPublicArrayTables {
		tables = append(tables, [2]string{"public." + table, table})
	}
	for _, table := range tenancy.TenantScopedTableNames() {
		qualified, err := tenancy.TenantQualifiedTable(table)
		if err != nil {
			return nil, err
		}
		tables = append(tables, [2]string{qualified, table})
	}
	return tables, nil
}

func writeDataExportTables(archive *zip.Writer, snapshot tenantBackupSnapshot, now time.Time) ([]dataExportTableSummary, error) {
	tables, err := dataExportTables()
	if err != nil {
		return nil, err
	}
	summaries := make([]dataExportTableSummary, 0, len(tables))
	for _, table := range tables {
		qualified, name := table[0], table[1]
		raw, ok := snapshot.TenantTables[name]
		if strings.HasPrefix(qualified, "public.") {
			raw, ok = snapshot.PublicTables[name]
		}
		if !ok {
			return nil, errors.New("快照缺少数据表 " + qualified)
		}
		rows, err := redactDataExportTable(qualified, raw)
		if err != nil {
			return nil, err
		}
		if err := writeDataExportRows(archive, "tables/"+qualified+".json", now, rows); err != nil {
			return nil, err
		}
		summaries = append(summaries, dataExportTableSummary{Name: qualified, Rows: len(rows)})
	}
	return summaries, nil
}

// writeDataExportRows 把一张表写成 JSON 数组，每行一个对象。
func writeDataExportRows(archive *zip.Writer, name string, now time.Time, rows []map[string]json.RawMessage) error {
	writer, err := archive.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: now})
	if err != nil {
		return err
	}
	if _, err := io.WriteString(writer, "["); err != nil {
		return err
	}
	for i, row := range rows {
		separator := "\n"
		if i > 0 {
			separator = ",\n"
		}
		encoded, err := json.Marshal(row)
		if err != nil {
			return err
		}
		if _, err := io.WriteString(writer, separator); err != nil {
			return err
		}
		if _, err := writer.Write(encoded); err != nil {
			return err
		}
	}
	_, err = io.WriteString(writer, "\n]\n")
	return err
}

func writeDataExportEntry(archive *zip.Writer, name string, now time.Time, content []byte) error {
	writer, err := archive.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: now})
	if err != nil {
		return err
	}
	_, err = writer.Write(content)
	return err
}

// writeDataExportAttachments 按附件 ID 顺序逐个打开附件流并写入 zip（不压缩，附件大多已是压缩格式）。
// 打不开的附件记为缺失；读到一半失败或大小与记录不一致的记为不完整。写 zip 失败或任务取消时整个导出失败。
func writeDataExportAttachments(ctx context.Context, archive *zip.Writer, tenantId string, raw json.RawMessage, now time.Time) (dataExportAttachmentResult, error) {
	attachments, err := dataExportAttachmentsFromSnapshot(raw)
	if err != nil {
		return dataExportAttachmentResult{}, err
	}
	result := dataExportAttachmentResult{Total: len(attachments), Issues: []dataExportAttachmentIssue{}}
	for _, item := range attachments {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		stream, err := systemattachment.Attachment().OpenForTenant(ctx, tenantId, item.Id)
		if err != nil {
			if ctx.Err() != nil {
				return result, ctx.Err()
			}
			result.Issues = append(result.Issues, dataExportAttachmentIssue{Id: item.Id, Name: item.Name, Reason: "backup.export_attachment_missing"})
			continue
		}
		written, issue, err := copyDataExportAttachment(ctx, archive, dataExportAttachmentEntryName(item.Id, item.Name), now, stream.Reader, stream.Size)
		if err != nil {
			return result, err
		}
		if issue != "" {
			result.Issues = append(result.Issues, dataExportAttachmentIssue{Id: item.Id, Name: item.Name, Reason: issue})
			continue
		}
		result.Count++
		result.Bytes += written
	}
	return result, nil
}

// copyDataExportAttachment 把一个附件流写进 zip 并关闭流。返回的 issue 是读取方面问题的编码（写进说明文件），
// err 是写 zip 失败或任务取消（导出失败）。
func copyDataExportAttachment(ctx context.Context, archive *zip.Writer, name string, now time.Time, reader io.ReadCloser, size int64) (int64, string, error) {
	defer reader.Close()
	writer, err := archive.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store, Modified: now})
	if err != nil {
		return 0, "", err
	}
	target := &dataExportWriteTracker{writer: writer}
	written, copyErr := io.Copy(target, dataExportContextReader{ctx: ctx, reader: io.LimitReader(reader, size+1)})
	switch {
	case target.err != nil:
		return written, "", target.err
	case ctx.Err() != nil:
		return written, "", ctx.Err()
	case copyErr != nil:
		return written, "backup.export_attachment_interrupted", nil
	case written != size:
		return written, "backup.export_attachment_size_mismatch", nil
	}
	return written, "", nil
}

func dataExportAttachmentsFromSnapshot(raw json.RawMessage) ([]dataExportAttachment, error) {
	var rows []dataExportAttachment
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &rows); err != nil {
			return nil, err
		}
	}
	active := make([]dataExportAttachment, 0, len(rows))
	for _, row := range rows {
		if row.DeletedAt == nil && row.Id > 0 {
			active = append(active, row)
		}
	}
	sort.Slice(active, func(i, j int) bool { return active[i].Id < active[j].Id })
	return active, nil
}

// dataExportAttachmentEntryName 是附件在 zip 里的路径：attachments/<附件ID>_<文件名>。附件 ID 保证不重名；
// 文件名去掉路径分隔符和控制字符，限制长度，避免解压时写到目录外。
func dataExportAttachmentEntryName(id int64, name string) string {
	cleaned := strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r == ':' || unicode.IsControl(r) {
			return '_'
		}
		return r
	}, strings.TrimSpace(name))
	cleaned = strings.Trim(cleaned, ". ")
	if runes := []rune(cleaned); len(runes) > dataExportAttachmentNameMax {
		cleaned = string(runes[len(runes)-dataExportAttachmentNameMax:])
	}
	if cleaned == "" {
		cleaned = "file"
	}
	return "attachments/" + strconv.FormatInt(id, 10) + "_" + cleaned
}

func dataExportTenantName(snapshot tenantBackupSnapshot) string {
	var tenant struct {
		Name string `json:"name"`
	}
	_ = json.Unmarshal(snapshot.PublicTables["tenant"], &tenant)
	return tenant.Name
}

type dataExportContextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r dataExportContextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(p)
}

// dataExportWriteTracker 记住写 zip 的错误，区分「附件读不出来」与「导出文件写不进去」。
type dataExportWriteTracker struct {
	writer io.Writer
	err    error
}

func (w *dataExportWriteTracker) Write(p []byte) (int, error) {
	n, err := w.writer.Write(p)
	if err != nil {
		w.err = err
	}
	return n, err
}
