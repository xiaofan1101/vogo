package service

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/utility"
)

type sPost struct{}

var postService = &sPost{}

func Post() *sPost {
	return postService
}

// List 获取岗位分页列表
func (s *sPost) List(ctx context.Context, req *model.PostListInput) (*model.PostListOutput, error) {
	buildModel := func() *gdb.Model {
		model := dao.AdminPost.Ctx(ctx).Where(do.AdminPost{TenantId: tenantIdFromContext(ctx)})
		if req.Name != "" {
			model = model.Where("name ILIKE ?", "%"+req.Name+"%")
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

	var result []model.PostItem
	if err := buildModel().
		Fields("id,name,code,status,sort,remark,created_at").
		Order("sort ASC, id ASC").
		Limit(offset, req.PageSize).
		Scan(&result); err != nil {
		return nil, err
	}
	if result == nil {
		result = []model.PostItem{}
	}

	return &model.PostListOutput{Items: result, Total: total}, nil
}

// Edit 创建或更新岗位
func (s *sPost) Edit(ctx context.Context, req *model.PostEditInput) error {
	if req.Id > 0 {
		_, err := dao.AdminPost.Ctx(ctx).
			Where(do.AdminPost{TenantId: tenantIdFromContext(ctx)}).
			Where("id", req.Id).
			Data(do.AdminPost{
				Name:      req.Name,
				Code:      req.Code,
				Status:    req.Status,
				Sort:      req.Sort,
				Remark:    req.Remark,
				UpdatedBy: userIdFromContext(ctx),
			}).
			Update()
		return err
	}

	_, err := dao.AdminPost.Ctx(ctx).Data(do.AdminPost{
		Id:        utility.GenID(),
		TenantId:  tenantIdFromContext(ctx),
		Name:      req.Name,
		Code:      req.Code,
		Status:    req.Status,
		Sort:      req.Sort,
		Remark:    req.Remark,
		CreatedBy: userIdFromContext(ctx),
	}).Insert()
	return err
}

// Delete 删除岗位
func (s *sPost) Delete(ctx context.Context, ids []int64) error {
	for _, id := range ids {
		model := dao.AdminPost.Ctx(ctx).Where(do.AdminPost{TenantId: tenantIdFromContext(ctx)}).Where("id", id)
		if _, err := model.Data(do.AdminPost{DeletedBy: userIdFromContext(ctx)}).Update(); err != nil {
			return err
		}
		if _, err := dao.AdminPost.Ctx(ctx).
			Where(do.AdminPost{TenantId: tenantIdFromContext(ctx)}).
			Where("id", id).
			Delete(); err != nil {
			return err
		}
	}
	return nil
}

// SetStatus 修改岗位状态
func (s *sPost) SetStatus(ctx context.Context, id int64, status int) error {
	_, err := dao.AdminPost.Ctx(ctx).
		Where(do.AdminPost{TenantId: tenantIdFromContext(ctx)}).
		Where("id", id).
		Data(do.AdminPost{Status: status, UpdatedBy: userIdFromContext(ctx)}).
		Update()
	return err
}
