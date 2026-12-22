package admin_test

import (
	"go/parser"
	"go/token"
	"reflect"
	"strings"
	"testing"
)

// 判定规则的样例：每个样例包只放一个场景，期望的违规按「包路径.结构体.字段」精确比对。
const boundsDemoShared = `package shared

type Filter struct {
	Value string ` + "`json:\"value\"`" + `
	Field string ` + "`json:\"field\" v:\"max-length:64\"`" + `
}
`

const boundsDemoAPI = `package demo

import (
	"encoding/json"

	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	upload "github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/api/admin/shared"
	"vogo/internal/model"
)

type Ids []int64

type PageInfo struct {
	Page    int    ` + "`json:\"page\"`" + `
	Keyword string ` + "`json:\"keyword\"`" + `
}

type Item struct {
	Name     string ` + "`json:\"name\"`" + `
	Children []Item ` + "`json:\"children\" v:\"max-length:10\"`" + `
}

type BoundedReq struct {
	g.Meta   ` + "`path:\"/bounded\" method:\"post\"`" + `
	Name     string            ` + "`json:\"name\" v:\"required|max-length:128#名称不能为空|名称过长\"`" + `
	Code     *string           ` + "`json:\"code\" valid:\"length:1,64\" v:\"email\"`" + `
	Status   string            ` + "`json:\"status\" v:\"in:a,b\"`" + `
	Day      string            ` + "`json:\"day\" v:\"date\"`" + `
	Email    string            ` + "`json:\"email\" v:\"email|max-length:128\"`" + `
	Pattern  string            ` + "`json:\"pattern\" v:\"regex:^(a|b)$|max-length:8\"`" + `
	Ids      []int64           ` + "`json:\"ids\" v:\"required|max-length:500\"`" + `
	Named    Ids               ` + "`json:\"named\" v:\"max-length:500\"`" + `
	Tags     []string          ` + "`json:\"tags\" v:\"max-length:100|foreach|length:0,64\"`" + `
	Keys     []string          ` + "`json:\"keys\" v:\"foreach|bail|max-length:64|max-length:20\"`" + `
	Fixed    [3]int            ` + "`json:\"fixed\"`" + `
	Count    int               ` + "`json:\"count\"`" + `
	Enabled  bool              ` + "`json:\"enabled\"`" + `
	At       *gtime.Time       ` + "`json:\"at\"`" + `
	File     *upload.UploadFile ` + "`json:\"file\"`" + `
	internal string
}

type UnboundedReq struct {
	g.Meta      ` + "`path:\"/unbounded\" method:\"post\"`" + `
	Plain       string   ` + "`json:\"plain\"`" + `
	Email       string   ` + "`json:\"email\" v:\"email\"`" + `
	BadPattern  string   ` + "`json:\"badPattern\" v:\"regex:^(a|max-length:5)$\"`" + `
	BadNumber   string   ` + "`json:\"badNumber\" v:\"max-length:abc\"`" + `
	EmptyIn     string   ` + "`json:\"emptyIn\" v:\"in:\"`" + `
	Ids         []int64  ` + "`json:\"ids\" v:\"required\"`" + `
	Tags        []string ` + "`json:\"tags\" v:\"max-length:100\"`" + `
	EachOnly    []string ` + "`json:\"eachOnly\" v:\"foreach|max-length:64\"`" + `
	ForeachUsed []string ` + "`json:\"foreachUsed\" v:\"max-length:5|foreach|required|max-length:64\"`" + `
	Nested      [][]int  ` + "`json:\"nested\" v:\"max-length:5\"`" + `
}

type FreeformReq struct {
	g.Meta  ` + "`path:\"/freeform\" method:\"post\"`" + `
	Labels  map[string]string ` + "`json:\"labels\" v:\"max-length:10\"`" + `
	Extra   g.Map             ` + "`json:\"extra\"`" + `
	Payload any               ` + "`json:\"payload\"`" + `
	Raw     json.RawMessage   ` + "`json:\"raw\"`" + `
	Config  *gjson.Json       ` + "`json:\"config\"`" + `
	Bytes   []byte            ` + "`json:\"bytes\"`" + `
	Model   model.Thing       ` + "`json:\"model\"`" + `
}

type NestedReq struct {
	g.Meta ` + "`path:\"/nested\" method:\"post\"`" + `
	PageInfo
	Items  []Item         ` + "`json:\"items\" v:\"max-length:10\"`" + `
	Filter *shared.Filter ` + "`json:\"filter\"`" + `
	Inline struct {
		Title string ` + "`json:\"title\"`" + `
	} ` + "`json:\"inline\"`" + `
}

// Unreferenced 不以 Req 结尾也没有被请求引用，不检查。
type Unreferenced struct {
	Plain string
}
`

