package csvio

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/library/datadir"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/safelog"
	"vogo/internal/model"
)

const (
	// MaxCSVImportBytes 同时约束请求体、扫描前的文件大小和解析器实际读取的内容。
	MaxCSVImportBytes = 5 << 20
	// 导入模板只有十几列；限制表头列数，否则每行都按表头宽度分配，小文件就能占满内存。
	maxCSVImportColumns           = 100
	MaxCSVExportBytes       int64 = 256 << 20
	maxConcurrentCSVExports       = 4
)

var csvExportSlots = make(chan struct{}, maxConcurrentCSVExports)

// CSVDownload 表示已完整暂存、关闭后自动删除私有临时文件的 CSV 导出。
type CSVDownload struct {
	FieldRefs []string
	file      *os.File
	Path      string
	release   func()
	closeOnce sync.Once
	closeErr  error
}

// Read 读取已完成的导出内容，不暴露临时路径。
func (d *CSVDownload) Read(buffer []byte) (int, error) {
	return d.file.Read(buffer)
}

// WriteResponse 将完整导出写入响应，并在成功或失败后清理临时文件。
func (d *CSVDownload) WriteResponse(output io.Writer) error {
	defer func() {
		_ = d.Close()
	}()
	if output == nil {
		return gerror.New("CSV 响应输出不能为空")
	}
	_, writeErr := io.Copy(output, d)
	closeErr := d.Close()
	if writeErr != nil && closeErr != nil {
		return gerror.Wrap(errors.Join(writeErr, closeErr), "写入 CSV 响应且清理临时文件失败")
	}
	if writeErr != nil {
		return gerror.Wrap(writeErr, "写入 CSV 响应失败")
	}
	return closeErr
}

// Close 在响应结束后删除私有临时文件。
func (d *CSVDownload) Close() error {
	if d == nil {
		return nil
	}
	d.closeOnce.Do(func() {
		if d.release != nil {
			defer d.release()
		}
		closeErr := d.file.Close()
		removeErr := os.Remove(d.Path)
		if os.IsNotExist(removeErr) {
			removeErr = nil
		}
		if err := errors.Join(closeErr, removeErr); err != nil {
			d.closeErr = gerror.Wrap(err, "清理 CSV 临时文件失败")
		}
	})
	return d.closeErr
}

type boundedCSVExportWriter struct {
	output  io.Writer
	written int64
}

func (w *boundedCSVExportWriter) Write(content []byte) (int, error) {
	if int64(len(content)) > MaxCSVExportBytes-w.written {
		return 0, inputerror.Invalid("export.csv_too_large", i18n.Params{"max": MaxCSVExportBytes >> 20})
	}
	written, err := w.output.Write(content)
	w.written += int64(written)
	return written, err
}

type CsvDownloadWriter struct {
	SelectRow      func([]string) ([]string, error)
	ValidateFields func() error
	output         io.Writer
	writer         *csv.Writer
	// lang 是导出文件的语言：内置数据编码（内置角色、部门名等）按它换成译文。
	lang i18n.Lang
}

func newCSVDownloadWriter(output io.Writer, lang i18n.Lang) (*CsvDownloadWriter, error) {
	if output == nil {
		return nil, gerror.New("CSV 输出不能为空")
	}
	if _, err := output.Write([]byte{0xEF, 0xBB, 0xBF}); err != nil {
		return nil, err
	}
	return &CsvDownloadWriter{output: output, writer: csv.NewWriter(output), lang: lang}, nil
}

func (w *CsvDownloadWriter) Write(row []string) error {
	return w.writeRow(row, nil)
}

// WriteHeader 写表头：先按列名去掉没有权限的列，再把留下的列名换成 title 返回的文字。
func (w *CsvDownloadWriter) WriteHeader(columns []string, title func(column string) string) error {
	return w.writeRow(columns, title)
}

func (w *CsvDownloadWriter) writeRow(row []string, text func(string) string) error {
	if w.SelectRow != nil {
		var err error
		row, err = w.SelectRow(row)
		if err != nil {
			return err
		}
	}
	safeRow := make([]string, len(row))
	for index, value := range row {
		if text != nil {
			value = text(value)
		}
		safeRow[index] = neutralizeCSVFormula(i18n.SeedText(w.lang, value))
	}
	return w.writer.Write(safeRow)
}

func (w *CsvDownloadWriter) Flush() error {
	if w.ValidateFields != nil {
		if err := w.ValidateFields(); err != nil {
			return err
		}
	}

	w.writer.Flush()
	if err := w.writer.Error(); err != nil {
		return err
	}
	if flusher, ok := w.output.(interface{ Flush() }); ok {
		flusher.Flush()
	}
	return nil
}

