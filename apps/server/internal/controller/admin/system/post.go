package system

import (
	"context"

	v1 "vogo/api/admin/system"
	systemservice "vogo/internal/service/system"
)

var Post = cPost{}

type cPost struct{}

// List 获取岗位列表
func (c *cPost) List(ctx context.Context, req *v1.PostListReq) (res *v1.PostListRes, err error) {
	output, err := systemservice.Post().List(ctx, mapPostListInput(req))
	if err != nil {
		return nil, err
	}
	return mapPostListOutput(output), nil
}

// Edit 创建或更新岗位
func (c *cPost) Edit(ctx context.Context, req *v1.PostEditReq) (res *v1.PostEditRes, err error) {
	err = systemservice.Post().Edit(ctx, mapPostEditInput(req))
	return &v1.PostEditRes{}, err
}

// Delete 删除岗位
func (c *cPost) Delete(ctx context.Context, req *v1.PostDeleteReq) (res *v1.PostDeleteRes, err error) {
	err = systemservice.Post().Delete(ctx, req.Ids)
	return &v1.PostDeleteRes{}, err
}

// SetStatus 修改岗位状态
func (c *cPost) SetStatus(ctx context.Context, req *v1.PostStatusReq) (res *v1.PostStatusRes, err error) {
	err = systemservice.Post().SetStatus(ctx, req.Ids, req.Status)
	return &v1.PostStatusRes{}, err
}
