package system

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/admin/system"
	"vogo/internal/consts"
	"vogo/internal/model"
	notificationservice "vogo/internal/service/notification"
	"vogo/utility/viewtime"
)

var Notice = cNotice{}

type cNotice struct{}

// List 获取通知公告列表
func (c *cNotice) List(ctx context.Context, req *v1.NoticeListReq) (res *v1.NoticeListRes, err error) {
	output, err := notificationservice.Notice().List(ctx, mapNoticeListInput(req))
	if err != nil {
		return nil, err
	}
	return mapNoticeListOutput(output), nil
}

// Edit 创建或更新通知公告
func (c *cNotice) Edit(ctx context.Context, req *v1.NoticeEditReq) (res *v1.NoticeEditRes, err error) {
	err = notificationservice.Notice().Edit(ctx, mapNoticeEditInput(req))
	return &v1.NoticeEditRes{}, err
}

// Delete 删除通知公告
func (c *cNotice) Delete(ctx context.Context, req *v1.NoticeDeleteReq) (res *v1.NoticeDeleteRes, err error) {
	err = notificationservice.Notice().Delete(ctx, req.Ids)
	return &v1.NoticeDeleteRes{}, err
}

// SetStatus 修改通知公告状态
func (c *cNotice) SetStatus(ctx context.Context, req *v1.NoticeStatusReq) (res *v1.NoticeStatusRes, err error) {
	err = notificationservice.Notice().SetStatus(ctx, req.Ids, req.Status)
	return &v1.NoticeStatusRes{}, err
}

func (c *cNotice) InboxList(ctx context.Context, req *v1.NoticeInboxListReq) (*v1.NoticeInboxListRes, error) {
	output, err := notificationservice.Notice().InboxList(ctx, model.NoticeInboxListInput{
		Keyword: req.Keyword, Category: req.SourceKind, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo,
		Page:       req.Page,
		PageSize:   req.PageSize,
		UnreadOnly: req.UnreadOnly,
	})
	if err != nil {
		return nil, err
	}
	items := make([]v1.NoticeInboxItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.NoticeInboxItem{
			SourceKind: item.SourceKind,
			Id:         item.Id,
			NoticeId:   item.NoticeId,
			Title:      item.Title,
			Content:    item.Content,
			Type:       item.Type,
			IsRead:     item.IsRead,
			CreatedAt:  viewtime.Format(item.CreatedAt),
		})
	}
	return &v1.NoticeInboxListRes{Items: items, Total: output.Total, UnreadCount: output.UnreadCount}, nil
}

func (c *cNotice) MarkRead(ctx context.Context, req *v1.NoticeInboxReadReq) (*v1.NoticeInboxReadRes, error) {
	return &v1.NoticeInboxReadRes{}, notificationservice.Notice().MarkInboxRead(ctx, req.Id)
}

func (c *cNotice) MarkAllRead(ctx context.Context, req *v1.NoticeInboxReadAllReq) (*v1.NoticeInboxReadAllRes, error) {
	return &v1.NoticeInboxReadAllRes{}, notificationservice.Notice().MarkAllInboxRead(ctx)
}

func (c *cNotice) Dismiss(ctx context.Context, req *v1.NoticeInboxDismissReq) (*v1.NoticeInboxDismissRes, error) {
	return &v1.NoticeInboxDismissRes{}, notificationservice.Notice().DismissInboxItem(ctx, req.Ids)
}

func (c *cNotice) Clear(ctx context.Context, req *v1.NoticeInboxClearReq) (*v1.NoticeInboxClearRes, error) {
	return &v1.NoticeInboxClearRes{}, notificationservice.Notice().ClearInbox(ctx)
}

// inboxStreamHeartbeat 是收件箱推送的心跳间隔，每次心跳都复核一次会话。
const inboxStreamHeartbeat = 25 * time.Second

func (c *cNotice) Stream(ctx context.Context, req *v1.NoticeInboxStreamReq) (*v1.NoticeInboxStreamRes, error) {
	r := g.RequestFromCtx(ctx)
	sessionId := r.GetCtxVar(consts.CtxKeySessionId).String()
	sessionVersion := r.GetCtxVar(consts.CtxKeySessionVersion).Int64()
	events, unsubscribe, err := notificationservice.Notice().SubscribeInbox(ctx)
	if err != nil {
		return nil, err
	}
	defer unsubscribe()
	err = serveInboxStream(ctx, r, events, inboxStreamHeartbeat, func(ctx context.Context) error {
		return notificationservice.Notice().ValidateInboxStream(ctx, sessionId, sessionVersion)
	})
	return &v1.NoticeInboxStreamRes{}, err
}

// serveInboxStream 持续推送收件箱变化，直到客户端断开或心跳复核发现会话失效（返回该错误，连接随之结束）。
func serveInboxStream(ctx context.Context, r *ghttp.Request, events <-chan struct{}, interval time.Duration, validate func(context.Context) error) error {
	r.Response.Header().Set("Content-Type", "text/event-stream")
	r.Response.Header().Set("Cache-Control", "no-cache")
	r.Response.Header().Set("Connection", "keep-alive")
	r.Response.Header().Set("X-Accel-Buffering", "no")
	heartbeat := time.NewTicker(interval)
	defer heartbeat.Stop()
	r.Response.Write("event: ready\ndata: {}\n\n")
	r.Response.Flush()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-events:
			r.Response.Write("event: inbox\ndata: {}\n\n")
			r.Response.Flush()
		case <-heartbeat.C:
			if err := validate(ctx); err != nil {
				if ctx.Err() != nil {
					return nil
				}
				return err
			}
			r.Response.Write(": heartbeat\n\n")
			r.Response.Flush()
		}
	}
}

func (c *cNotice) InboxDetail(ctx context.Context, req *v1.NoticeInboxDetailReq) (*v1.NoticeInboxDetailRes, error) {
	item, err := notificationservice.Notice().InboxDetail(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return &v1.NoticeInboxDetailRes{Item: v1.NoticeInboxItem{Id: item.Id, NoticeId: item.NoticeId, Title: item.Title, Content: item.Content, Type: item.Type, IsRead: item.IsRead, CreatedAt: viewtime.Format(item.CreatedAt), SourceKind: item.SourceKind}}, nil
}
func (c *cNotice) MarkReadBatch(ctx context.Context, req *v1.NoticeInboxReadBatchReq) (*v1.NoticeInboxReadBatchRes, error) {
	return &v1.NoticeInboxReadBatchRes{}, notificationservice.Notice().MarkInboxReadBatch(ctx, req.Ids)
}
