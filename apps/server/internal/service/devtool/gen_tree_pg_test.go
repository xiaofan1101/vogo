package devtool

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
)

func TestGeneratedTreeAndExportPostgres(t *testing.T) {
	runGeneratedModuleTest(t, renderTreeSample(t), "TestTreeAndExportPostgres", generatedTreeLifecycleTest)
}

const generatedTreeLifecycleTest = `package devtool_test

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"vogo/internal/consts"
	_ "vogo/internal/controller/admin/gencheck/admin_dept"
	"vogo/internal/dao"
	"vogo/internal/library/inputerror"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/service/gencheck"
	"vogo/internal/service/system/exporttask"
	"vogo/internal/service/system/session"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

func TestTreeAndExportPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		service := gencheck.NewAdminDeptService()
		prefix := "tree" + strconv.FormatInt(f.User, 10)
		create := func(parent int64, label string) int64 {
			t.Helper()
			name := prefix + label
			if err := service.Create(ctx, model.AdminDeptCreateInput{Name: name, Pid: parent, Remark: "export-only" + label}); err != nil {
				t.Fatal(err)
			}
			out, err := service.List(ctx, model.AdminDeptListInput{Page: 1, PageSize: 10, Name: name})
			if err != nil || len(out.Items) != 1 || out.Items[0].Pid != parent {
				t.Fatalf("saved node %s: %+v %v", name, out, err)
			}
			return out.Items[0].Id
		}
		root := create(0, "root")
		mid := create(root, "mid")
		leaf := create(mid, "leaf")
		sibling := create(root, "sibling")
		list := func(in model.AdminDeptListInput, total int) []model.AdminDeptItem {
			t.Helper()
			if in.Page == 0 {
				in.Page = 1
			}
			if in.PageSize == 0 {
				in.PageSize = 10
			}
			out, err := service.List(ctx, in)
			if err != nil || out.Total != total || len(out.Items) != min(in.PageSize, total) {
				t.Fatalf("list %+v expected %d: %+v %v", in, total, out, err)
			}
			return out.Items
		}
		top, err := service.List(ctx, model.AdminDeptListInput{Page: 1, PageSize: 100})
		if err != nil || len(top.Items) == 0 || top.Items[0].Id != root || !top.Items[0].HasChildren {
			return fmt.Errorf("root level: %+v %v", top, err)
		}
		children := list(model.AdminDeptListInput{Pid: root, PageSize: 1, Page: 2}, 2)
		if children[0].Id != mid || !children[0].HasChildren || children[0].TreeParentName != prefix+"root" {
			return fmt.Errorf("second page: %+v", children)
		}
		rows := list(model.AdminDeptListInput{Pid: root, Name: prefix + "leaf"}, 1)
		if rows[0].HasChildren || rows[0].TreePath != prefix+"root / "+prefix+"mid / "+prefix+"leaf" {
			return fmt.Errorf("flat path: %+v", rows)
		}
		list(model.AdminDeptListInput{TreeParentId: &root}, 2)
		list(model.AdminDeptListInput{NodeId: leaf}, 1)
		list(model.AdminDeptListInput{NodeId: leaf, ExcludeId: mid}, 0)
		list(model.AdminDeptListInput{Pid: mid, ExcludeId: mid}, 0)
		list(model.AdminDeptListInput{Name: prefix, ExcludeId: mid}, 2)
		for _, pid := range []int64{root, mid, leaf, -1, snowflake.GenID()} {
			if err := service.Update(ctx, model.AdminDeptUpdateInput{Id:root,AdminDeptCreateInput:model.AdminDeptCreateInput{Pid: pid, Name: prefix + "root"}}); err == nil {
				return fmt.Errorf("invalid parent accepted: %d", pid)
			}
		}
		err = service.Delete(ctx, []int64{root})
		if msg, ok := inputerror.Message(err); !ok || msg.Key != "relations.dependents_exist" || !strings.Contains(err.Error(), "2") {
			return fmt.Errorf("children not reported: %v", err)
		}
		if err := service.Delete(ctx, []int64{sibling}); err != nil {
			return err
		}
		// 同时勾选上级和下级一起删：先删下级，不能被上级自己的引用检查挡下。
		batchParent := create(0, "batch-parent")
		batchChild := create(batchParent, "batch-child")
		if err := service.Delete(ctx, []int64{batchParent, batchChild}); err != nil {
			return fmt.Errorf("deleting a parent together with its child: %w", err)
		}
		if err := service.Update(ctx, model.AdminDeptUpdateInput{Id:leaf,AdminDeptCreateInput:model.AdminDeptCreateInput{Pid: sibling, Name: prefix + "leaf"}}); err == nil {
			return fmt.Errorf("soft-deleted parent accepted")
		}
		list(model.AdminDeptListInput{Pid: root}, 1)
		if row := list(model.AdminDeptListInput{NodeId: root, ExcludeId: mid}, 1)[0]; row.HasChildren {
			return fmt.Errorf("excluded branch left a false expander")
		}

		// 层数包含根和叶。深度 62 加两层刚好可用，加三层必须整棵拒绝。
		var deep int64
		for n := 1; n <= 62; n++ {
			id := snowflake.GenID()
			if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Data(do.AdminDept{Id: id, TenantId: consts.DefaultTenantId, Pid: deep, Name: fmt.Sprintf("depth%03d-%d", n, id), Status: 1}).Insert(); err != nil {
				return err
			}
			deep = id
		}
		if err := service.Update(ctx, model.AdminDeptUpdateInput{Id:root,AdminDeptCreateInput:model.AdminDeptCreateInput{Pid: deep, Name: prefix + "root"}}); err == nil {
			return fmt.Errorf("oversized subtree accepted")
		}
		if err := service.Update(ctx, model.AdminDeptUpdateInput{Id:mid,AdminDeptCreateInput:model.AdminDeptCreateInput{Pid: deep, Name: prefix + "mid"}}); err != nil {
			return err
		}
		if err := service.Create(ctx, model.AdminDeptCreateInput{Pid: leaf, Name: prefix + "beyond"}); err == nil {
			return fmt.Errorf("accepted 65th level")
		}
		if err := service.Update(ctx, model.AdminDeptUpdateInput{Id:mid,AdminDeptCreateInput:model.AdminDeptCreateInput{Pid: root, Name: prefix + "mid"}}); err != nil {
			return err
		}
		if err := session.BumpAdminSessionVersionTx(ctx, tx, consts.DefaultTenantId, f.Actor); err != nil {
			return err
		}
		version, err := session.CurrentSessionVersionTx(ctx, tx, consts.DefaultTenantId, "admin", f.Actor)
		if err != nil {
			return err
		}
		req := &model.ExportTaskCreateInput{ExportType: "gen_admin_dept", ActorUserId: f.Actor, ActorSessionVersion: version, Query: map[string]any{"name": prefix}}
		codes := []string{"system:export:create", "gencheck:admin-dept:list", "gencheck:admin-dept:export"}
		for _, missing := range codes {
			var permissions []string
			for _, code := range codes {
				if code != missing {
					permissions = append(permissions, code)
				}
			}
			if err := bizfixture.SetActorPermissions(ctx, tx, f, 1, permissions); err != nil {
				return err
			}
			if _, _, err := exporttask.New().Preview(ctx, req); err == nil {
				return fmt.Errorf("preview allowed without %s", missing)
			}
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, 1, codes); err != nil {
			return err
		}
		if n, _, err := exporttask.New().Preview(ctx, req); err != nil || n != 3 {
			return fmt.Errorf("flat export count: %d %v", n, err)
		}
		req.Query["selectedIds"] = []any{strconv.FormatInt(leaf, 10), strconv.FormatInt(mid, 10), strconv.FormatInt(sibling, 10)}
		req.Query["sortBy"], req.Query["sortDirection"] = "id", "asc"
		if n, _, err := exporttask.New().Preview(ctx, req); err != nil || n != 2 {
			return fmt.Errorf("selected count: %d %v", n, err)
		}
		req.Query["treeParentId"] = strconv.FormatInt(mid, 10)
		if n, _, err := exporttask.New().Preview(ctx, req); err != nil || n != 1 {
			return fmt.Errorf("parent-filtered selection: %d %v", n, err)
		}
		if id, err := exporttask.New().Create(ctx, req); err != nil || id <= 0 {
			return fmt.Errorf("create task: %d %v", id, err)
		}
		for _, param := range []map[string]any{{"selectedIds": []any{}}, {"selectedIds": []any{"-1"}}, {"selectedIds": []any{"bad"}}, {"tenantId": "x"}, {"pid": "0"}} {
			req.Query = param
			if _, _, err := exporttask.New().Preview(ctx, req); err == nil {
				return fmt.Errorf("invalid export criteria accepted: %v", param)
			}
		}
		// 根到当前节点刚好 64 层时允许保存。再往下一层、或上级分支自身成环都拒绝。
		ancestor := int64(0)
		for i := 0; i < 63; i++ {
			id := snowflake.GenID()
			if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Data(do.AdminDept{TenantId: consts.DefaultTenantId, Id: id, Pid: ancestor, Name: fmt.Sprintf("chain%d_%d", i, f.User)}).Insert(); err != nil {
				return err
			}
			ancestor = id
		}
		boundary := create(ancestor, "boundary")
		if err := service.Create(ctx, model.AdminDeptCreateInput{Pid: boundary, Name: prefix + "tooDeep"}); err == nil {
			return fmt.Errorf("accepted 65 levels")
		}
		if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{TenantId: consts.DefaultTenantId, Id: ancestor}).Data(do.AdminDept{Pid: boundary}).Update(); err != nil {
			return err
		}
		if err := service.Create(ctx, model.AdminDeptCreateInput{Pid: ancestor, Name: prefix + "badChain"}); err == nil {
			return fmt.Errorf("accepted a cycle above the parent")
		}
		return nil
	})
}
`

