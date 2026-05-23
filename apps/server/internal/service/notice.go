package service

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	v1 "vogo/api/admin/system"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/utility"
)

type sNotice struct{}

var noticeService = &sNotice{}

func Notice() *sNotice {
	return noticeService
}

// List 获取通知公告分页列表
func (s *sNotice) List(ctx context.Context, req *v1.NoticeListReq) (*v1.NoticeListRes, error) {
	buildModel := func() *gdb.Model {
		model := dao.AdminNotice.Ctx(ctx).Where(do.AdminNotice{TenantId: tenantIdFromContext(ctx)})
		if req.Title != "" {
			model = model.Where("title ILIKE ?", "%"+req.Title+"%")
		}
		if req.Type > 0 {
			model = model.Where("type", req.Type)
		}
		if req.Status > 0 {
			model = model.Where("status", req.Status)
		}
		return model
	}

	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize

	var result []v1.NoticeItem
	if err := buildModel().
		Fields("id,title,content,type,status,sort,remark,created_at").
		Order("sort ASC, id DESC").
		Limit(offset, req.PageSize).
		Scan(&result); err != nil {
		return nil, err
	}
	if result == nil {
		result = []v1.NoticeItem{}
	}

	return &v1.NoticeListRes{Items: result, Total: total}, nil
}

// Edit 创建或更新通知公告
func (s *sNotice) Edit(ctx context.Context, req *v1.NoticeEditReq) error {
	if req.Id > 0 {
		_, err := dao.AdminNotice.Ctx(ctx).
			Where(do.AdminNotice{TenantId: tenantIdFromContext(ctx)}).
			Where("id", req.Id).
			Data(do.AdminNotice{
				Title:     req.Title,
				Content:   req.Content,
				Type:      req.Type,
				Status:    req.Status,
				Sort:      req.Sort,
				Remark:    req.Remark,
				UpdatedBy: userIdFromContext(ctx),
			}).
			Update()
		return err
	}

	_, err := dao.AdminNotice.Ctx(ctx).Data(do.AdminNotice{
		Id:        utility.GenID(),
		TenantId:  tenantIdFromContext(ctx),
		Title:     req.Title,
		Content:   req.Content,
		Type:      req.Type,
		Status:    req.Status,
		Sort:      req.Sort,
		Remark:    req.Remark,
		CreatedBy: userIdFromContext(ctx),
	}).Insert()
	return err
}

// Delete 删除通知公告
func (s *sNotice) Delete(ctx context.Context, ids []int64) error {
	for _, id := range ids {
		if _, err := dao.AdminNotice.Ctx(ctx).
			Where(do.AdminNotice{TenantId: tenantIdFromContext(ctx)}).
			Where("id", id).
			Data(do.AdminNotice{DeletedBy: userIdFromContext(ctx)}).
			Update(); err != nil {
			return err
		}
		if _, err := dao.AdminNotice.Ctx(ctx).
			Where(do.AdminNotice{TenantId: tenantIdFromContext(ctx)}).
			Where("id", id).
			Delete(); err != nil {
			return err
		}
	}
	return nil
}

// SetStatus 修改通知公告状态
func (s *sNotice) SetStatus(ctx context.Context, id int64, status int) error {
	_, err := dao.AdminNotice.Ctx(ctx).
		Where(do.AdminNotice{TenantId: tenantIdFromContext(ctx)}).
		Where("id", id).
		Data(do.AdminNotice{Status: status, UpdatedBy: userIdFromContext(ctx)}).
		Update()
	return err
}
