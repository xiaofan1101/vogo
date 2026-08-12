package jobcenter

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/model/do"
	jobmodel "vogo/internal/model/jobcenter"
	coreService "vogo/internal/service"
	"vogo/utility"
)

func (s *Service) Overview(ctx context.Context) (*jobmodel.OverviewOutput, error) {
	tenantId := tenantIdFromContext(ctx)
	var output jobmodel.OverviewOutput
	jobModel := dao.JobDefinition.Ctx(ctx).As("j").Where("j.tenant_id", tenantId).Where("j.deleted_at IS NULL")
	var err error
	jobModel, err = applyJobDataScope(ctx, jobModel, "j")
	if err != nil {
		return nil, err
	}
	if output.JobCount, err = jobModel.Clone().Count(); err != nil {
		return nil, err
	}
	if output.EnabledJobCount, err = jobModel.Clone().Where("j.status", jobmodel.StatusEnabled).Count(); err != nil {
		return nil, err
	}

	// Executor groups have no department owner. Agent metrics therefore include
	// only groups referenced by at least one job visible to the current user.
	var visibleGroupIDs []int64
	if err = jobModel.Clone().Fields("DISTINCT j.executor_group_id").Scan(&visibleGroupIDs); err != nil {
		return nil, err
	}
	if len(visibleGroupIDs) > 0 {
		agentModel := dao.JobAgent.Ctx(ctx).Where("tenant_id", tenantId).WhereIn("executor_group_id", visibleGroupIDs).Where("deleted_at IS NULL")
		if output.AgentCount, err = agentModel.Clone().Count(); err != nil {
			return nil, err
		}
		if output.OnlineAgentCount, err = agentModel.Clone().Where("status", "online").Count(); err != nil {
			return nil, err
		}
	}

	executionModel := dao.JobExecution.Ctx(ctx).As("e").Where("e.tenant_id", tenantId).Where("e.deleted_at IS NULL")
	executionModel, err = applyExecutionSnapshotDataScope(ctx, executionModel, "e")
	if err != nil {
		return nil, err
	}
	if output.RunningExecutionCount, err = executionModel.Clone().WhereIn("e.status", []string{"dispatching", "running", "cancelling"}).Count(); err != nil {
		return nil, err
	}
	todayModel := executionModel.Clone().Where("e.created_at >= CURRENT_DATE")
	if output.TodayExecutionCount, err = todayModel.Clone().Count(); err != nil {
		return nil, err
	}
	if output.TodaySuccessCount, err = todayModel.Clone().Where("e.status", jobmodel.ExecutionStatusSucceeded).Count(); err != nil {
		return nil, err
	}
	if output.TodayFailedCount, err = todayModel.Clone().WhereIn("e.status", []string{jobmodel.ExecutionStatusFailed, jobmodel.ExecutionStatusTimedOut}).Count(); err != nil {
		return nil, err
	}
	return &output, nil
}

func (s *Service) ExecutorGroupList(ctx context.Context, input jobmodel.ExecutorGroupListInput) (*jobmodel.ExecutorGroupListOutput, error) {
	if err := requireAllDataScope(ctx); err != nil {
		return nil, err
	}
	tenantId := tenantIdFromContext(ctx)
	where := dao.JobExecutorGroup.Ctx(ctx).As("g").Where("g.tenant_id", tenantId).Where("g.deleted_at IS NULL")
	if keyword := strings.TrimSpace(input.Keyword); keyword != "" {
		where = where.Where("(g.name ILIKE ? OR g.code ILIKE ?)", "%"+keyword+"%", "%"+keyword+"%")
	}
	if input.Status != "" {
		where = where.Where("g.status", input.Status)
	}
	total, err := where.Clone().Count()
	if err != nil {
		return nil, err
	}
	items := make([]jobmodel.ExecutorGroupItem, 0)
	err = where.Fields(`g.id,g.code,g.name,g.description,g.status,g.route_strategy,g.block_strategy,g.max_concurrency,g.trusted_execution,g.updated_at,
		(SELECT COUNT(*) FROM job_agent a WHERE a.tenant_id=g.tenant_id AND a.executor_group_id=g.id AND a.deleted_at IS NULL) AS agent_count,
		(SELECT COUNT(*) FROM job_agent a WHERE a.tenant_id=g.tenant_id AND a.executor_group_id=g.id AND a.status='online' AND a.deleted_at IS NULL) AS online_agent_count`).
		Order("g.created_at DESC").Limit((input.Page-1)*input.PageSize, input.PageSize).Scan(&items)
	return &jobmodel.ExecutorGroupListOutput{Items: items, Total: total}, err
}

