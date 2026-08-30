package service

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/model"
)

const maxCSVImportBytes = 5 << 20

type csvDownloadWriter struct {
	output io.Writer
	writer *csv.Writer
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
	safeRow := make([]string, len(row))
	for index, value := range row {
		safeRow[index] = neutralizeCSVFormula(value)
	}
	return w.writer.Write(safeRow)
}

func (w *csvDownloadWriter) Flush() error {
	w.writer.Flush()
	if err := w.writer.Error(); err != nil {
		return err
	}
	if flusher, ok := w.output.(interface{ Flush() }); ok {
		flusher.Flush()
	}
	return nil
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
