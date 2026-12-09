package devtool

import (
	"database/sql/driver"
	"reflect"
	"testing"

	"vogo/hack/contract"
	"vogo/internal/library/i18n"
)

// 生成的模块不写进 internal/router，接口契约、权限矩阵（进而字段权限目录）从生成的控制器里读路由和权限：控制器登记的每个
// 处理方法都要读得出来，每个接口都有权限规则，权限码是资源码（表名里的下划线换成连字符）加动作，回收站资源也读得出来。模板改了写法而契约读不出时，生成模块会
// 从接口文档和字段权限目录里消失，这里先失败。
func TestGeneratedControllerIsReadByTheAPIContract(t *testing.T) {
	var controller string
	for _, artifact := range renderSampleSpecs(t, []driver.Value{"status", "integer", int64(0), "integer", "1", false, "状态", false, ""}) {
		if artifact.spec.Name == "controller.go" {
			controller = string(artifact.content)
		}
	}
	module := contract.ParseGeneratedController(controller)

	var methods []string
	for _, binding := range module.Bindings {
		if binding.Prefix != "/gencheck/admin_post" || binding.Controller != "generatedAdminPost" {
			t.Errorf("unexpected binding %+v", binding)
		}
		methods = append(methods, binding.Method)
	}
	if want := []string{"List", "Detail", "Edit", "Delete", "SetStatus"}; !reflect.DeepEqual(methods, want) {
		t.Errorf("bound methods = %v, want %v", methods, want)
	}
	want := map[string]string{
		"GET /admin/gencheck/admin_post/list":    "gencheck:admin-post:list",
		"GET /admin/gencheck/admin_post/detail":  "gencheck:admin-post:edit",
		"POST /admin/gencheck/admin_post/edit":   "create=gencheck:admin-post:add; update=gencheck:admin-post:edit",
		"POST /admin/gencheck/admin_post/delete": "gencheck:admin-post:delete",
		"POST /admin/gencheck/admin_post/status": "gencheck:admin-post:edit",
	}
	if !reflect.DeepEqual(module.Permissions, want) {
		t.Errorf("permissions = %v, want %v", module.Permissions, want)
	}
	// 回收站接口认的 :deleted:list|restore|purge 也进接口契约和权限矩阵。
	if !reflect.DeepEqual(module.DeletedDataResources, []string{"gencheck:admin-post"}) {
		t.Errorf("recycle bin resources = %v", module.DeletedDataResources)
	}
}

// 生成的菜单在页面下登记回收站的查看、恢复、永久删除三个按钮，权限码与回收站接口、页面的回收站入口认的一致，
// 标题按生成人的请求语言写，写法与初始化 SQL 里手写模块的回收站按钮相同。
func TestGeneratedMenuRegistersRecycleBinButtons(t *testing.T) {
	data := genMenuTitleData("示例", "")
	buttons := map[string]generatedMenuButton{}
	for _, button := range generatedMenuButtons(genMenuTitleContext(i18n.ZhCN), data, "示例") {
		buttons[button.Code] = button
	}
	for code, title := range map[string]string{
		"demo:item:deleted:list":    "查询已删除示例",
		"demo:item:deleted:restore": "恢复示例",
		"demo:item:deleted:purge":   "永久删除示例",
	} {
		if buttons[code].Title != title {
			t.Errorf("button %s = %+v, want title %s", code, buttons[code], title)
		}
	}
	english := generatedMenuButtons(genMenuTitleContext(i18n.EnUS), data, "Sample")
	if got := english[len(english)-1]; got.Code != "demo:item:deleted:purge" || got.Title != "Permanently delete Sample" {
		t.Errorf("English purge button = %+v", got)
	}
}