func (s *Service) ExecutorGroupOptions(ctx context.Context) ([]jobmodel.ExecutorGroupOption, error) {
	items := make([]jobmodel.ExecutorGroupOption, 0)
	err := dao.JobExecutorGroup.Ctx(ctx).Fields("id,code,name,trusted_execution").
		Where(do.JobExecutorGroup{TenantId: tenantIdFromContext(ctx), Status: jobmodel.StatusEnabled}).
		Where("deleted_at IS NULL").Order("name ASC,id ASC").Scan(&items)
	return items, err
}

func (s *Service) ExecutorGroupSave(ctx context.Context, input jobmodel.ExecutorGroupSaveInput) (int64, error) {
	if err := requireAllDataScope(ctx); err != nil {
		return 0, err
	}
	tenantId, userId := tenantIdFromContext(ctx), userIdFromContext(ctx)
	input.Code, input.Name = strings.TrimSpace(input.Code), strings.TrimSpace(input.Name)
	if input.Code == "" || input.Name == "" || input.MaxConcurrency < 1 {
		return 0, inputError("执行器组参数不完整")
	}
	if input.TrustedExecution {
		allowed, err := coreService.Menu().HasAnyAccessCode(ctx, userId, []string{"job-center:job:script"})
		if err != nil {
			return 0, err
		}
		if !allowed {
			return 0, permissionError("无脚本任务权限，不能启用受信执行")
		}
	}
	data := do.JobExecutorGroup{
		TenantId: tenantId, Code: input.Code, Name: input.Name, Description: input.Description,
		RouteStrategy: input.RouteStrategy, BlockStrategy: input.BlockStrategy,
		MaxConcurrency: input.MaxConcurrency, TrustedExecution: input.TrustedExecution, Status: normalizeStatus(input.Enabled), UpdatedBy: userId,
	}
	if input.Id > 0 {
		err := s.transaction(ctx, func(txCtx context.Context, tx gdb.TX) error {
			var current struct {
				Id               int64 `json:"id"`
				TrustedExecution bool  `json:"trusted_execution"`
			}
			if err := optionalScanError(tx.Model(dao.JobExecutorGroup.Table()).Ctx(txCtx).Fields("id,trusted_execution").
				Where(do.JobExecutorGroup{Id: input.Id, TenantId: tenantId}).Where("deleted_at IS NULL").LockUpdate().Scan(&current)); err != nil {
				return err
			}
			if current.Id == 0 {
				return businessError("执行器组不存在")
			}
			if current.TrustedExecution && !input.TrustedExecution {
				count, err := tx.Model(dao.JobDefinition.Table()).Ctx(txCtx).
					Where(do.JobDefinition{TenantId: tenantId, ExecutorGroupId: input.Id}).
					WhereIn("handler_type", trustedExecutionHandlerTypes()).Where("deleted_at IS NULL").Count()
				if err != nil {
					return err
				}
				if count > 0 {
					return businessError("受信执行器组仍有关联脚本或命令任务，不能关闭受信执行")
				}
			}
			_, err := tx.Model(dao.JobExecutorGroup.Table()).Ctx(txCtx).
				Where(do.JobExecutorGroup{Id: input.Id, TenantId: tenantId}).Data(data).Update()
			return err
		})
		return input.Id, err
	}
	input.Id = utility.GenID()
	data.Id, data.CreatedBy = input.Id, userId
	_, err := dao.JobExecutorGroup.Ctx(ctx).Data(data).Insert()
	return input.Id, err
}

func (s *Service) ExecutorGroupDelete(ctx context.Context, id int64) error {
	if err := requireAllDataScope(ctx); err != nil {
		return err
	}
	tenantId := tenantIdFromContext(ctx)
	return s.transaction(ctx, func(txCtx context.Context, tx gdb.TX) error {
		var group struct {
			Id int64 `json:"id"`
		}
		if err := optionalScanError(tx.Model(dao.JobExecutorGroup.Table()).Ctx(txCtx).Fields("id").
			Where(do.JobExecutorGroup{Id: id, TenantId: tenantId}).Where("deleted_at IS NULL").LockUpdate().Scan(&group)); err != nil {
			return err
		}
		if group.Id == 0 {
			return businessError("执行器组不存在")
		}
		count, err := tx.Model(dao.JobAgent.Table()).Ctx(txCtx).
			Where(do.JobAgent{TenantId: tenantId, ExecutorGroupId: id}).Where("deleted_at IS NULL").Count()
		if err != nil {
			return err
		}
		jobs, err := tx.Model(dao.JobDefinition.Table()).Ctx(txCtx).
			Where(do.JobDefinition{TenantId: tenantId, ExecutorGroupId: id}).Where("deleted_at IS NULL").Count()
		if err != nil {
			return err
		}
		if count > 0 || jobs > 0 {
			return businessError("执行器组仍有关联 Agent 或任务，不能删除")
		}
		_, err = tx.Model(dao.JobExecutorGroup.Table()).Ctx(txCtx).
			Where(do.JobExecutorGroup{Id: id, TenantId: tenantId}).Where("deleted_at IS NULL").Data(do.JobExecutorGroup{
			DeletedAt: gtime.Now(), DeletedBy: userIdFromContext(ctx), UpdatedBy: userIdFromContext(ctx),
		}).Update()
		return err
	})
}