func TestGeneratedExportMenuPostgres(t *testing.T) {
	data := treeSampleData(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := consts.DefaultTenantId
		id, err := ensureGeneratedMenuTx(ctx, tx, tenant, f.Actor, data, 0)
		if err != nil {
			return err
		}
		button := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{
			TenantId: tenant, Pid: id, Type: generatedMenuTypeButton, AuthCode: data.Resource + ":export",
		})
		if status, err := button.Value("status"); err != nil || status.Int() != consts.StatusEnabled {
			return fmt.Errorf("generated export permission %v: %v", status, err)
		}
		if _, err := button.Data(do.AdminMenu{Status: consts.StatusDisabled}).Update(); err != nil {
			return err
		}
		if _, err := ensureGeneratedMenuTx(ctx, tx, tenant, f.Actor, data, id); err != nil {
			return err
		}
		if status, err := button.Value("status"); err != nil || status.Int() != consts.StatusDisabled {
			return fmt.Errorf("manual restriction overwritten: %v %v", status, err)
		}
		if _, err := button.Data(do.AdminMenu{Status: consts.StatusEnabled}).Update(); err != nil {
			return err
		}
		for i := range data.AllColumns {
			data.AllColumns[i].IsExport = false
		}
		if _, err := ensureGeneratedMenuTx(ctx, tx, tenant, f.Actor, data, id); err != nil {
			return err
		}
		if status, err := button.Value("status"); err != nil || status.Int() != consts.StatusDisabled {
			return fmt.Errorf("obsolete permission still enabled: %v %v", status, err)
		}
		return nil
	})
}
