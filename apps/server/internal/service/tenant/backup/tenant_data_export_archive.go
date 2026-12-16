package backup

import (
	"archive/zip"
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/library/i18n"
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
	DeletedAt *string `json:"deleted_at,omitempty"`
}

// writeTenantDataExport 生成一个 zip：tables/ 下每张表一个 JSONL 文件（每行一个 JSON 对象，来自同一个数据库快照、已剔除密钥列），
// attachments/ 下是全部未删除附件的原文件（逐个流式写入，不整份读入内存），最后写说明文件 README.md。表和备份一样按批从数据库读、
// 逐行写进 zip（backup_archive.go）；附件清单在读附件表时先写进临时文件，快照事务结束后再按它逐个复制附件，不在快照里等附件下载。
// 附件缺失或读取失败不影响导出，记在说明文件里；写文件失败或任务被取消时删除半成品。说明文件按 lang 生成。
func writeTenantDataExport(ctx context.Context, tenantId, path string, now time.Time, lang i18n.Lang) (int64, error) {
	spool, err := newDataExportAttachmentSpool()
	if err != nil {
		return 0, err
	}
	defer spool.remove()
	return writeBackupArchiveFile(ctx, path, now, func(archive *backupArchiveWriter) error {
		summary := dataExportSummary{Language: lang, TenantId: tenantId, ExportedAt: now}
		err := readTenantSnapshotTx(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
			sources, err := tenantArchiveTables()
			if err != nil {
				return err
			}
			for _, source := range sources {
				rows, err := writeDataExportTableTx(ctx, tx, archive, source, tenantId, &summary, spool)
				if err != nil {
					return err
				}
				summary.Tables = append(summary.Tables, dataExportTableSummary{Name: source.qualified(), Rows: rows})
			}
			return nil
		})
		if err != nil {
			return err
		}
		if summary.Attachments, err = writeDataExportAttachments(ctx, archive, tenantId, spool); err != nil {
			return err
		}
		return archive.writeEntry("README.md", []byte(renderDataExportReadme(summary)))
	})
}

// writeDataExportTableTx 把一张表写成 JSONL：逐行剔除密钥列后写进 zip，顺带记下租户名称和附件清单，返回行数。
func writeDataExportTableTx(ctx context.Context, tx gdb.TX, archive *backupArchiveWriter, source backupTableSource, tenantId string, summary *dataExportSummary, spool *dataExportAttachmentSpool) (int, error) {
	table, err := archive.createTable(source.schema, source.name)
	if err != nil {
		return 0, err
	}
	qualified := source.qualified()
	isAttachments := source.schema != "public" && source.name == "sys_attachment"
	err = streamTableRowsTx(ctx, tx, source, tenantId, func(line []byte) error {
		if qualified == "public.tenant" {
			summary.TenantName = dataExportTenantName(line)
		}
		if isAttachments {
			if err := spool.add(line); err != nil {
				return err
			}
		}
		redacted, err := redactDataExportRow(qualified, line)
		if err != nil {
			return err
		}
		return table.writeRow(redacted)
	})
	return int(table.table.Rows), err
}

// writeDataExportAttachments 按附件 ID 顺序逐个打开附件流并写入 zip（不压缩，附件大多已是压缩格式）。
// 打不开的附件记为缺失；读到一半失败或大小与记录不一致的记为不完整。写 zip 失败或任务取消时整个导出失败。
func writeDataExportAttachments(ctx context.Context, archive *backupArchiveWriter, tenantId string, spool *dataExportAttachmentSpool) (dataExportAttachmentResult, error) {
	result := dataExportAttachmentResult{Total: spool.count, Issues: []dataExportAttachmentIssue{}}
	err := spool.each(func(item dataExportAttachment) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		stream, err := systemattachment.Attachment().OpenForTenant(ctx, tenantId, item.Id)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			result.Issues = append(result.Issues, dataExportAttachmentIssue{Id: item.Id, Name: item.Name, Reason: "backup.export_attachment_missing"})
			return nil
		}
		written, issue, err := copyDataExportAttachment(ctx, archive, dataExportAttachmentEntryName(item.Id, item.Name), stream.Reader, stream.Size)
		if err != nil {
			return err
		}
		if issue != "" {
			result.Issues = append(result.Issues, dataExportAttachmentIssue{Id: item.Id, Name: item.Name, Reason: issue})
			return nil
		}
		result.Count++
		result.Bytes += written
		return nil
	})
	return result, err
}