func (s *Service) ExecutorGroupStatus(ctx context.Context, id int64, enabled bool) error {
	if err := requireAllDataScope(ctx); err != nil {
		return err
	}
	tenantID := tenantIdFromContext(ctx)
	return s.transaction(ctx, func(txCtx context.Context, tx gdb.TX) error {
		var group struct {
			Id int64 `json:"id"`
		}
		if err := optionalScanError(tx.Model(dao.JobExecutorGroup.Table()).Ctx(txCtx).Fields("id").Where(do.JobExecutorGroup{Id: id, TenantId: tenantID}).Where("deleted_at IS NULL").LockUpdate().Scan(&group)); err != nil {
			return err
		}
		if group.Id == 0 {
			return businessError("执行器组不存在")
		}
		if !enabled {
			active, err := tx.Model(dao.JobExecutionAttempt.Table()).Ctx(txCtx).As("a").InnerJoin("job_execution e", "e.id=a.execution_id AND e.tenant_id=a.tenant_id").
				Where("a.tenant_id", tenantID).Where("e.executor_group_id", id).
				WhereIn("a.status", []string{jobmodel.ExecutionStatusDispatching, jobmodel.ExecutionStatusRunning, jobmodel.ExecutionStatusCancelling}).Where("a.deleted_at IS NULL").Count()
			if err != nil {
				return err
			}
			if active > 0 {
				return businessError("执行器组仍有运行中任务，请先排空")
			}
		}
		_, err := tx.Model(dao.JobExecutorGroup.Table()).Ctx(txCtx).Where(do.JobExecutorGroup{Id: id, TenantId: tenantID}).Data(do.JobExecutorGroup{
			Status: normalizeStatus(enabled), UpdatedBy: userIdFromContext(ctx),
		}).Update()
		return err
	})
}

func (s *Service) AgentList(ctx context.Context, input jobmodel.AgentListInput) (*jobmodel.AgentListOutput, error) {
	if err := requireAllDataScope(ctx); err != nil {
		return nil, err
	}
	tenantId := tenantIdFromContext(ctx)
	model := dao.JobAgent.Ctx(ctx).As("a").LeftJoin("job_executor_group g", "g.id=a.executor_group_id AND g.tenant_id=a.tenant_id AND g.deleted_at IS NULL").
		Where("a.tenant_id", tenantId).Where("a.deleted_at IS NULL")
	if keyword := strings.TrimSpace(input.Keyword); keyword != "" {
		model = model.Where("(a.agent_id ILIKE ? OR a.name ILIKE ? OR a.hostname ILIKE ?)", "%"+keyword+"%", "%"+keyword+"%", "%"+keyword+"%")
	}
	if input.GroupId > 0 {
		model = model.Where("a.executor_group_id", input.GroupId)
	}
	if input.Status != "" {
		model = model.Where("a.status", input.Status)
	}
	total, err := model.Clone().Count()
	if err != nil {
		return nil, err
	}
	items := make([]jobmodel.AgentItem, 0)
	err = model.Fields("a.id,a.executor_group_id AS group_id,COALESCE(g.name,'') AS group_name,a.agent_id,a.name,a.hostname,a.ip,a.version,a.os,a.arch,a.status,a.total_slots,a.available_slots,a.last_seen_at,a.updated_at").
		Order("a.created_at DESC").Limit((input.Page-1)*input.PageSize, input.PageSize).Scan(&items)
	return &jobmodel.AgentListOutput{Items: items, Total: total}, err
}