func checkBoundsDemo(t *testing.T, exemptions map[string]string) []string {
	t.Helper()
	index := apiTypeIndex{}
	for pkg, source := range map[string]string{"api/admin/shared": boundsDemoShared, "api/admin/demo": boundsDemoAPI} {
		file, err := parser.ParseFile(token.NewFileSet(), pkg+".go", source, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		index.addFile(pkg, file)
	}
	violations, _ := newInputBoundsChecker(index, exemptions).run()
	return violations
}

func TestInputBoundsCheckerFlagsUnboundedFields(t *testing.T) {
	const (
		missingString = "字符串没有声明 max-length 或 length 上限"
		missingCount  = "切片没有用 max-length 声明条数上限"
		missingEach   = "字符串切片没有用 foreach|max-length 限制每个元素的长度"
		badElem       = "切片元素是映射、任意值或嵌套切片，无法用标签限制，需列入豁免并注明服务层校验函数"
		mapProblem    = "映射的键值长度无法用标签声明，需列入豁免并注明在服务层哪个函数里限制条数和键值长度"
		anyProblem    = "任意值没有字节上限，需列入豁免并注明服务层由哪个函数限制序列化后的字节数"
		unknownType   = "无法判定字段类型，请在 externalTypeShapes 中登记它属于哪一类"
	)
	want := []string{
		"api/admin/demo.FreeformReq.Bytes ([]byte): " + anyProblem,
		"api/admin/demo.FreeformReq.Config (*gjson.Json): " + anyProblem,
		"api/admin/demo.FreeformReq.Extra (g.Map): " + mapProblem,
		"api/admin/demo.FreeformReq.Labels (map[string]string): " + mapProblem,
		"api/admin/demo.FreeformReq.Model (model.Thing): " + unknownType,
		"api/admin/demo.FreeformReq.Payload (any): " + anyProblem,
		"api/admin/demo.FreeformReq.Raw (json.RawMessage): " + anyProblem,
		"api/admin/demo.Item.Name (string): " + missingString,
		"api/admin/demo.NestedReq.Inline.Title (string): " + missingString,
		"api/admin/demo.PageInfo.Keyword (string): " + missingString,
		"api/admin/demo.UnboundedReq.BadNumber (string): " + missingString,
		"api/admin/demo.UnboundedReq.BadPattern (string): " + missingString,
		"api/admin/demo.UnboundedReq.EachOnly ([]string): " + missingCount,
		"api/admin/demo.UnboundedReq.Email (string): " + missingString,
		"api/admin/demo.UnboundedReq.EmptyIn (string): " + missingString,
		"api/admin/demo.UnboundedReq.ForeachUsed ([]string): " + missingEach,
		"api/admin/demo.UnboundedReq.Ids ([]int64): " + missingCount,
		"api/admin/demo.UnboundedReq.Nested ([][]int): " + badElem,
		"api/admin/demo.UnboundedReq.Plain (string): " + missingString,
		"api/admin/demo.UnboundedReq.Tags ([]string): " + missingEach,
		"api/admin/shared.Filter.Value (string): " + missingString,
	}
	if got := checkBoundsDemo(t, nil); !reflect.DeepEqual(got, want) {
		t.Errorf("violations mismatch\n got: %q\nwant: %q", got, want)
	}
}

func TestInputBoundsCheckerHonoursAndAuditsExemptions(t *testing.T) {
	const reason = "服务层 demo.ValidateLabels 限制 20 条、键 64 字符、值 500 字符"
	exemptions := map[string]string{
		"api/admin/demo.FreeformReq.Labels":  reason,
		"api/admin/demo.FreeformReq.Extra":   "无需限制，值很小的那种",
		"api/admin/demo.BoundedReq.Name":     reason,
		"api/admin/demo.FreeformReq.Missing": reason,
	}
	got := map[string]bool{}
	for _, violation := range checkBoundsDemo(t, exemptions) {
		got[violation] = true
	}
	for _, expected := range []string{
		"api/admin/demo.BoundedReq.Name (string): 标签已声明上限，请删除豁免条目",
		"api/admin/demo.FreeformReq.Missing: 豁免条目没有对应的请求字段，请删除",
		"api/admin/demo.FreeformReq.Extra: 豁免理由要写明在哪个函数里受限",
	} {
		if !got[expected] {
			t.Errorf("missing violation %q", expected)
		}
	}
	for violation := range got {
		if strings.HasPrefix(violation, "api/admin/demo.FreeformReq.Labels ") {
			t.Errorf("exempted field still reported: %q", violation)
		}
	}
}

func TestParseRuleTextSplitsWholeAndElementRules(t *testing.T) {
	for raw, want := range map[string]fieldRules{
		"required|max-length:10#不能为空|过长": {whole: []validationRule{{"required", ""}, {"max-length", "10"}}},
		"len@max-length:3|foreach|ci|in:a,b": {
			whole: []validationRule{{"max-length", "3"}},
			each:  []validationRule{{"in", "a,b"}},
		},
		"regex:^(a|b)$|max-length:8": {whole: []validationRule{{"regex", "^(a|b)$"}, {"max-length", "8"}}},
		"foreach|max-length:5|max-length:9": {
			whole: []validationRule{{"max-length", "9"}},
			each:  []validationRule{{"max-length", "5"}},
		},
	} {
		if got := parseRuleText(raw); !reflect.DeepEqual(got, want) {
			t.Errorf("parseRuleText(%q) = %+v, want %+v", raw, got, want)
		}
	}
}
