package message

import (
	"context"

	"vogo/api/admin/bot/message/v1"
	"vogo/internal/library/i18n"
	"vogo/internal/library/pgmodel"
	botservice "vogo/internal/service/bot"
	"vogo/utility/viewtime"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	ctx = pgmodel.WithExactListTotal(ctx, req.ExactTotal)
	ctx = pgmodel.WithListPosition(ctx, pgmodel.ListPosition{KnownTotal: req.KnownTotal, AnchorId: req.AnchorId, AnchorIndex: req.AnchorIndex})
	rows, total, capped, err := c.botSvc.Messages(ctx, botservice.MessageListInput{Page: req.Page, PageSize: req.PageSize, Platform: req.Platform,
		Status: req.Status, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo})
	if err != nil {
		return nil, err
	}
	items := make([]v1.Item, 0, len(rows))
	for _, row := range rows {
		items = append(items, v1.Item{ID: row.Id, SourceKind: row.SourceKind, Platform: row.Platform, TargetKind: row.TargetKind, ReceiverName: row.ReceiverName,
			Title: row.Title, Status: row.Status, Attempts: row.Attempts, Error: i18n.Stored(ctx, row.Error, row.TextParams.String()),
			ScheduledAt: viewtime.Format(row.ScheduledAt), SentAt: viewtime.Format(row.SentAt), CreatedAt: viewtime.Format(row.CreatedAt)})
	}
	return &v1.GetListRes{Items: items, Total: total, TotalCapped: capped}, nil
}