func (s *Service) AgentCredential(ctx context.Context, input jobmodel.AgentCredentialInput) (*jobmodel.CredentialOutput, error) {
	if err := requireAllDataScope(ctx); err != nil {
		return nil, err
	}
	if err := validateAgentCredentialInput(input); err != nil {
		return nil, err
	}
	credential, err := GenerateCredential(AgentTokenPrefix)
	if err != nil {
		return nil, err
	}
	tenantId, userId := tenantIdFromContext(ctx), userIdFromContext(ctx)
	output := &jobmodel.CredentialOutput{TokenId: credential.TokenID, Token: credential.Token, CreatedAt: gtime.Now().String()}
	err = s.transaction(ctx, func(txCtx context.Context, tx gdb.TX) error {
		var oldTokenId string
		if input.Id > 0 {
			var row struct {
				TokenId         string `json:"token_id"`
				Status          string `json:"status"`
				ExecutorGroupId int64  `json:"executor_group_id"`
			}
			if err := optionalScanError(tx.Model(dao.JobAgent.Table()).Ctx(txCtx).Fields("token_id,status,executor_group_id").Where(do.JobAgent{Id: input.Id, TenantId: tenantId}).Where("deleted_at IS NULL").LockUpdate().Scan(&row)); err != nil {
				return err
			}
			if row.TokenId == "" {
				return businessError("Agent 不存在")
			}
			if row.Status == "disabled" || row.Status == "revoked" {
				return businessError("已停用或撤销的 Agent 不能轮换凭证")
			}
			active, err := tx.Model(dao.JobExecutionAttempt.Table()).Ctx(txCtx).
				Where(do.JobExecutionAttempt{TenantId: tenantId, AgentId: input.Id}).
				WhereIn("status", []string{jobmodel.ExecutionStatusDispatching, jobmodel.ExecutionStatusRunning, jobmodel.ExecutionStatusCancelling}).Where("deleted_at IS NULL").Count()
			if err != nil {
				return err
			}
			if active > 0 {
				return businessError("Agent 仍有运行中任务，请先排空后轮换凭证")
			}
			input.GroupId = row.ExecutorGroupId
			oldTokenId = row.TokenId
			_, err = tx.Model(dao.JobAgent.Table()).Ctx(txCtx).Where(do.JobAgent{Id: input.Id, TenantId: tenantId}).Data(do.JobAgent{
				TokenId: credential.TokenID, SecretHash: credential.SecretHash, Status: "offline", UpdatedBy: userId,
			}).Update()
			if err != nil {
				return err
			}
			output.Id = input.Id
		} else {
			output.Id = utility.GenID()
		}
		var group struct {
			Id               int64 `json:"id"`
			TrustedExecution bool  `json:"trusted_execution"`
		}
		err := optionalScanError(tx.Model(dao.JobExecutorGroup.Table()).Ctx(txCtx).Fields("id,trusted_execution").
			Where(do.JobExecutorGroup{Id: input.GroupId, TenantId: tenantId, Status: jobmodel.StatusEnabled}).Where("deleted_at IS NULL").LockUpdate().Scan(&group))
		if err != nil {
			return err
		}
		if group.Id == 0 {
			return businessError("执行器组不存在或已停用")
		}
		allowed := false
		if group.TrustedExecution {
			allowed, err = coreService.Menu().HasAnyAccessCode(txCtx, userId, []string{"job-center:job:script"})
			if err != nil {
				return err
			}
		}
		if err = validateTrustedAgentCredentialPermission(group.TrustedExecution, allowed); err != nil {
			return err
		}
		if input.Id == 0 {
			_, err := tx.Model(dao.JobAgent.Table()).Ctx(txCtx).Data(do.JobAgent{
				Id: output.Id, TenantId: tenantId, ExecutorGroupId: input.GroupId, AgentId: strings.TrimSpace(input.AgentId), Name: input.Name,
				TokenId: credential.TokenID, SecretHash: credential.SecretHash, Status: "pending", TotalSlots: 1, AvailableSlots: 0, CreatedBy: userId, UpdatedBy: userId,
			}).Insert()
			if err != nil {
				return err
			}
		}
		if oldTokenId != "" {
			if _, err := tx.ExecContext(txCtx, "DELETE FROM public.job_agent_identity_locator WHERE token_id=$1 AND tenant_id=$2", oldTokenId, tenantId); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(txCtx, `INSERT INTO public.job_agent_identity_locator(token_id,tenant_id,agent_id,status) VALUES($1,$2,$3,'active')`, credential.TokenID, tenantId, output.Id)
		return err
	})
	return output, err
}

func validateTrustedAgentCredentialPermission(trustedExecution, hasScriptPermission bool) error {
	if trustedExecution && !hasScriptPermission {
		return permissionError("无脚本任务权限，不能为受信执行器组签发或轮换 Agent 凭证")
	}
	return nil
}

func (s *Service) AgentStatus(ctx context.Context, input jobmodel.AgentStatusInput) error {
	if err := requireAllDataScope(ctx); err != nil {
		return err
	}
	tenantId := tenantIdFromContext(ctx)
	return s.transaction(ctx, func(txCtx context.Context, tx gdb.TX) error {
		var row struct {
			TokenId string `json:"token_id"`
			Status  string `json:"status"`
		}
		if err := optionalScanError(tx.Model(dao.JobAgent.Table()).Ctx(txCtx).Fields("token_id,status").Where(do.JobAgent{Id: input.Id, TenantId: tenantId}).Where("deleted_at IS NULL").LockUpdate().Scan(&row)); err != nil {
			return err
		}
		if row.TokenId == "" || row.Status == "revoked" {
			return businessError("Agent 不存在或凭证已撤销")
		}
		if !input.Enabled {
			active, err := tx.Model(dao.JobExecutionAttempt.Table()).Ctx(txCtx).
				Where(do.JobExecutionAttempt{TenantId: tenantId, AgentId: input.Id}).
				WhereIn("status", []string{jobmodel.ExecutionStatusDispatching, jobmodel.ExecutionStatusRunning, jobmodel.ExecutionStatusCancelling}).Where("deleted_at IS NULL").Count()
			if err != nil {
				return err
			}
			if active > 0 {
				return businessError("Agent 仍有运行中任务，请先排空")
			}
		}
		status, locatorStatus := "disabled", "disabled"
		if input.Enabled {
			status, locatorStatus = "offline", "active"
		}
		if _, err := tx.Model(dao.JobAgent.Table()).Ctx(txCtx).Where(do.JobAgent{Id: input.Id, TenantId: tenantId}).Data(do.JobAgent{Status: status, UpdatedBy: userIdFromContext(ctx)}).Update(); err != nil {
			return err
		}
		_, err := tx.ExecContext(txCtx, "UPDATE public.job_agent_identity_locator SET status=$1,updated_at=NOW() WHERE token_id=$2 AND tenant_id=$3", locatorStatus, row.TokenId, tenantId)
		return err
	})
}

func (s *Service) AgentDrain(ctx context.Context, input jobmodel.AgentDrainInput) error {
	if err := requireAllDataScope(ctx); err != nil {
		return err
	}
	status := "offline"
	if input.Draining {
		status = "draining"
	}
	result, err := dao.JobAgent.Ctx(ctx).Where(do.JobAgent{Id: input.Id, TenantId: tenantIdFromContext(ctx)}).Where("deleted_at IS NULL").WhereNotIn("status", []string{"disabled", "revoked"}).Data(do.JobAgent{
		Status: status, UpdatedBy: userIdFromContext(ctx),
	}).Update()
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return businessError("Agent 不存在或不可排空")
	}
	return nil
}

