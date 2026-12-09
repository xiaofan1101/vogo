package devtool

import (
	"context"
	"strings"
	"testing"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/service/devtool/generator"
)

func genMenuTitleContext(lang i18n.Lang) context.Context {
	return bizctx.WithValues(context.Background(), bizctx.Values{Language: string(lang)})
}

func genMenuTitleData(menuName, comment string, hasStatus bool) generator.TplData {
	return generator.TplData{
		Comment:    comment,
		EntityName: "DemoItem",
		ModulePath: "demo",
		ShortTable: "item",
		HasStatus:  hasStatus,
		Options:    map[string]interface{}{"menu": map[string]interface{}{"name": menuName}},
	}
}

// 按钮名按生成人的请求语言写进 admin_menu.title（varchar(64)，按字符计）：菜单名称加上最长的按钮文字不能超过 64 个字符。
// 中文最长是「修改{title}状态」（多 4 个字），没有状态字段时是「新增{title}」等（多 2 个字）；
// 英文最长是「Change {title} status」（多 14 个字符），没有状态字段时是「Delete {title}」（多 7 个字符）。
func TestValidateGeneratedMenuTitlesBoundaryByLanguage(t *testing.T) {
	cases := []struct {
		name      string
		lang      i18n.Lang
		char      string
		hasStatus bool
		maxTitle  int
	}{
		{name: "zh with status", lang: i18n.ZhCN, char: "字", hasStatus: true, maxTitle: 60},
		{name: "zh without status", lang: i18n.ZhCN, char: "字", hasStatus: false, maxTitle: 62},
		{name: "en with status", lang: i18n.EnUS, char: "a", hasStatus: true, maxTitle: 50},
		{name: "en without status", lang: i18n.EnUS, char: "a", hasStatus: false, maxTitle: 57},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := genMenuTitleContext(tc.lang)
			fits := genMenuTitleData(strings.Repeat(tc.char, tc.maxTitle), "", tc.hasStatus)
			if err := validateGeneratedMenuTitles(ctx, fits); err != nil {
				t.Fatalf("a %d-character menu name was rejected: %v", tc.maxTitle, err)
			}

			tooLong := genMenuTitleData(strings.Repeat(tc.char, tc.maxTitle+1), "", tc.hasStatus)
			err := validateGeneratedMenuTitles(ctx, tooLong)
			if err == nil {
				t.Fatalf("a %d-character menu name was accepted", tc.maxTitle+1)
			}
			message, ok := inputerror.Message(err)
			if !ok || message.Key != "devtool.menu_title_too_long" {
				t.Fatalf("error = %v, want keyed error devtool.menu_title_too_long", err)
			}
			if got := message.Params["max"]; got != tc.maxTitle {
				t.Fatalf("max = %v, want %d", got, tc.maxTitle)
			}
			if got := message.Params["limit"]; got != adminMenuTitleMaxChars {
				t.Fatalf("limit = %v, want %d", got, adminMenuTitleMaxChars)
			}
		})
	}
}

// 没填菜单名称时用表注释当菜单名称，表注释同样要放得下按钮文字；填了菜单名称就不看表注释。
func TestValidateGeneratedMenuTitlesUsesTableCommentWhenMenuNameEmpty(t *testing.T) {
	ctx := genMenuTitleContext(i18n.ZhCN)
	longComment := strings.Repeat("注", 61)
	if err := validateGeneratedMenuTitles(ctx, genMenuTitleData("", longComment, true)); err == nil {
		t.Fatal("a 61-character table comment used as the menu name was accepted")
	}
	if err := validateGeneratedMenuTitles(ctx, genMenuTitleData("  演示  ", longComment, true)); err != nil {
		t.Fatalf("a short menu name was rejected because of the table comment: %v", err)
	}
}

// 报错按请求语言渲染，告诉生成人菜单名称最多能写几个字符。
func TestValidateGeneratedMenuTitlesMessageNamesTheLimit(t *testing.T) {
	ctx := genMenuTitleContext(i18n.EnUS)
	err := validateGeneratedMenuTitles(ctx, genMenuTitleData(strings.Repeat("a", 51), "", true))
	message, ok := inputerror.Message(err)
	if !ok {
		t.Fatalf("error = %v, want keyed error", err)
	}
	rendered := i18n.Render(ctx, message)
	if !strings.Contains(rendered, "50") || !strings.Contains(rendered, "64") {
		t.Fatalf("rendered message %q does not name the limits", rendered)
	}
}

// 页面菜单和按钮的 admin_menu.name（varchar(64)）由表名拼出：实体名（表名去掉下划线、首字母大写）加上 Management、
// List 等后缀，最长是「实体名+Management」，所以实体名最多 54 个字符；与请求语言无关。
func TestValidateGeneratedMenuNamesBoundary(t *testing.T) {
	const maxEntityName = 54
	for _, lang := range i18n.Languages {
		ctx := genMenuTitleContext(lang)
		fits := genMenuTitleData("演示", "", true)
		fits.EntityName = "A" + strings.Repeat("b", maxEntityName-1)
		if err := validateGeneratedMenuNames(ctx, fits); err != nil {
			t.Fatalf("%s: a %d-character entity name was rejected: %v", lang, maxEntityName, err)
		}

		tooLong := fits
		tooLong.EntityName = generator.SnakeToPascal("a" + strings.Repeat("_b", maxEntityName))
		err := validateGeneratedMenuNames(ctx, tooLong)
		message, ok := inputerror.Message(err)
		if !ok || message.Key != "devtool.menu_name_too_long" {
			t.Fatalf("%s: error = %v, want keyed error devtool.menu_name_too_long", lang, err)
		}
		if got := message.Params["max"]; got != maxEntityName {
			t.Fatalf("%s: max = %v, want %d", lang, got, maxEntityName)
		}
		if got := message.Params["name"]; got != tooLong.EntityName+"Management" {
			t.Fatalf("%s: name = %v, want the page menu name", lang, got)
		}
	}
}

// 保存和生成用同一个入口检查菜单：名称和标题任何一个超长都拒绝。
func TestValidateGeneratedMenuChecksNamesAndTitles(t *testing.T) {
	ctx := genMenuTitleContext(i18n.EnUS)
	if err := validateGeneratedMenu(ctx, genMenuTitleData("Demo", "", true)); err != nil {
		t.Fatalf("a plain menu was rejected: %v", err)
	}
	longName := genMenuTitleData("Demo", "", true)
	longName.EntityName = strings.Repeat("A", 55)
	if err := validateGeneratedMenu(ctx, longName); err == nil {
		t.Fatal("a 65-character menu name was accepted")
	}
	if err := validateGeneratedMenu(ctx, genMenuTitleData(strings.Repeat("a", 51), "", true)); err == nil {
		t.Fatal("a 65-character button title was accepted")
	}
}