// copyDataExportAttachment 把一个附件流写进 zip 并关闭流。返回的 issue 是读取方面问题的编码（写进说明文件），
// err 是写 zip 失败或任务取消（导出失败）。
func copyDataExportAttachment(ctx context.Context, archive *backupArchiveWriter, name string, reader io.ReadCloser, size int64) (int64, string, error) {
	defer reader.Close()
	writer, err := archive.createEntry(name, zip.Store)
	if err != nil {
		return 0, "", err
	}
	target := &dataExportWriteTracker{writer: writer, heartbeat: archive.heartbeat}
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

// dataExportTenantName 从租户行里取出租户名称，写进说明文件。
func dataExportTenantName(line []byte) string {
	var tenant struct {
		Name string `json:"name"`
	}
	_ = json.Unmarshal(line, &tenant)
	return tenant.Name
}

// dataExportAttachmentSpool 是导出期间的附件清单：读附件表时把未删除附件的编号和文件名逐行写进临时文件（附件表按编号排序，
// 清单也是），快照事务结束后按它逐个复制附件。附件可能有几百万个，清单不放内存。
type dataExportAttachmentSpool struct {
	file   *os.File
	writer *bufio.Writer
	count  int
}

func newDataExportAttachmentSpool() (*dataExportAttachmentSpool, error) {
	file, err := os.CreateTemp("", "vogo-data-export-attachments-*.jsonl")
	if err != nil {
		return nil, err
	}
	return &dataExportAttachmentSpool{file: file, writer: bufio.NewWriterSize(file, dataExportWriteBuffer)}, nil
}

// add 记下附件表的一行：已删除的不导出原文件。
func (s *dataExportAttachmentSpool) add(line []byte) error {
	var row dataExportAttachment
	if err := json.Unmarshal(line, &row); err != nil {
		return err
	}
	if row.DeletedAt != nil || row.Id <= 0 {
		return nil
	}
	encoded, err := json.Marshal(dataExportAttachment{Id: row.Id, Name: row.Name})
	if err != nil {
		return err
	}
	if _, err := s.writer.Write(append(encoded, '\n')); err != nil {
		return err
	}
	s.count++
	return nil
}

// each 按记下的顺序逐个交出附件。
func (s *dataExportAttachmentSpool) each(fn func(dataExportAttachment) error) error {
	if err := s.writer.Flush(); err != nil {
		return err
	}
	if _, err := s.file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	lines := bufio.NewReaderSize(s.file, dataExportWriteBuffer)
	for {
		line, err := lines.ReadBytes('\n')
		if errors.Is(err, io.EOF) && len(line) == 0 {
			return nil
		}
		if err != nil {
			return err
		}
		var item dataExportAttachment
		if err := json.Unmarshal(line, &item); err != nil {
			return err
		}
		if err := fn(item); err != nil {
			return err
		}
	}
}

func (s *dataExportAttachmentSpool) remove() {
	_ = s.file.Close()
	_ = os.Remove(s.file.Name())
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
	writer    io.Writer
	err       error
	heartbeat *backupHeartbeat
}

func (w *dataExportWriteTracker) Write(p []byte) (int, error) {
	n, err := w.writer.Write(p)
	w.heartbeat.mark()
	if err != nil {
		w.err = err
	}
	return n, err
}
