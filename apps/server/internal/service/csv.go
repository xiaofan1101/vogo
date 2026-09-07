package service

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/model"
)

const (
	maxCSVImportBytes             = 5 << 20
	maxCSVExportBytes       int64 = 256 << 20
	maxConcurrentCSVExports       = 4
)

var csvExportSlots = make(chan struct{}, maxConcurrentCSVExports)

// CSVDownload 表示已完整暂存、关闭后自动删除私有临时文件的 CSV 导出。
type CSVDownload struct {
	fieldRefs []string
	file      *os.File
	path      string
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
		removeErr := os.Remove(d.path)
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
	if int64(len(content)) > maxCSVExportBytes-w.written {
		return 0, gerror.NewCodef(
			gcode.New(consts.CodeParamInvalid, "", nil),
			"CSV 导出文件不能超过 %d MB，请缩小导出范围",
			maxCSVExportBytes>>20,
		)
	}
	written, err := w.output.Write(content)
	w.written += int64(written)
	return written, err
}

type csvDownloadWriter struct {
	selectRow      func([]string) ([]string, error)
	validateFields func() error
	output         io.Writer
	writer         *csv.Writer
}

func newCSVDownloadWriter(output io.Writer) (*csvDownloadWriter, error) {
	if output == nil {
		return nil, fmt.Errorf("CSV 输出不能为空")
	}
	if _, err := output.Write([]byte{0xEF, 0xBB, 0xBF}); err != nil {
		return nil, err
	}
	return &csvDownloadWriter{output: output, writer: csv.NewWriter(output)}, nil
}

func (w *csvDownloadWriter) Write(row []string) error {
	if w.selectRow != nil {
		var err error
		row, err = w.selectRow(row)
		if err != nil {
			return err
		}
	}
	safeRow := make([]string, len(row))
	for index, value := range row {
		safeRow[index] = neutralizeCSVFormula(value)
	}
	return w.writer.Write(safeRow)
}

func (w *csvDownloadWriter) Flush() error {
	if w.validateFields != nil {
		if err := w.validateFields(); err != nil {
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

func prepareCSVDownload(ctx context.Context, build func(*csvDownloadWriter) error) (*CSVDownload, int64, error) {
	if build == nil {
		return nil, 0, gerror.New("CSV 导出构建器不能为空")
	}
	release, err := acquireCSVExportSlot(ctx)
	if err != nil {
		return nil, 0, err
	}
	file, err := os.CreateTemp("", "vogo-csv-export-*")
	if err != nil {
		release()
		return nil, 0, gerror.Wrap(err, "创建 CSV 导出临时文件失败")
	}
	download := &CSVDownload{file: file, path: file.Name(), release: release}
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
	writer, err := newCSVDownloadWriter(&boundedCSVExportWriter{output: file})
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
	writer, err := newCSVDownloadWriter(&buffer)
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

func parseCSVInt64List(value string) ([]int64, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	parts := strings.Split(value, ",")
	result := make([]int64, 0, len(parts))
	for _, part := range parts {
		id, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64)
		if err != nil || id <= 0 {
			return nil, fmt.Errorf("无效的 ID: %s", strings.TrimSpace(part))
		}
		result = append(result, id)
	}
	return result, nil
}

func parseCSVInt64(value string, fallback int64) (int64, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("无效的 ID: %s", value)
	}
	return parsed, nil
}

func parseCSVInt(value string, fallback int) (int, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("无效的整数: %s", value)
	}
	return parsed, nil
}

func parseCSVStatus(value string, fallback int) (int, error) {
	status, err := parseCSVInt(value, fallback)
	if err != nil {
		return 0, err
	}
	if status != 1 && status != 2 {
		return 0, fmt.Errorf("状态只能是 1 或 2")
	}
	return status, nil
}

func parseCSVOptionalTime(value string) (*gtime.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	parsed, err := gtime.StrToTime(value)
	if err != nil {
		return nil, fmt.Errorf("无效的时间: %s", value)
	}
	return parsed, nil
}

func firstCSVImportError(errors ...error) error {
	for _, err := range errors {
		if err != nil {
			return err
		}
	}
	return nil
}

func appendCSVImportFailure(result *model.CSVImportResult, line int, err error) {
	result.Failed++
	if len(result.Errors) < 50 {
		result.Errors = append(result.Errors, fmt.Sprintf("第 %d 行: %v", line, err))
	}
}

func safeCSVWriteError(err error) error {
	if err == nil {
		return nil
	}
	if gerror.Code(err).Code() == gcode.CodeNil.Code() {
		return fmt.Errorf("写入失败")
	}
	return err
}

func csvImportClientError(err error) error {
	return gerror.WrapCode(gcode.New(consts.CodeParamInvalid, "", nil), err, "CSV 文件格式无效")
}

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

func decodeCSVImport(reader io.Reader, requiredHeaders []string, maxRows int) ([]map[string]string, error) {
	content, err := io.ReadAll(io.LimitReader(reader, maxCSVImportBytes+1))
	if err != nil {
		return nil, err
	}
	if len(content) > maxCSVImportBytes {
		return nil, fmt.Errorf("CSV 文件不能超过 %d MB", maxCSVImportBytes>>20)
	}

	csvReader := csv.NewReader(bytes.NewReader(content))
	csvReader.FieldsPerRecord = -1
	csvReader.TrimLeadingSpace = true
	header, err := csvReader.Read()
	if err == io.EOF {
		return nil, fmt.Errorf("CSV 文件为空")
	}
	if err != nil {
		return nil, fmt.Errorf("读取 CSV 表头失败: %w", err)
	}

	headerIndex := make(map[string]int, len(header))
	for index, name := range header {
		name = strings.TrimSpace(strings.TrimPrefix(name, "\ufeff"))
		if name == "" {
			return nil, fmt.Errorf("CSV 第 %d 列表头为空", index+1)
		}
		if _, exists := headerIndex[name]; exists {
			return nil, fmt.Errorf("CSV 表头重复: %s", name)
		}
		header[index] = name
		headerIndex[name] = index
	}
	for _, name := range requiredHeaders {
		if _, exists := headerIndex[name]; !exists {
			return nil, fmt.Errorf("CSV 缺少必填列: %s", name)
		}
	}

	rows := make([]map[string]string, 0)
	for line := 2; ; line++ {
		record, readErr := csvReader.Read()
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return nil, fmt.Errorf("读取 CSV 第 %d 行失败: %w", line, readErr)
		}
		if len(record) > len(header) {
			return nil, fmt.Errorf("CSV 第 %d 行列数超过表头", line)
		}
		row := make(map[string]string, len(header))
		empty := true
		for index, name := range header {
			value := ""
			if index < len(record) {
				value = strings.TrimSpace(record[index])
			}
			if value != "" {
				empty = false
			}
			row[name] = value
		}
		if empty {
			continue
		}
		rows = append(rows, row)
		if len(rows) > maxRows {
			return nil, fmt.Errorf("CSV 最多允许导入 %d 行", maxRows)
		}
	}
	return rows, nil
}
