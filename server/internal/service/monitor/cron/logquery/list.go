// Package logquery 供定时任务日志页面和导出任务共用。查询不依赖调度引擎。
package logquery

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/i18n"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
)

// ItemFields 是任务日志列表和详情共用的字段。
const ItemFields = "id, tenant_id, task_id, task_name, invoke_target, trigger_kind, status, error, text_params, duration, created_at, started_at, finished_at, retry_of, confirmed_by, confirmed_at, confirm_remark"

// Row 是读出的任务日志：error 存编码，TextParams 是它的参数，只用来渲染，不返回给接口。
type Row struct {
	model.CronLogItem
	TextParams string
}

// item 按查看人的语言渲染失败原因。
func (row Row) Item(ctx context.Context) model.CronLogItem {
	item := row.CronLogItem
	item.Error = i18n.Stored(ctx, item.Error, row.TextParams)
	return item
}

func List(ctx context.Context, req *model.CronLogListInput) (*model.CronLogListOutput, error) {
	// 页面列表：总数只数到上限，只能翻看前面这些。
	ctx = pgmodel.WithCappedListTotal(ctx)
	if err := pgmodel.CheckListPage(ctx, req.Page, req.PageSize); err != nil {
		return nil, err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)

	buildModel := func() *gdb.Model {
		model := dao.SysCronLog.Ctx(ctx).Where(do.SysCronLog{TenantId: tenantId})
		if req.TaskId > 0 {
			model = model.Where(do.SysCronLog{TaskId: req.TaskId})
		}
		if req.Status >= 0 {
			model = model.Where("status", req.Status)
		}
		// 日志保存执行时的任务名称和调用目标，任务删除后仍可按这两项查到。
		if invokeTarget := strings.TrimSpace(req.InvokeTarget); invokeTarget != "" {
			model = model.Where(do.SysCronLog{InvokeTarget: invokeTarget})
		}
		if taskName := strings.TrimSpace(req.TaskName); taskName != "" {
			condition, args := fieldpolicy.TranslatedKeywordSQL(ctx, "task_name", i18n.SeedKeys("cron"), taskName)
			model = model.Where(condition, args...)
		}
		return model
	}

	total, totalCapped, err := pgmodel.ListTotal(ctx, buildModel())
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	var rows []Row
	if err := buildModel().
		Fields(ItemFields).
		Order(listfilter.Order(ctx, "cronLog", "", "created_at DESC, id DESC")).
		Limit(offset, req.PageSize).
		Scan(&rows); err != nil {
		return nil, err
	}
	items := make([]model.CronLogItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, row.Item(ctx))
	}
	return &model.CronLogListOutput{Items: items, Total: total, TotalCapped: totalCapped}, nil
}
