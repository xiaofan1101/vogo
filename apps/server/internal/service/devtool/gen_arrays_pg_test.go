package devtool

import (
	"database/sql/driver"
	"testing"

	"vogo/internal/service/devtool/generator"
)

// 用已有 dao 的 admin_notice.target_ids 作多附件列，在 overlay 中验证实际生成的服务。
func TestGeneratedArrayAttachmentLifecyclePostgres(t *testing.T) {
	runGeneratedModuleTest(t, renderArrayAttachmentSample(t), "TestGeneratedArrayAttachmentPostgres", generatedArrayAttachmentTest)
}

func renderArrayAttachmentSample(t *testing.T) []renderedGenerationArtifact {
	t.Helper()
	return renderSample(t, "admin_notice", "gencheck", [][]driver.Value{
		{"id", "bigint", int64(0), "bigint", "", false, "ID", true, "PRIMARY KEY"},
		{"tenant_id", "character varying", int64(32), "varchar(32)", "", false, "Tenant", true, "PRIMARY KEY"},
		{"title", "character varying", int64(128), "varchar(128)", "", false, "Title", false, ""},
		{"target_ids", "jsonb", int64(0), "jsonb", "", false, "Attachments", false, ""},
	}, []generator.GenColumn{
		{Name: "id", IsPrimary: true, IsList: true},
		{Name: "title", IsEdit: true, IsQuery: true, QueryWhere: "=", IsList: true, FormMode: "Input"},
		{Name: "target_ids", IsEdit: true, IsList: true, FormMode: "UploadFiles", RefTable: "sys_attachment", Props: map[string]any{"limit": 2}},
	})
}

const generatedArrayAttachmentTest = `package devtool_test

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/relations"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/service/gencheck"
	"vogo/internal/test/bizfixture"
)

func TestGeneratedArrayAttachmentPostgres(t *testing.T) {
	if !relations.IsArrayReference("admin_notice", "target_ids") {
		t.Fatal("array reference missing")
	}
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		a, err := bizfixture.InsertTestAttachment(ctx, tx, f.Actor, "first.png", "png")
		if err != nil {
			return err
		}
		b, err := bizfixture.InsertTestAttachment(ctx, tx, f.Actor, "last.png", "png")
		if err != nil {
			return err
		}
		ids := []string{strconv.FormatInt(b, 10), strconv.FormatInt(a, 10)}
		service := gencheck.NewAdminNoticeService()
		title := fmt.Sprintf("garray_%d", f.User)
		input := model.AdminNoticeCreateInput{Title: title}
		for _, bad := range [][]string{{"01"}, {"0"}, {ids[0], "1", "2"}, {ids[0], "9223372036854775807"}} {
			input.TargetIds = bad
			if err = service.Create(ctx, input); err == nil {
				return fmt.Errorf("saved invalid array %v", bad)
			}
		}
		input.TargetIds = []string{ids[0], "", ids[1], ids[0]}
		if err = service.Create(ctx, input); err != nil {
			return fmt.Errorf("save attachments: %w", err)
		}
		out, err := service.List(ctx, model.AdminNoticeListInput{Title: title, Page: 1, PageSize: 10})
		if err != nil || len(out.Items) != 1 || !slices.Equal(out.Items[0].TargetIds, ids) {
			return fmt.Errorf("list %+v: %v", out, err)
		}
		update := model.AdminNoticeUpdateInput{Id:out.Items[0].Id,AdminNoticeCreateInput:input}
		detail, err := service.Detail(ctx, update.Id)
		if err != nil || !slices.Equal(detail.TargetIds, ids) || len(detail.TargetIdsUrls) != 2 {
			return fmt.Errorf("detail %+v: %v", detail, err)
		}
		if err = bizfixture.ExpectClientError(relations.RestrictDeletedDataChildrenTx(ctx, tx, "sys_attachment", a), "relations.dependents_exist"); err != nil {
			return err
		}
		update.TargetIds = nil
		if err = service.Update(ctx, update); err != nil {
			return err
		}
		value, err := dao.AdminNotice.Ctx(ctx).TX(tx).Where(do.AdminNotice{Id: update.Id, TenantId: consts.DefaultTenantId}).Value("target_ids")
		if err != nil || value.String() != "[]" {
			return fmt.Errorf("cleared array: %v %v", value, err)
		}
		if _, err = dao.SysAttachment.Ctx(ctx).TX(tx).Where(do.SysAttachment{Id: a, TenantId: consts.DefaultTenantId}).Data(do.SysAttachment{DeletedBy: int64(0)}).Update(); err != nil {
			return err
		}
		update.TargetIds = ids
		if err = service.Update(ctx, update); err == nil {
			return fmt.Errorf("system export attachment was accepted")
		}
		return nil
	})
}
`
