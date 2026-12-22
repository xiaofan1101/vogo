package csvio

import (
	"bytes"
	"strings"
	"testing"

	"vogo/internal/library/i18n"
)

var testUserColumns = []string{"username", "password", "gender", "status"}

// 导出的文件填好密码就能导回来：任一语言的表头和取值都认得，不要求和导入人的界面语言相同。
func TestExportedNamesAreRecognisedByTheImportInEveryLanguage(t *testing.T) {
	columns := NewImportColumns("user", testUserColumns)
	for _, lang := range i18n.Languages {
		var file bytes.Buffer
		writer, err := newCSVDownloadWriter(&file, lang)
		if err != nil {
			t.Fatal(err)
		}
		if err = writer.WriteHeader("user", testUserColumns); err != nil {
			t.Fatal(err)
		}
		if err = writer.Write([]string{"alice", "secret", writer.ValueName("gender", "2"), writer.ValueName("enabled", "2")}); err != nil {
			t.Fatal(err)
		}
		if err = writer.Flush(); err != nil {
			t.Fatal(err)
		}
		if lang == i18n.ZhCN && !strings.Contains(file.String(), "用户名,密码,性别,状态\nalice,secret,女,停用") {
			t.Fatalf("exported file = %q", file.String())
		}
		rows, err := DecodeCSVImport(&file, columns, []string{"username", "password"}, 10)
		if err != nil || len(rows) != 1 {
			t.Fatalf("%s: rows = %+v, %v", lang, rows, err)
		}
		row := rows[0].Values
		if row["username"] != "alice" || row["password"] != "secret" || ImportValueCode("gender", row["gender"]) != "2" || ImportValueCode("enabled", row["status"]) != "2" {
			t.Fatalf("%s: row = %+v", lang, row)
		}
	}
}

// 导入模板用列名和代码；没有登记的表头、取值原样保留，由后面的校验报错。
func TestImportStillReadsColumnNamesAndCodes(t *testing.T) {
	rows, err := DecodeCSVImport(strings.NewReader("username,password,status,别的列\nalice,secret,1,x\n"), NewImportColumns("user", testUserColumns), []string{"username", "password"}, 10)
	if err != nil || rows[0].Values["status"] != "1" || rows[0].Values["别的列"] != "x" {
		t.Fatalf("rows = %+v, %v", rows, err)
	}
	if got := ImportValueCode("gender", " 1 "); got != "1" {
		t.Fatalf("gender code = %q", got)
	}
	if got := ImportValueCode("gender", "其他"); got != "其他" {
		t.Fatalf("unknown gender = %q", got)
	}
}