func acquireCSVExportSlot(ctx context.Context) (func(), error) {
	if ctx == nil {
		return nil, gerror.New("CSV 导出上下文不能为空")
	}
	select {
	case csvExportSlots <- struct{}{}:
		var once sync.Once
		return func() {
			once.Do(func() {
				<-csvExportSlots
			})
		}, nil
	case <-ctx.Done():
		return nil, gerror.Wrap(ctx.Err(), "等待 CSV 导出资源失败")
	}
}

func PrepareCSVDownload(ctx context.Context, build func(*CsvDownloadWriter) error) (*CSVDownload, int64, error) {
	if build == nil {
		return nil, 0, gerror.New("CSV 导出构建器不能为空")
	}
	release, err := acquireCSVExportSlot(ctx)
	if err != nil {
		return nil, 0, err
	}
	tmpDir, err := datadir.Ensure(datadir.Tmp)
	if err != nil {
		release()
		return nil, 0, gerror.Wrap(err, "创建 CSV 导出临时目录失败")
	}
	file, err := os.CreateTemp(tmpDir, "csv-export-*")
	if err != nil {
		release()
		return nil, 0, gerror.Wrap(err, "创建 CSV 导出临时文件失败")
	}
	download := &CSVDownload{file: file, Path: file.Name(), release: release}
	prepared := false
	defer func() {
		if !prepared {
			_ = download.Close()
		}
	}()
	fail := func(cause error) (*CSVDownload, int64, error) {
		if cleanupErr := download.Close(); cleanupErr != nil {
			return nil, 0, gerror.Wrap(errors.Join(cause, cleanupErr), "CSV 导出暂存且清理临时文件失败")
		}
		return nil, 0, cause
	}
	if err := file.Chmod(0o600); err != nil {
		return fail(gerror.Wrap(err, "设置 CSV 导出临时文件权限失败"))
	}
	writer, err := newCSVDownloadWriter(&boundedCSVExportWriter{output: file}, i18n.FromContext(ctx))
	if err != nil {
		return fail(err)
	}
	if err := build(writer); err != nil {
		return fail(err)
	}
	if err := writer.Flush(); err != nil {
		return fail(err)
	}
	info, err := file.Stat()
	if err != nil {
		return fail(gerror.Wrap(err, "读取 CSV 导出临时文件信息失败"))
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return fail(gerror.Wrap(err, "重置 CSV 导出临时文件失败"))
	}
	prepared = true
	return download, info.Size(), nil
}

func encodeCSVForDownload(rows [][]string) ([]byte, error) {
	var buffer bytes.Buffer
	writer, err := newCSVDownloadWriter(&buffer, i18n.Default)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if err := writer.Write(row); err != nil {
			return nil, err
		}
	}
	if err := writer.Flush(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func ParseCSVInt64(value string, fallback int64) (int64, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, inputerror.Invalid("export.csv_id_invalid", i18n.Params{"value": value})
	}
	return parsed, nil
}

func ParseCSVInt(value string, fallback int) (int, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, inputerror.Invalid("export.csv_integer_invalid", i18n.Params{"value": value})
	}
	return parsed, nil
}

func ParseCSVStatus(value string, fallback int) (int, error) {
	status, err := ParseCSVInt(value, fallback)
	if err != nil {
		return 0, err
	}
	if status != 1 && status != 2 {
		return 0, inputerror.Invalid("export.csv_status_invalid")
	}
	return status, nil
}

func ParseCSVOptionalTime(value string) (*gtime.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	parsed, err := gtime.StrToTime(value)
	if err != nil {
		return nil, inputerror.Invalid("export.csv_time_invalid", i18n.Params{"value": value})
	}
	return parsed, nil
}

func FirstCSVImportError(errors ...error) error {
	for _, err := range errors {
		if err != nil {
			return err
		}
	}
	return nil
}

// AppendCSVImportFailure 把一行导入失败写进导入报告，按请求语言显示「第 N 行: 原因」。
// 原因是客户端错误时按请求语言翻译；其余错误原样显示（调用方只传解析错误或经 SafeCSVWriteError 处理过的错误）。
func AppendCSVImportFailure(ctx context.Context, result *model.CSVImportResult, line int, err error) {
	reason := err.Error()
	if _, message, ok := inputerror.ClientText(ctx, err); ok {
		reason = message
	}
	result.Failed++
	result.Errors = append(result.Errors, i18n.T(ctx, "export.csv_row_failed", i18n.Params{"line": line, "reason": reason}))
}

