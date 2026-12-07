package tablefile

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

var sampleRows = [][]string{
	{"名称", "编号", "备注", "状态"},
	{"张三", "2129953577483894784", `=HYPERLINK("http://x")`, "启用"},
	{"李四, 北京", "-12.5", "-", "停用"},
}

func TestWriteXLSXKeepsEveryCellAsDisplayedText(t *testing.T) {
	var buffer bytes.Buffer
	if err := Write(&buffer, FormatXLSX, sampleRows); err != nil {
		t.Fatal(err)
	}
	file, err := excelize.OpenReader(&buffer)
	if err != nil {
		t.Fatalf("written file is not a valid xlsx: %v", err)
	}
	defer file.Close()
	rows, err := file.GetRows(sheetName)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != len(sampleRows) {
		t.Fatalf("rows = %d, want %d", len(rows), len(sampleRows))
	}
	for rowIndex, row := range sampleRows {
		for columnIndex, want := range row {
			if got := rows[rowIndex][columnIndex]; got != want {
				t.Fatalf("cell (%d,%d) = %q, want %q", rowIndex, columnIndex, got, want)
			}
		}
	}
	// 以 = 开头的内容只是文字，不是公式；长编号是文字，不会变成科学计数法。
	if formula, _ := file.GetCellFormula(sheetName, "C2"); formula != "" {
		t.Fatalf("C2 became a formula: %q", formula)
	}
	if kind, _ := file.GetCellType(sheetName, "B2"); kind == excelize.CellTypeNumber {
		t.Fatal("a long id must stay text")
	}
	panes, err := file.GetPanes(sheetName)
	if err != nil || !panes.Freeze || panes.YSplit != 1 {
		t.Fatalf("panes = %+v, %v; want the header row frozen", panes, err)
	}
	style, _ := file.GetCellStyle(sheetName, "A1")
	if definition, err := file.GetStyle(style); err != nil || definition.Font == nil || !definition.Font.Bold {
		t.Fatalf("header style = %+v, %v; want bold", definition, err)
	}
	if width, _ := file.GetColWidth(sheetName, "B"); width < 20 || width > maxColumnWidth {
		t.Fatalf("column B width = %v, want it sized to the id", width)
	}
}

func TestWriteCSVNeutralizesFormulasButKeepsNumbers(t *testing.T) {
	var buffer bytes.Buffer
	if err := Write(&buffer, FormatCSV, sampleRows); err != nil {
		t.Fatal(err)
	}
	want := "\xef\xbb\xbf名称,编号,备注,状态\r\n" +
		"张三,2129953577483894784,\"'=HYPERLINK(\"\"http://x\"\")\",启用\r\n" +
		"\"李四, 北京\",-12.5,'-,停用\r\n"
	if got := buffer.String(); got != want {
		t.Fatalf("csv = %q, want %q", got, want)
	}
}

func TestValidateRejectsEmptyAndOversizedTables(t *testing.T) {
	tooManyRows := make([][]string, MaxRows+1)
	for index := range tooManyRows {
		tooManyRows[index] = []string{"x"}
	}
	for name, test := range map[string]struct {
		rows [][]string
		want error
	}{
		"no rows":          {nil, ErrEmpty},
		"empty header":     {[][]string{{}}, ErrEmpty},
		"too many rows":    {tooManyRows, ErrTooManyRows},
		"too many columns": {[][]string{make([]string, MaxColumns+1)}, ErrTooManyColumns},
		"cell too long":    {[][]string{{strings.Repeat("长", MaxCellRunes+1)}}, ErrCellTooLong},
	} {
		if err := Validate(test.rows); !errors.Is(err, test.want) {
			t.Fatalf("%s: Validate = %v, want %v", name, err, test.want)
		}
	}
	if err := Validate(sampleRows); err != nil {
		t.Fatalf("sample rows rejected: %v", err)
	}
}
