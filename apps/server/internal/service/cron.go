package service

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	v1 "vogo/api/admin/monitor"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/utility"
)

type sCron struct{}

var cronService = &sCron{}

func Cron() *sCron {
	return cronService
}

func (s *sCron) RunNow(ctx context.Context, id int64) error {
	var task struct {
		Id           int64  `json:"id"`
		Name         string `json:"name"`
		InvokeTarget string `json:"invoke_target"`
	}
	if err := dao.SysCron.Ctx(ctx).
		Fields("id, name, invoke_target").
		Where(do.SysCron{Id: id, TenantId: tenantIdFromContext(ctx)}).
		Scan(&task); err != nil {
		return err
	}
	if task.Id == 0 {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "定时任务不存在")
	}
	return CronEngine().RunTaskNow(ctx, tenantIdFromContext(ctx), task.Name, task.InvokeTarget, 0)
}

// List 获取定时任务分页列表
func (s *sCron) List(ctx context.Context, req *v1.CronListReq) (*v1.CronListRes, error) {
	buildModel := func() *gdb.Model {
		model := dao.SysCron.Ctx(ctx).Where(do.SysCron{TenantId: tenantIdFromContext(ctx)})
		if req.Name != "" {
			model = model.Where("name ILIKE ?", "%"+req.Name+"%")
		}
		if req.GroupName != "" {
			model = model.Where("group_name", req.GroupName)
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

	var result []v1.CronItem
	if err := buildModel().
		Fields("id,name,group_name,invoke_target,cron_expression,misfire_policy,concurrent,status,sort,remark,created_at").
		Order("sort ASC, id ASC").
		Limit(offset, req.PageSize).
		Scan(&result); err != nil {
		return nil, err
	}
	if result == nil {
		result = []v1.CronItem{}
	}

	return &v1.CronListRes{Items: result, Total: total}, nil
}

// Edit 创建或更新定时任务
func (s *sCron) Edit(ctx context.Context, req *v1.CronEditReq) error {
	if req.Id > 0 {
		_, err := dao.SysCron.Ctx(ctx).
			Where(do.SysCron{TenantId: tenantIdFromContext(ctx)}).
			Where("id", req.Id).
			Data(do.SysCron{
				Name:           req.Name,
				GroupName:      req.GroupName,
				InvokeTarget:   req.InvokeTarget,
				CronExpression: req.CronExpression,
				MisfirePolicy:  req.MisfirePolicy,
				Concurrent:     req.Concurrent,
				Status:         req.Status,
				Sort:           req.Sort,
				Remark:         req.Remark,
				UpdatedBy:      userIdFromContext(ctx),
			}).
			Update()
		if err != nil {
			return err
		}
		// 同步更新引擎调度
		CronEngine().RemoveTask(ctx, req.Id)
		if req.Status == consts.StatusEnabled {
			_ = CronEngine().AddTask(ctx, req.Id, req.Name, req.InvokeTarget, req.CronExpression, req.Concurrent)
		}
		return nil
	}

	id := utility.GenID()
	_, err := dao.SysCron.Ctx(ctx).Data(do.SysCron{
		Id:             id,
		TenantId:       tenantIdFromContext(ctx),
		Name:           req.Name,
		GroupName:      req.GroupName,
		InvokeTarget:   req.InvokeTarget,
		CronExpression: req.CronExpression,
		MisfirePolicy:  req.MisfirePolicy,
		Concurrent:     req.Concurrent,
		Status:         req.Status,
		Sort:           req.Sort,
		Remark:         req.Remark,
		CreatedBy:      userIdFromContext(ctx),
	}).Insert()
	if err != nil {
		return err
	}
	if req.Status == consts.StatusEnabled {
		_ = CronEngine().AddTask(ctx, id, req.Name, req.InvokeTarget, req.CronExpression, req.Concurrent)
	}
	return nil
}

// Delete 删除定时任务
func (s *sCron) Delete(ctx context.Context, ids []int64) error {
	for _, id := range ids {
		if _, err := dao.SysCron.Ctx(ctx).
			Where(do.SysCron{TenantId: tenantIdFromContext(ctx)}).
			Where("id", id).
			Data(do.SysCron{DeletedBy: userIdFromContext(ctx)}).
			Update(); err != nil {
			return err
		}
		if _, err := dao.SysCron.Ctx(ctx).
			Where(do.SysCron{TenantId: tenantIdFromContext(ctx)}).
			Where("id", id).
			Delete(); err != nil {
			return err
		}
		CronEngine().RemoveTask(ctx, id)
	}
	return nil
}

// SetStatus 修改定时任务状态
func (s *sCron) SetStatus(ctx context.Context, id int64, status int) error {
	_, err := dao.SysCron.Ctx(ctx).
		Where(do.SysCron{TenantId: tenantIdFromContext(ctx)}).
		Where("id", id).
		Data(do.SysCron{Status: status, UpdatedBy: userIdFromContext(ctx)}).
		Update()
	if err != nil {
		return err
	}

	if status == consts.StatusEnabled {
		var task struct {
			Name           string `json:"name"`
			InvokeTarget   string `json:"invoke_target"`
			CronExpression string `json:"cron_expression"`
			Concurrent     bool   `json:"concurrent"`
		}
		err = dao.SysCron.Ctx(ctx).
			Fields("name,invoke_target,cron_expression,concurrent").
			Where(do.SysCron{TenantId: tenantIdFromContext(ctx)}).
			Where("id", id).
			Scan(&task)
		if err == nil && task.Name != "" {
			_ = CronEngine().AddTask(ctx, id, task.Name, task.InvokeTarget, task.CronExpression, task.Concurrent)
		}
	} else {
		CronEngine().RemoveTask(ctx, id)
	}

	return nil
}
