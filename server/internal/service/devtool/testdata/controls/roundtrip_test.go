// 此文件经 generationOverlay 与生成模块一同编译，只在一次性数据库中运行。
package devtool_test

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	api "vogo/api/admin/gencheck/gen_control_matrix/v1"
	"vogo/internal/library/inputerror"
	"vogo/internal/model"
	"vogo/internal/service/gencheck"
	"vogo/internal/service/system/recycle"
	"vogo/internal/test/bizfixture"
)

func TestGeneratedControlsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		service := gencheck.NewGenControlMatrixService()
		// 引用列新选的用户、部门要在选择框的范围里，选择框要有用户、部门的查看权限才能打开。
		referenceCodes := []string{"system:user:list", "system:dept:list"}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, 1, referenceCodes); err != nil {
			return err
		}
		parent, child, err := bizfixture.InsertDeptTree(ctx, tx)
		if err != nil {
			return err
		}
		photo, err := bizfixture.InsertTestAttachment(ctx, tx, f.Actor, "image.png", "png")
		if err != nil {
			return err
		}
		file, err := bizfixture.InsertTestAttachment(ctx, tx, f.Actor, "report.txt", "txt")
		if err != nil {
			return err
		}
		str := func(id int64) string { return strconv.FormatInt(id, 10) }
		amount := "9007199254740993.1234"
		now := gtime.New(time.Date(2025, 12, 22, 10, 30, 45, 0, time.FixedZone("UTC+8", 8*3600)))
		small, qty, bigValue := -5, 4, int64(9007199254740993)
		in := model.GenControlMatrixCreateInput{
			Order: "reserved", Keyword: "line1\nline2", SmallSwitch: 1, Version: 4, SmallState: 1, IntState: 2, TextChoice: "1", SmallChoice: 2,
			Name: "control", SmallValue: &small, Quantity: &qty, BigValue: &bigValue, Price: amount,
			Memo: "备忘", Body: "<p><strong>安全</strong><script>alert(1)</script></p>", Icon: "lucide:circle", Color: "#12aB34",
			Enabled: true, Active: 0, Rating: 7, Day: gtime.New("2025-12-22"), StartedAt: now, ZonedAt: now,
			State: "1", Choice: 2, States: []string{"1", "2", "1", ""}, Choices: []string{"2", "1"},
			UserId: f.User, Users: []string{str(f.User), "", str(f.User)}, DeptId: parent, AreaId: child,
			Photo: photo, Photos: []string{str(photo), str(photo)}, FileId: file, Files: []string{str(file)}, Payload: gjson.New(map[string]any{"key": "value"}),
			Phone: "13800000000", Email: "a@example.com", Ip: "2001:db8::1", IdentityCard: "11010119900101001X", Digits: "3", Amount: "10.52",
		}
		req := api.Fields{Name: in.Name, Phone: in.Phone, Email: in.Email, Ip: in.Ip, IdentityCard: in.IdentityCard, Digits: in.Digits, Amount: in.Amount, Color: in.Color}
		if err := g.Validator().Data(req).Run(ctx); err != nil {
			return fmt.Errorf("valid request: %w", err)
		}
		req.Payload = gjson.New(map[string]string{"nested": strings.Repeat("文", 35000)})
		if err := g.Validator().Data(req).Run(ctx); err == nil {
			return fmt.Errorf("oversized JSON accepted")
		}
		req.Payload = in.Payload
		req.Phone = "123"
		if err := g.Validator().Data(req).Run(ctx); err == nil {
			return fmt.Errorf("invalid phone accepted")
		}
		for name, change := range map[string]func(*model.GenControlMatrixCreateInput){
			"json size": func(v *model.GenControlMatrixCreateInput) {
				v.Payload = gjson.New([]string{strings.Repeat("文", 35000)})
			},
			"precision": func(v *model.GenControlMatrixCreateInput) { v.Price = "1.23456" },
			"bounds":    func(v *model.GenControlMatrixCreateInput) { high := 31; v.SmallValue = &high },
			"role":      func(v *model.GenControlMatrixCreateInput) { v.Amount = "1.333" },
			"rating":    func(v *model.GenControlMatrixCreateInput) { v.Rating = 8 },
			"switch":    func(v *model.GenControlMatrixCreateInput) { v.Active = -1 },
			"editor":    func(v *model.GenControlMatrixCreateInput) { v.Body = strings.Repeat("文", 35000) },
		} {
			invalid := in
			change(&invalid)
			if err := service.Create(ctx, invalid); err == nil {
				return fmt.Errorf("invalid %s accepted", name)
			}
		}
		if err := service.Create(ctx, in); err != nil {
			return fmt.Errorf("insert: %w", err)
		}
		list := model.GenControlMatrixListInput{Page: 1, PageSize: 10, Name: in.Name, BigValue: in.BigValue,
			Order: "serve", Keyword: in.Keyword, SmallSwitch: &in.SmallSwitch, Version: &in.Version, SmallState: &in.SmallState, IntState: &in.IntState, TextChoice: in.TextChoice, SmallChoice: &in.SmallChoice,
			Quantity: in.Quantity, SmallValue: in.SmallValue, PriceFrom: &amount, PriceTo: &amount, Memo: in.Memo, Icon: in.Icon, Color: in.Color,
			Enabled: &in.Enabled, Active: &in.Active, Rating: &in.Rating, DayFrom: "2025-12-22", DayTo: "2025-12-23",
			StartedAtFrom: "2025-12-22T02:30:45Z", StartedAtTo: "2025-12-22T02:30:46Z",
			ZonedAtFrom: "2025-12-22T02:30:45Z", ZonedAtTo: "2025-12-22T02:30:46Z",
			State: in.State, Choice: &in.Choice, States: []string{"absent", "1"}, Choices: []string{"2"}, Users: []string{str(f.User)},
			UserId: &in.UserId, DeptId: &in.DeptId, AreaId: &in.AreaId, Phone: in.Phone, Email: in.Email, Ip: in.Ip, IdentityCard: in.IdentityCard, Digits: in.Digits, Amount: in.Amount,
		}
		out, err := service.List(ctx, list)
		if err != nil || out.Total != 1 || len(out.Items) != 1 {
			return fmt.Errorf("matching query: %+v %v", out, err)
		}
		item := out.Items[0]
		if item.StartedAt.Timestamp() != now.Timestamp() || item.ZonedAt.Timestamp() != now.Timestamp() {
			return fmt.Errorf("wrong list instants: %v, %v", item.StartedAt, item.ZonedAt)
		}
		list.StartedAtFrom, list.StartedAtTo = "2025-12-22T10:30:45+08:00", "2025-12-22T10:30:46+08:00"
		if same, err := service.List(ctx, list); err != nil || same.Total != 1 {
			return fmt.Errorf("same instant filtered with offset: %+v %v", same, err)
		}
		if item.Order != in.Order || item.Keyword != in.Keyword || item.SmallSwitch != 1 || item.Version != 4 || item.SmallState != 1 || item.IntState != 2 || item.TextChoice != "1" || item.SmallChoice != 2 {
			return fmt.Errorf("wrong variant list values: %+v", item)
		}
		if item.Body != "安全" || item.Price != in.Price || item.BigValue == nil || *item.BigValue != *in.BigValue || !slices.Equal(item.States, []string{"1", "2"}) || !slices.Equal(item.Users, []string{str(f.User)}) {
			return fmt.Errorf("wrong list values: %+v", item)
		}
		detail, err := service.Detail(ctx, item.Id)
		if err != nil {
			return err
		}
		if detail.Order != in.Order || detail.Keyword != in.Keyword || detail.SmallSwitch != 1 || detail.Version != 4 || detail.SmallState != 1 || detail.IntState != 2 || detail.TextChoice != "1" || detail.SmallChoice != 2 {
			return fmt.Errorf("wrong variant detail: %+v", detail)
		}
		if detail.Body != "<p><strong>安全</strong></p>" || detail.Price != in.Price || detail.BigValue == nil || *detail.BigValue != *in.BigValue ||
			!slices.Equal(detail.Choices, in.Choices) || !slices.Equal(detail.States, item.States) || !slices.Equal(detail.Users, item.Users) ||
			detail.Photo != photo || !slices.Equal(detail.Photos, []string{str(photo)}) || detail.FileId != file || !slices.Equal(detail.Files, in.Files) ||
			detail.Day.Format("Y-m-d") != "2025-12-22" || detail.ZonedAt.Timestamp() != now.Timestamp() || detail.StartedAt.Timestamp() != now.Timestamp() ||
			detail.Payload.Get("key").String() != "value" || detail.DeptId != parent || detail.AreaId != child || detail.UserId != f.User ||
			detail.Name != in.Name || detail.SmallValue == nil || *detail.SmallValue != *in.SmallValue || detail.Quantity == nil || *detail.Quantity != *in.Quantity || detail.Memo != in.Memo || detail.Color != in.Color || detail.Icon != in.Icon ||
			detail.Enabled != in.Enabled || detail.Active != in.Active || detail.Rating != in.Rating || detail.State != in.State || detail.Choice != in.Choice ||
			detail.Phone != in.Phone || detail.Email != in.Email || detail.Ip != in.Ip || detail.IdentityCard != in.IdentityCard || detail.Digits != in.Digits || detail.Amount != in.Amount {
			return fmt.Errorf("wrong round trip: %+v", detail)
		}
		list.States = []string{"missing"}
		if out, err := service.List(ctx, list); err != nil || out.Total != 0 {
			return fmt.Errorf("missing value query %+v %v", out, err)
		}
		invalid := "2.34567"
		list.PriceFrom = &invalid
		if _, err := service.List(ctx, list); err == nil {
			return fmt.Errorf("accepted excessive query scale")
		}
		// 模拟已有 JSONB 数据含超出浏览器精度的数字，详情必须先拒绝，避免原样保存时被改写。
		if _, err := tx.Model("gen_control_matrix").Where("id", item.Id).Data("payload", gjson.New(`{"lines":[{"qty":9007199254740993}]}`)).Update(); err != nil {
			return err
		}
		if _, err := service.Detail(ctx, item.Id); err == nil {
			return fmt.Errorf("unsafe JSON returned to browser")
		}
		edit := model.GenControlMatrixUpdateInput{GenControlMatrixCreateInput: in}
		zero := 0
		edit.Id = item.Id
		edit.Quantity = &zero
		if err := service.Update(ctx, edit); err == nil {
			return fmt.Errorf("accepted explicit zero for positive integer")
		}
		edit.Quantity = nil
		edit.Day, edit.StartedAt, edit.ZonedAt, edit.Payload = nil, nil, nil, nil
		edit.Id, edit.Price, edit.States, edit.Files, edit.Active = item.Id, "", nil, nil, 1
		if err := service.Update(ctx, edit); err != nil {
			return err
		}
		updated, err := service.Detail(ctx, item.Id)
		if err != nil || updated.Quantity != nil || updated.Day != nil || updated.StartedAt != nil || updated.ZonedAt != nil || updated.Payload != nil || updated.Price != "" || len(updated.States) > 0 || len(updated.Files) > 0 || updated.Active != 1 {
			return fmt.Errorf("clear values: %+v %v", updated, err)
		}
		if err := service.Delete(ctx, []int64{item.Id}); err != nil {
			return err
		}
		const resource = "gencheck:gen-control-matrix"
		if err := bizfixture.SetActorPermissions(ctx, tx, f, 1, append([]string{resource + ":deleted:list", resource + ":deleted:restore"}, referenceCodes...)); err != nil {
			return err
		}
		deleted, err := recycle.New().List(ctx, &model.DeletedDataListInput{Resource: resource, Keyword: in.Name, Page: 1, PageSize: 10})
		if err != nil || deleted.Total != 1 || deleted.Items[0].Values["body"] != item.Body {
			return fmt.Errorf("recycle bin should show the list summary: %+v %v", deleted, err)
		}
		if err := recycle.New().Restore(ctx, &model.DeletedDataMutationInput{Resource: resource, Ids: []int64{item.Id}}); err != nil {
			return err
		}
		restored, err := service.Detail(ctx, item.Id)
		if err != nil || restored.Body != detail.Body {
			return fmt.Errorf("restoring changed rich text: %+v %v", restored, err)
		}
		// 只能看本人数据时，部门选择框里没有别的部门：直接调接口新选这样的部门存不进去。
		if err := bizfixture.SetActorPermissions(ctx, tx, f, 4, referenceCodes); err != nil {
			return err
		}
		outside := in
		outside.Name, outside.UserId, outside.Users = "control-outside", 0, nil
		if err := service.Create(ctx, outside); err == nil {
			return fmt.Errorf("a department outside the reference options was accepted")
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, 1, referenceCodes); err != nil {
			return err
		}
		in.Choice, in.Enabled = 1, false // 与无关的组合和条件索引错开
		err = service.Create(ctx, in)
		if msg, ok := inputerror.Message(err); !ok || !strings.HasSuffix(msg.Key, ".name_unique") {
			return fmt.Errorf("duplicate name missing field-specific error: %+v %v", msg, err)
		}
		return nil
	})
}
