package system

import (
	"context"

	v1 "vogo/api/admin/system"
	"vogo/internal/service"
)

var Notice = cNotice{}

type cNotice struct{}

// List 获取通知公告列表
func (c *cNotice) List(ctx context.Context, req *v1.NoticeListReq) (res *v1.NoticeListRes, err error) {
	return service.Notice().List(ctx, req)
}

// Edit 创建或更新通知公告
func (c *cNotice) Edit(ctx context.Context, req *v1.NoticeEditReq) (res *v1.NoticeEditRes, err error) {
	err = service.Notice().Edit(ctx, req)
	return &v1.NoticeEditRes{}, err
}

// Delete 删除通知公告
func (c *cNotice) Delete(ctx context.Context, req *v1.NoticeDeleteReq) (res *v1.NoticeDeleteRes, err error) {
	err = service.Notice().Delete(ctx, req.Ids)
	return &v1.NoticeDeleteRes{}, err
}

// SetStatus 修改通知公告状态
func (c *cNotice) SetStatus(ctx context.Context, req *v1.NoticeStatusReq) (res *v1.NoticeStatusRes, err error) {
	err = service.Notice().SetStatus(ctx, req.Id, req.Status)
	return &v1.NoticeStatusRes{}, err
}
