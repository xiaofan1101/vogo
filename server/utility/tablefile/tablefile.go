// Package tablefile 把列表「导出」的内容写成 CSV 或 XLSX 文件。内容由前端从页面上取：第一行是表头，
// 其余每行一条数据，文字和页面上显示的一样（状态显示文字而不是编码）。XLSX 用 excelize 生成，
// 与 HotGo 等 GoFrame 项目的做法一致。
package tablefile

import (
	"encoding/csv"
	"errors"
	"io"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"
)

const (
	FormatCSV  = "csv"
	FormatXLSX = "xlsx"

	// MaxRows 含表头：列表一页最多几百行，勾选的行不会多于一页，5000 行足够并挡住异常的大请求。
	MaxRows = 5001
	// MaxColumns 是列数上限，列表一般十几列。
	MaxColumns = 200
	// MaxCellRunes 是 Excel 单元格能放的最多字符数。
	MaxCellRunes = 32767

	sheetName = "Sheet1"
	// 列宽按每列最长的文字估算（中文按两个字符宽），限制在 8 到 60 之间。
	minColumnWidth = 8
	maxColumnWidth = 60
)

var (
	// ErrEmpty 表示没有表头。
	ErrEmpty = errors.New("tablefile: no header row")
	// ErrTooManyRows、ErrTooManyColumns、ErrCellTooLong 表示内容超过上限。
	ErrTooManyRows    = errors.New("tablefile: too many rows")
	ErrTooManyColumns = errors.New("tablefile: too many columns")
	ErrCellTooLong    = errors.New("tablefile: cell too long")

	plainNumber = regexp.MustCompile(`^[+-]?\d+(?:\.\d+)?$`)
)

// Validate 检查表格内容的大小：至少有表头，行数、列数、单元格长度不超过上限。
func Validate(rows [][]string) error {
	if len(rows) == 0 || len(rows[0]) == 0 {
		return ErrEmpty
	}
	if len(rows) > MaxRows {
		return ErrTooManyRows
	}
	for _, row := range rows {
		if len(row) > MaxColumns {
			return ErrTooManyColumns
		}
		for _, value := range row {
			if utf8.RuneCountInString(value) > MaxCellRunes {
				return ErrCellTooLong
			}
		}
	}
	return nil
}

// ContentType 返回文件的 MIME 类型。
func ContentType(format string) string {
	if format == FormatXLSX {
		return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	}
	return "text/csv; charset=utf-8"
}

// Write 按格式写出表格；不认识的格式按 CSV。调用前应先 Validate。
func Write(w io.Writer, format string, rows [][]string) error {
	if format == FormatXLSX {
		return writeXLSX(w, rows)
	}
	return writeCSV(w, rows)
}

// writeCSV 写出带 BOM 的 CSV（Excel 打开时中文不乱码）；以 = + - @ 开头又不是纯数字的单元格前面加单引号，
// 防止 Excel 当公式执行（CSV 注入）。
func writeCSV(w io.Writer, rows [][]string) error {
	if _, err := w.Write([]byte{0xEF, 0xBB, 0xBF}); err != nil {
		return err
	}
	writer := csv.NewWriter(w)
	writer.UseCRLF = true
	for _, row := range rows {
		safe := make([]string, len(row))
		for index, value := range row {
			safe[index] = neutralizeFormula(value)
		}
		if err := writer.Write(safe); err != nil {
			return err
		}
	}
	writer.Flush()
	return writer.Error()
}

func neutralizeFormula(value string) string {
	if value == "" || plainNumber.MatchString(value) {
		return value
	}
	switch value[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + value
	}
	return value
}

// writeXLSX 用 excelize 的流式写入生成 XLSX：表头加粗并冻结，列宽按内容估算。单元格都按文字写入，
// excelize 只有显式写公式时才生成公式，所以 = 开头的内容不会被当公式执行；长数字编号也不会被转成科学计数法。
func writeXLSX(w io.Writer, rows [][]string) (err error) {
	file := excelize.NewFile()
	defer func() {
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
	}()
	stream, err := file.NewStreamWriter(sheetName)
	if err != nil {
		return err
	}
	headerStyle, err := file.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true},
		Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"#F2F2F2"}},
	})
	if err != nil {
		return err
	}
	for index, width := range columnWidths(rows) {
		if err := stream.SetColWidth(index+1, index+1, width); err != nil {
			return err
		}
	}
	if err := stream.SetPanes(&excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"}); err != nil {
		return err
	}
	for rowIndex, row := range rows {
		cells := make([]any, len(row))
		for columnIndex, value := range row {
			cell := excelize.Cell{Value: value}
			if rowIndex == 0 {
				cell.StyleID = headerStyle
			}
			cells[columnIndex] = cell
		}
		name, err := excelize.CoordinatesToCellName(1, rowIndex+1)
		if err != nil {
			return err
		}
		if err := stream.SetRow(name, cells); err != nil {
			return err
		}
	}
	if err := stream.Flush(); err != nil {
		return err
	}
	return file.Write(w)
}

func columnWidths(rows [][]string) []float64 {
	var widths []float64
	for _, row := range rows {
		for index, value := range row {
			for len(widths) <= index {
				widths = append(widths, minColumnWidth)
			}
			widths[index] = max(widths[index], displayWidth(value)+2)
		}
	}
	for index := range widths {
		widths[index] = min(widths[index], maxColumnWidth)
	}
	return widths
}

// displayWidth 估算文字在 Excel 里占的宽度：中日韩等全角字符算两个字符宽；多行文字取最长的一行。
func displayWidth(value string) float64 {
	longest := 0.0
	for _, line := range strings.Split(value, "\n") {
		width := 0.0
		for _, r := range line {
			if r >= 0x2E80 {
				width += 2
			} else {
				width++
			}
		}
		longest = max(longest, width)
	}
	return longest
}
