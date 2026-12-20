package exporttask

import (
	"context"
	"encoding/csv"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 复用已接入字段目录的岗位表，在实际输出 CSV 时验证列顺序、字段权限、富文本摘要和选中范围。
func TestGeneratedListCSVPostgres(t *testing.T) {
	const kind = "gen_post_sample"
	type filters struct {
		Name     string
		Code     string
		SortFrom *int
		Status   []int
	}
	RegisterGeneratedList(kind, "system:post", "id ASC", []GeneratedColumn{
		{Name: "remark", Code: "remark", Mode: consts.FormModeInputEditor}, {Name: "code", Code: "code"}, {Name: "name", Code: "name"},
	}, "name:string code:string sortFrom:*int status:[]int selectedIds:ids", func(ctx context.Context, input filters) (*gdb.Model, error) {
		if input.SortFrom == nil || *input.SortFrom != 0 || !reflect.DeepEqual(input.Status, []int{1, 2}) {
			return nil, fmt.Errorf("typed filters lost: %+v", input)
		}
		return dao.AdminPost.Ctx(ctx).Where(do.AdminPost{TenantId: bizctx.TenantIDOrDefault(ctx), Name: input.Name}).WhereIn("status", input.Status).WhereGTE("sort", *input.SortFrom), nil
	})
	t.Cleanup(func() {
		delete(exportTypePermissions, kind)
		delete(fieldpolicy.ExportResources, kind)
		delete(exportDataScopeColumns, kind)
		delete(systemaccess.ExportFieldColumns, kind)
		delete(listSources, kind)
	})
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		req, err := exportActor(ctx, tx, f, []string{"system:export:create", "system:post:list", "system:post:export"})
		if err != nil {
			return err
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).
			Where(do.AdminRole{TenantId: consts.DefaultTenantId}).
			WhereIn("id", dao.AdminUserRole.Ctx(ctx).TX(tx).Fields("role_id").Where(do.AdminUserRole{TenantId: consts.DefaultTenantId, UserId: f.Actor})).
			Data(do.AdminRole{FieldPermissions: gjson.New([]string{"system:post.code:hidden"})}).Update(); err != nil {
			return err
		}
		name := "sample" + strconv.FormatInt(f.User, 10)
		var selected string
		for _, label := range []string{"first", "second"} {
			id := snowflake.GenID()
			selected = strconv.FormatInt(id, 10)
			if _, err := dao.AdminPost.Ctx(ctx).TX(tx).Data(do.AdminPost{
				TenantId: consts.DefaultTenantId, Id: id, Name: name, Code: "hidden" + selected, Status: 1, Sort: 0, Remark: "<p>" + label + "</p>",
			}).Insert(); err != nil {
				return err
			}
		}
		req.ExportType = kind
		req.Query = map[string]any{"name": name, "code": "hidden" + selected, "status": []any{1, 2}, "sortFrom": 0, "selectedIds": []any{selected}}
		if _, _, err := ExportTask().Preview(ctx, req); !isFieldDenied(err) {
			return fmt.Errorf("hidden query accepted: %v", err)
		}
		delete(req.Query, "code")
		envelope, err := ExportTask().prepare(ctx, req)
		if err != nil {
			return err
		}
		saved, err := decodeExportTaskEnvelope(gjson.New(envelope))
		if err != nil {
			return err
		}
		file, err := buildExportTaskFile(ctx, kind, saved)
		if err != nil {
			return err
		}
		defer file.Download.Close()
		rows, err := csv.NewReader(file.Download).ReadAll()
		if err != nil {
			return err
		}
		if len(rows) > 0 && len(rows[0]) > 0 {
			rows[0][0] = strings.TrimPrefix(rows[0][0], "\ufeff")
		}
		if !reflect.DeepEqual(rows, [][]string{{"remark", "name"}, {"second", name}}) {
			return fmt.Errorf("wrong CSV contents: %v", rows)
		}
		return nil
	})
}
