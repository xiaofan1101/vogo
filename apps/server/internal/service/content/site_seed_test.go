package content

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"vogo/internal/model"
)

// splitSQLTuple 把单行 VALUES 元组拆成字段，支持单引号字符串中用两个连续单引号表示的转义。
func splitSQLTuple(t *testing.T, row string) []string {
	t.Helper()
	row = strings.TrimSuffix(strings.TrimSuffix(strings.TrimSpace(row), ";"), ",")
	row = strings.TrimSuffix(strings.TrimPrefix(row, "("), ")")
	var fields []string
	var current strings.Builder
	quoted := false
	for i := 0; i < len(row); i++ {
		c := row[i]
		switch {
		case c == '\'' && quoted && i+1 < len(row) && row[i+1] == '\'':
			current.WriteByte('\'')
			i++
		case c == '\'':
			quoted = !quoted
		case c == ',' && !quoted:
			fields = append(fields, strings.TrimSpace(current.String()))
			current.Reset()
		default:
			current.WriteByte(c)
		}
	}
	return append(fields, strings.TrimSpace(current.String()))
}

func platformSiteSeedRows(t *testing.T) [][]string {
	t.Helper()
	source, err := os.ReadFile("../../../manifest/sql/shared.sql")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(source), "\n")
	start := slices.IndexFunc(lines, func(line string) bool { return strings.HasPrefix(line, "INSERT INTO shared.cms_block ") })
	if start < 0 {
		t.Fatal("cms_block seed missing")
	}
	var rows [][]string
	for _, line := range lines[start+2:] {
		rows = append(rows, splitSQLTuple(t, line))
		if strings.HasSuffix(strings.TrimSpace(line), ";") {
			break
		}
	}
	return rows
}

func TestPlatformSiteSeedSectionsAreValid(t *testing.T) {
	var codes []string
	for _, row := range platformSiteSeedRows(t) {
		if len(row) != 18 || row[1] != "default" || row[2] != "home" {
			t.Fatalf("unexpected seed row: %q", row)
		}
		extraJSON := strings.TrimSuffix(row[9], "::jsonb")
		var extra map[string]interface{}
		if err := json.Unmarshal([]byte(extraJSON), &extra); err != nil {
			t.Fatalf("%s extra is not JSON: %v", row[3], err)
		}
		status, _ := strconv.Atoi(row[10])
		in := &model.CmsSiteSectionInput{Code: row[3], Title: row[4], Subtitle: row[5], Content: row[6], Image: row[7], LinkUrl: row[8], Extra: extra, Status: status}
		out, err := NormalizeSiteSection(in)
		if err != nil {
			t.Fatalf("%s seed invalid: %v", row[3], err)
		}
		if !reflect.DeepEqual(out.Extra, extra) {
			t.Fatalf("%s seed extra is not normalized:\n got %#v\nwant %#v", row[3], extra, out.Extra)
		}
		if !SiteSectionVisible(out.Code, out.Status, out.Title, out.Extra) {
			t.Fatalf("%s seed would be hidden", row[3])
		}
		codes = append(codes, row[3])
	}
	if want := []string{"hero", "features", "showcase", "cta", "footer"}; !reflect.DeepEqual(codes, want) {
		t.Fatalf("platform seed codes = %v, want %v", codes, want)
	}
}