// SafeCSVWriteError 只把客户端错误的提示写进导入报告，不带内层错误的细节；按编码创建的报错保留编码，
// 写进报告时按请求语言翻译。数据库等内部错误可能带完整 SQL 和参数，只记日志。
func SafeCSVWriteError(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	if inputerror.IsClientError(err) {
		code := gerror.Code(err).Code()
		if keyed, isKeyed := inputerror.Message(err); isKeyed {
			return inputerror.New(code, keyed.Key, keyed.Params)
		}
		// 提示是数据（不是编码）的客户端报错：只保留最外层的提示和错误码，去掉内层细节。
		return gerror.NewCode(gcode.New(code, "", nil), strings.TrimSpace(gerror.Current(err).Error()))
	}
	g.Log().Warningf(ctx, "导入写入失败 error=%s", safelog.DiagnosticError(err))
	return inputerror.Invalid("export.csv_write_failed")
}

// CsvImportClientError 把解析 CSV 的错误包装成给调用方看的「CSV 文件格式无效」；具体原因保留在错误链里供服务端日志使用。
func CsvImportClientError(err error) error {
	return gerror.WrapCode(gcode.New(consts.CodeParamInvalid, csvFormatInvalidKey, nil), err, i18n.Text(i18n.Default, csvFormatInvalidKey, nil))
}

// csvFormatInvalidKey 是 CSV 文件无法解析时给调用方的提示编码。
const csvFormatInvalidKey = "export.csv_format_invalid"

func neutralizeCSVFormula(value string) string {
	trimmed := strings.TrimLeft(value, " \t\r\n")
	if trimmed == "" {
		return value
	}
	switch trimmed[0] {
	case '=', '+', '-', '@':
		return "'" + value
	default:
		return value
	}
}

// restoreCSVFormulaValue 去掉导出时为防公式注入加上的单引号，导出的文件可以原样导回。
func restoreCSVFormulaValue(value string) string {
	rest, ok := strings.CutPrefix(value, "'")
	if !ok {
		return value
	}
	if neutralizeCSVFormula(rest) == value {
		return rest
	}
	return value
}

// CSVImportRow 是导入文件里的一行；Line 是它在文件里的行号，错误报告按它定位。
type CSVImportRow struct {
	Line   int
	Values map[string]string
}

func DecodeCSVImport(reader io.Reader, requiredHeaders []string, maxRows int) ([]CSVImportRow, error) {
	content, err := io.ReadAll(io.LimitReader(reader, MaxCSVImportBytes+1))
	if err != nil {
		return nil, err
	}
	if len(content) > MaxCSVImportBytes {
		return nil, gerror.Newf("CSV 文件不能超过 %d MB", MaxCSVImportBytes>>20)
	}

	csvReader := csv.NewReader(bytes.NewReader(content))
	csvReader.FieldsPerRecord = -1
	csvReader.TrimLeadingSpace = true
	header, err := csvReader.Read()
	if err == io.EOF {
		return nil, gerror.New("CSV 文件为空")
	}
	if err != nil {
		return nil, gerror.Wrap(err, "读取 CSV 表头失败")
	}

	if len(header) > maxCSVImportColumns {
		return nil, gerror.Newf("CSV 最多允许 %d 列", maxCSVImportColumns)
	}
	headerIndex := make(map[string]int, len(header))
	for index, name := range header {
		name = strings.TrimSpace(strings.TrimPrefix(name, "\ufeff"))
		if name == "" {
			return nil, gerror.Newf("CSV 第 %d 列表头为空", index+1)
		}
		if _, exists := headerIndex[name]; exists {
			return nil, gerror.Newf("CSV 表头重复: %s", name)
		}
		header[index] = name
		headerIndex[name] = index
	}
	for _, name := range requiredHeaders {
		if _, exists := headerIndex[name]; !exists {
			return nil, gerror.Newf("CSV 缺少必填列: %s", name)
		}
	}

	rows := make([]CSVImportRow, 0)
	for {
		record, readErr := csvReader.Read()
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return nil, gerror.Wrap(readErr, "读取 CSV 失败")
		}
		// 空行会被跳过、带引号的值可以跨行，行号取这条记录在文件里的起始行。
		line, _ := csvReader.FieldPos(0)
		if len(record) > len(header) {
			return nil, gerror.Newf("CSV 第 %d 行列数超过表头", line)
		}
		row := make(map[string]string, len(header))
		empty := true
		for index, name := range header {
			value := ""
			if index < len(record) {
				value = restoreCSVFormulaValue(strings.TrimSpace(record[index]))
			}
			if value != "" {
				empty = false
			}
			row[name] = value
		}
		if empty {
			continue
		}
		rows = append(rows, CSVImportRow{Line: line, Values: row})
		if len(rows) > maxRows {
			return nil, gerror.Newf("CSV 最多允许导入 %d 行", maxRows)
		}
	}
	return rows, nil
}
