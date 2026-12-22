package alertrule

import (
	"context"

	"github.com/gogf/gf/v2/util/gconv"

	"vogo/api/admin/jobcenter/alertrule/v1"
	commonController "vogo/internal/controller/admin/common"
	jobmodel "vogo/internal/model/jobcenter"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	data, err := c.jobCenterSvc.AlertRuleList(ctx, jobmodel.AlertRuleListInput{PageInput: jobmodel.PageInput{Page: req.Page, PageSize: req.PageSize}, Keyword: req.Keyword, JobId: req.JobId, Status: req.Status})
	if err != nil {
		return nil, err
	}
	items := make([]v1.Item, 0, len(data.Items))
	for _, item := range data.Items {
		items = append(items, v1.Item{AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, Name: item.Name, JobId: item.JobId, JobName: item.JobName, EventTypes: item.EventTypes,
			Channel: item.Channel, Receivers: item.Receivers,
			BotIds: gconv.Strings(item.BotIds), BotUserIds: gconv.Strings(item.BotUserIds), CooldownSeconds: item.CooldownSeconds, Status: item.Status})
	}
	return &v1.GetListRes{Items: items, Total: data.Total}, nil
}
