package identity

import (
	"context"
	"testing"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/directory"
	"vogo/internal/library/i18n"
	"vogo/internal/model/entity"
)

func identityTestContexts() (context.Context, context.Context) {
	chinese := bizctx.WithValues(context.Background(), bizctx.Values{Language: string(i18n.ZhCN)})
	english := bizctx.WithValues(context.Background(), bizctx.Values{Language: string(i18n.EnUS)})
	return chinese, english
}

// storedIdentitySyncItemRow 模拟把预览的一项写进 admin_identity_sync_item 再读出：取写入的编码和参数列的 JSON 文本。
func storedIdentitySyncItemRow(t *testing.T, item identityPlanItem) identitySyncItemRow {
	t.Helper()
	data := identitySyncItemData("tenant", 1, item)
	key, ok := data.Reason.(string)
	if !ok {
		t.Fatalf("reason column must be a key string, got %T", data.Reason)
	}
	return identitySyncItemRow{ObjectType: item.ObjectType, ExternalId: item.ExternalId, Name: item.Name, Action: item.Action, Reason: key, TextParams: data.TextParams.MustToJsonString()}
}

// 同步预览的说明存编码和参数：同一条明细按查看人的语言渲染，多条说明按语言用分号连接，部门 ID 作参数原样代入。
func TestIdentitySyncItemReasonsRenderInViewerLanguage(t *testing.T) {
	snap := directory.Snapshot{
		Departments: []directory.Department{{ID: "team", Name: "研发"}},
		Users:       []directory.User{{ID: "u1", Username: "alice", Name: "Alice", DepartmentIDs: []string{"team", "ops"}, UnresolvedDepartmentIDs: []string{"ldap:ou:x"}}},
	}
	cfg := directory.Config{Kind: "ldap", Organization: &directory.OrganizationConfig{Mode: "mapped", RootDeptID: 1, Mappings: []directory.OrganizationMapping{{ExternalID: "team", DeptID: 42}}}}
	plan, _, _ := buildIdentityPlan(snap, nil, nil, cfg)
	annotateOrganizationPlan(snap, cfg, plan)
	rows := make([]identitySyncItemRow, 0, len(plan))
	for _, item := range plan {
		rows = append(rows, storedIdentitySyncItemRow(t, item))
	}
	if rows[0].Reason != identityReasonsKey || rows[1].Reason != "identity.reason_dept_mapped" {
		t.Fatalf("stored keys = %q, %q", rows[0].Reason, rows[1].Reason)
	}
	chinese, english := identityTestContexts()
	cases := []struct {
		ctx        context.Context
		user, dept string
	}{
		{chinese, "账号停用或不在准入范围；保存完整员工与任职，后台授权部门保持不变；存在未解析的部门；多部门需确认主部门", "映射到本地部门 42，不修改主来源结构"},
		{english, "Account disabled or outside the admission scope; Full employee record and assignments saved, admin authorization departments unchanged; Some departments could not be resolved; Multiple departments, confirm the primary department", "Mapped to local department 42, primary source structure unchanged"},
	}
	for _, c := range cases {
		items := presentIdentitySyncItems(c.ctx, rows)
		if items[0].Reason != c.user || items[1].Reason != c.dept {
			t.Errorf("%s: got %q / %q", i18n.FromContext(c.ctx), items[0].Reason, items[1].Reason)
		}
	}
}

// 没有说明的明细读出为空；开发库里还没改成编码的旧说明原样显示。
func TestIdentitySyncItemWithoutReasonOrLegacyText(t *testing.T) {
	_, english := identityTestContexts()
	empty := storedIdentitySyncItemRow(t, identityPlanItem{ObjectType: "department", ExternalId: "d", Action: "create"})
	legacy := identitySyncItemRow{ObjectType: "user", ExternalId: "u", Action: "skip", Reason: "需要人工绑定或重新准入", TextParams: "{}"}
	items := presentIdentitySyncItems(english, []identitySyncItemRow{empty, legacy})
	if items[0].Reason != "" || items[1].Reason != legacy.Reason {
		t.Fatalf("got %q / %q", items[0].Reason, items[1].Reason)
	}
}

// 身份源的最近错误存编码，列表、详情按查看人的语言渲染。
func TestIdentitySourceLastErrorRendersInViewerLanguage(t *testing.T) {
	chinese, english := identityTestContexts()
	row := entity.AdminIdentitySource{Id: 1, LastError: "identity.run_read_failed"}
	if got := identitySourceItem(chinese, row).LastError; got != "目录读取失败，请检查连接、应用权限或配置版本" {
		t.Errorf("zh last error = %q", got)
	}
	if got := identitySourceItem(english, row).LastError; got != "The directory read failed. Check the connection, app permissions, or configuration version." {
		t.Errorf("en last error = %q", got)
	}
}
