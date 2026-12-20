package org

import (
	"context"
	"errors"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/lib/pq"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/relations"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/service/audituser"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
)

type PostService struct{}

func NewPostService() *PostService { return &PostService{} }

// List 获取岗位分页列表
func (s *PostService) List(ctx context.Context, req *model.PostListInput) (*model.PostListOutput, error) {
	createdRange, err := listfilter.ParseListCreatedRange(req.CreatedFrom, req.CreatedTo)
	if err != nil {
		return nil, err
	}
	filters, err := listfilter.Prepare(ctx, nil, bizctx.TenantIDOrDefault(ctx), "post", req.Filters, nil)
	if err != nil {
		return nil, err
	}
	baseModel := func() *gdb.Model {
		model := dao.AdminPost.Ctx(ctx).Where(do.AdminPost{TenantId: bizctx.TenantIDOrDefault(ctx)})
		if req.Name != "" {
			condition, args := fieldpolicy.TranslatedKeywordSQL(ctx, "name", i18n.SeedKeys("post"), req.Name)
			model = model.Where(condition, args...)
		}
		if req.Status > 0 {
			model = model.Where("status", req.Status)
		}
		model = createdRange.Apply(model, "created_at")
		if req.Code != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "code ILIKE ?"), pgmodel.LikeContains(strings.TrimSpace(req.Code)))
		}
		return model
	}

	buildModel := func() *gdb.Model { return filters.Apply(baseModel()) }
	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize

	var result []model.PostItem
	if err := buildModel().
		Fields("id,name,code,status,sort,remark,created_by,updated_by,created_at,updated_at").
		Order(listfilter.Order(ctx, "post", "", "sort ASC, id ASC")).
		Limit(offset, req.PageSize).
		Scan(&result); err != nil {
		return nil, err
	}
	if result == nil {
		result = []model.PostItem{}
	}
	if err := audituser.Fill(ctx, bizctx.TenantIDOrDefault(ctx), result, func(item *model.PostItem) *model.AuditInfo {
		return &item.AuditInfo
	}); err != nil {
		return nil, err
	}

	return &model.PostListOutput{Items: result, Total: total}, nil
}

// isPostCodeConflict 判断写入是否撞上租户内岗位编码唯一索引。
func isPostCodeConflict(err error) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && pqErr.Code == "23505" && pqErr.Constraint == "uk_admin_post_code"
}

func postWriteError(err error) error {
	if isPostCodeConflict(err) {
		return inputerror.Invalid("post.code_exists")
	}
	return err
}

func postPosition(ctx context.Context, tx gdb.TX, tenantID string, sort *int, create bool) (any, error) {
	return pgmodel.ManualOrder(dao.AdminPost.Ctx(ctx).TX(tx).Where(do.AdminPost{TenantId: tenantID}), sort, create, 0)
}

// Create 新增岗位，编码由租户内唯一索引约束。
func (s *PostService) Create(ctx context.Context, req *model.PostCreateInput) error {
	tenantID := bizctx.TenantIDOrDefault(ctx)
	userID := bizctx.UserID(ctx)
	err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		position, orderErr := postPosition(ctx, tx, tenantID, req.Sort, true)
		if orderErr != nil {
			return orderErr
		}

		_, err := dao.AdminPost.Ctx(ctx).TX(tx).Data(do.AdminPost{
			Id: snowflake.GenID(), TenantId: tenantID, Name: req.Name, Code: req.Code,
			Status: req.Status, Sort: position, Remark: req.Remark, CreatedBy: userID,
		}).Insert()
		return err
	})
	return postWriteError(err)
}

// Update 修改岗位；编码重复与岗位不存在都返回业务提示。
func (s *PostService) Update(ctx context.Context, req *model.PostUpdateInput) error {
	if req.Id <= 0 {
		return inputerror.Invalid("common.id_required")
	}
	tenantID := bizctx.TenantIDOrDefault(ctx)
	userID := bizctx.UserID(ctx)
	err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		position, orderErr := postPosition(ctx, tx, tenantID, req.Sort, false)
		if orderErr != nil {
			return orderErr
		}

		current, err := dao.AdminPost.Ctx(ctx).TX(tx).Where(do.AdminPost{Id: req.Id, TenantId: tenantID}).Fields("name").One()
		if err != nil {
			return err
		}
		result, err := dao.AdminPost.Ctx(ctx).TX(tx).
			Where(do.AdminPost{Id: req.Id, TenantId: tenantID}).
			Data(do.AdminPost{Name: i18n.KeepSeedKey(current["name"].String(), req.Name), Code: req.Code, Status: req.Status, Sort: position, Remark: req.Remark, UpdatedBy: userID}).
			Update()
		if err != nil {
			return err
		}
		if affected, _ := result.RowsAffected(); affected != 1 {
			return inputerror.Invalid("post.not_found")
		}
		return nil
	})
	return postWriteError(err)
}

// Delete 删除岗位
func (s *PostService) Delete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantID := bizctx.TenantIDOrDefault(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		for _, id := range ids {
			row, err := dao.AdminPost.Ctx(ctx).TX(tx).Where(do.AdminPost{Id: id, TenantId: tenantID}).Fields("id").LockUpdate().One()
			if err != nil {
				return err
			}
			if row.IsEmpty() {
				continue
			}
			if err := relations.ValidateDeletedDataReferences(ctx, tx, "admin_post", id, true); err != nil {
				return err
			}
			if _, err := dao.AdminPost.Ctx(ctx).TX(tx).Where(do.AdminPost{Id: id, TenantId: tenantID}).Data(do.AdminPost{DeletedBy: bizctx.UserID(ctx)}).Update(); err != nil {
				return err
			}
			if _, err := dao.AdminPost.Ctx(ctx).TX(tx).Where(do.AdminPost{Id: id, TenantId: tenantID}).Delete(); err != nil {
				return err
			}
		}
		return nil
	})
}

// SetStatus 修改岗位状态
func (s *PostService) SetStatus(ctx context.Context, ids []int64, status int) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		result, err := dao.AdminPost.Ctx(ctx).TX(tx).
			Where(do.AdminPost{TenantId: tenantId}).
			WhereIn("id", ids).
			Data(do.AdminPost{Status: status, UpdatedBy: bizctx.UserID(ctx)}).
			Update()
		return pgmodel.RequireAffected(result, err, len(ids), "post.some_not_found")
	})
}