func (s *Service) AgentDelete(ctx context.Context, id int64) error {
	if err := requireAllDataScope(ctx); err != nil {
		return err
	}
	tenantId := tenantIdFromContext(ctx)
	return s.transaction(ctx, func(txCtx context.Context, tx gdb.TX) error {
		var row struct {
			Id      int64  `json:"id"`
			TokenId string `json:"token_id"`
		}
		if err := optionalScanError(tx.Model(dao.JobAgent.Table()).Ctx(txCtx).Fields("id,token_id").Where(do.JobAgent{Id: id, TenantId: tenantId}).Where("deleted_at IS NULL").LockUpdate().Scan(&row)); err != nil {
			return err
		}
		if row.Id == 0 {
			return businessError("Agent 不存在")
		}
		active, err := tx.Model(dao.JobExecutionAttempt.Table()).Ctx(txCtx).Where(do.JobExecutionAttempt{TenantId: tenantId, AgentId: id}).WhereIn("status", []string{"dispatching", "running", "cancelling"}).Where("deleted_at IS NULL").Count()
		if err != nil {
			return err
		}
		if active > 0 {
			return businessError("Agent 仍有运行中任务，不能删除")
		}
		if _, err := tx.Model(dao.JobAgent.Table()).Ctx(txCtx).Where(do.JobAgent{Id: id, TenantId: tenantId}).Data(do.JobAgent{Status: "revoked", DeletedAt: gtime.Now(), DeletedBy: userIdFromContext(ctx), UpdatedBy: userIdFromContext(ctx)}).Update(); err != nil {
			return err
		}
		_, err = tx.ExecContext(txCtx, "UPDATE public.job_agent_identity_locator SET status='revoked',updated_at=NOW() WHERE token_id=$1 AND tenant_id=$2", row.TokenId, tenantId)
		return err
	})
}
