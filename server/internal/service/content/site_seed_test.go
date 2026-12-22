package content

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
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

// platformSiteSeedRows 返回平台租户系统配置种子里官网首页的配置行：键以 site. 开头、由官网设置维护的 JSON 值。
func platformSiteSeedRows(t *testing.T) map[string]string {
	t.Helper()
	source, err := os.ReadFile("../../../manifest/sql/shared.sql")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(source), "\n")
	start := slices.IndexFunc(lines, func(line string) bool { return strings.HasPrefix(line, "INSERT INTO shared.sys_config ") })
	if start < 0 {
		t.Fatal("sys_config seed missing")
	}
	values := map[string]string{}
	for _, line := range lines[start+2:] {
		row := splitSQLTuple(t, line)
		if len(row) != 16 || row[1] != "default" {
			t.Fatalf("unexpected sys_config seed row: %q", row)
		}
		if row[6] == "json" && strings.HasPrefix(row[4], "site.") {
			values[row[4]] = row[5]
		}
		if strings.HasSuffix(strings.TrimSpace(line), ";") {
			break
		}
	}
	return values
}

func TestPlatformSiteSeedSectionsAreValid(t *testing.T) {
	seeds := platformSiteSeedRows(t)
	var seo model.CmsSiteSeoInput
	if err := json.Unmarshal([]byte(seeds[siteSeoKey]), &seo); err != nil || seo.SeoTitle == "" || seo.SeoDescription == "" {
		t.Fatalf("platform SEO seed = %q (%v)", seeds[siteSeoKey], err)
	}
	var codes []string
	for _, code := range SiteSectionCodes {
		raw, ok := seeds[siteSectionKey(code)]
		if !ok {
			continue
		}
		var value siteSectionValue
		if err := json.Unmarshal([]byte(raw), &value); err != nil {
			t.Fatalf("%s seed is not JSON: %v", code, err)
		}
		in := &model.CmsSiteSectionInput{Code: code, Title: value.Title, Subtitle: value.Subtitle, Content: value.Content, Image: value.Image, LinkUrl: value.LinkUrl, Extra: value.Extra, Status: value.Status}
		out, err := NormalizeSiteSection(in)
		if err != nil {
			t.Fatalf("%s seed invalid: %v", code, err)
		}
		if !reflect.DeepEqual(out.Extra, value.Extra) {
			t.Fatalf("%s seed extra is not normalized:\n got %#v\nwant %#v", code, value.Extra, out.Extra)
		}
		if !SiteSectionVisible(out.Code, out.Status, out.Title, out.Extra) {
			t.Fatalf("%s seed would be hidden", code)
		}
		codes = append(codes, code)
	}
	if want := []string{"hero", "features", "showcase", "cta", "footer"}; !reflect.DeepEqual(codes, want) {
		t.Fatalf("platform seed codes = %v, want %v", codes, want)
	}
}
