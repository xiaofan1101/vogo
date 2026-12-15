package flowcenter

import (
	"context"
	"fmt"
	"strconv"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/model/do"
	fm "vogo/internal/model/flowcenter"
	"vogo/utility/snowflake"
)

// 流程健康检查的「定义」视图逐个检查流程定义：启用了却没发布的报 unpublished；节点指定的审批人被停用的报 assignee；
// 正常的定义不报问题；关键字只查名字匹配的定义。防的是管理员看不出哪些流程发起不了、哪些节点已经没人审批。
func TestDefinitionHealthReportsUnpublishedAndBrokenAssigneesPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		prefix := fmt.Sprintf("健康检查%d", snowflake.GenID())
		save := func(name string, assignee int64) (int64, error) {
			c := validConfig()
			c.Steps[0].AssigneeType = "users"
			c.Steps[0].UserIDs = []string{fmt.Sprint(assignee)}
			return FlowCenter().SaveDefinition(ctx, fm.DefinitionInput{Code: fmt.Sprintf("test.%d", snowflake.GenID()), Name: prefix + name, Enabled: true, Config: c, RoleIDs: []string{fmt.Sprint(f.role)}})
		}
		unpublished, e := save("未发布", f.reviewer)
		if e != nil {
			return e
		}
		broken, e := save("审批人停用", f.second)
		if e != nil {
			return e
		}
		healthy, e := save("正常", f.reviewer)
		if e != nil {
			return e
		}
		for _, id := range []int64{broken, healthy} {
			if e = FlowCenter().Publish(ctx, id, 1); e != nil {
				return e
			}
		}
		if _, e = dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: "default", Id: f.second}).Data(do.AdminUser{Status: 2}).Update(); e != nil {
			return e
		}

		issues, total, e := FlowCenter().Health(ctx, fm.Query{View: "definitions", Keyword: prefix, Page: 1, PageSize: 20})
		if e != nil {
			return e
		}
		if total != 3 {
			return fmt.Errorf("the definitions view counted %d definitions for the keyword, want 3", total)
		}
		got := map[string]string{}
		for _, issue := range issues {
			got[issue.ID] = issue.Kind
		}
		want := map[string]string{strconv.FormatInt(unpublished, 10): "unpublished", strconv.FormatInt(broken, 10): "assignee"}
		if len(got) != len(want) || got[strconv.FormatInt(unpublished, 10)] != "unpublished" || got[strconv.FormatInt(broken, 10)] != "assignee" {
			return fmt.Errorf("definition issues = %v, want %v and nothing for the healthy definition %d", got, want, healthy)
		}
		return nil
	})
}
