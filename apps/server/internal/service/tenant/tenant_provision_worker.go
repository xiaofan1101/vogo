package tenant

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	tenantvalidation "vogo/internal/library/tenancy/validation"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemorg "vogo/internal/service/system/org"
	tenantruntime "vogo/internal/service/tenant/runtime"
)

// 后台建租户：领取 public.tenant_provision 里排队的行，在一个事务里做完建租户的全部事情并删掉这一行，所以租户出现在
// public.tenant 里时就已经全部建好。后台任务的上下文不是 HTTP 请求，没有请求里单条语句 30 秒的上限。

const (
	// tenantProvisionInterval 是检查排队的间隔；新增、重试时本机的后台任务被唤醒立即检查，别的 Server 最迟这么久后领到。
	tenantProvisionInterval = 2 * time.Second
	// tenantProvisionLease 是一次创建的租约。创建过程中（含排队等别的租户挂完分区）这一行一直被创建事务锁住，别的 Server 领不到；租约只在处理它的
	// Server 中途退出时起作用：过期后别的 Server 重新领取。建一个租户约 8.5 毫秒 × 已有租户数，10 分钟够几万个租户。
	tenantProvisionLease = 10 * time.Minute
	// tenantProvisionMaxAttempts 是一行最多处理的次数：临时失败（锁等待超时、连接断开等）第 3 次仍失败、或第 3 次也被
	// 中断时标为创建失败，等平台管理员重试或取消。
	tenantProvisionMaxAttempts = 3
	// tenantProvisionErrorLimit 是失败原因里第三方原文最多保留的字符数。
	tenantProvisionErrorLimit = 500
	// tenantProvisionClaimFields 是领取时读出的列：建租户要用的全部输入和这次的尝试次数。
	tenantProvisionClaimFields = "tenant_id,name,package_id,contact_name,contact_phone,contact_email,domain,expire_at," +
		"grace_days,status,remark,quota_overrides,reprovision,admin_user_id,admin_password_hash,admin_must_change_password,created_by,state,attempts"
)

// tenantProvisionBackoff 是第 1、2 次临时失败后等多久再试。
var tenantProvisionBackoff = []time.Duration{10 * time.Second, 30 * time.Second}

// tenantProvisionPermanentErrors 是再试也不会成功的失败，直接标为创建失败：租户号或域名在排队之后被用掉（比如已删除的
// 租户恢复回原租户后用回原来的域名）、租户号的分区 schema 和已有租户相撞、套餐被删除或停用。
var tenantProvisionPermanentErrors = map[string]bool{
	"tenant.id_taken":                     true,
	tenantIdGenerationFailed:              true,
	"tenant.domain_taken":                 true,
	"tenant.id_unavailable":               true,
	"tenant.package_not_found_or_deleted": true,
	"tenant.package_disabled":             true,
	"tenant.reprovision_not_purged":       true,
}

// errTenantProvisionLeaseLost 表示领到的这一行已经不归自己：租约过期后被别的处理者重新领走，或已被处理完。
var errTenantProvisionLeaseLost = errors.New("建租户的租约已被别的处理者接手")

var (
	tenantProvisionStart sync.Once
	// tenantProvisionWake 唤醒本机的后台建租户；容量 1，已有一次唤醒没处理时不再排。
	tenantProvisionWake = make(chan struct{}, 1)
)

// StartProvisioner 启动后台建租户：每 2 秒检查一次排队，新增、重试后立即检查。多台 Server 同时跑时一行只被一台领到。
func (s *TenantService) StartProvisioner(ctx context.Context) {
	tenantProvisionStart.Do(func() {
		go s.runProvisioner(ctx)
	})
}

func (s *TenantService) runProvisioner(ctx context.Context) {
	ticker := time.NewTicker(tenantProvisionInterval)
	defer ticker.Stop()
	for {
		if err := s.ProcessProvisions(ctx); err != nil && ctx.Err() == nil {
			g.Log().Warningf(ctx, "后台建租户本轮有失败 error=%s", safelog.DiagnosticError(err))
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-tenantProvisionWake:
		}
	}
}

// wakeTenantProvisioner 让本机的后台建租户立即检查一次排队。
func wakeTenantProvisioner() {
	select {
	case tenantProvisionWake <- struct{}{}:
	default:
	}
}

// ProcessProvisions 把现在能领到的排队建租户逐个处理完再返回：后台任务每轮调用它；不起后台任务的测试和接口巡检在新增
// 租户后调用它，等租户真正建好再用。临时失败的推后重试，不在这一轮里再领；返回这一轮各次失败的原因（已写进表）。
func (s *TenantService) ProcessProvisions(ctx context.Context) error {
	if gdb.TXFromCtx(ctx, g.DB().GetGroup()) != nil {
		return errors.New("后台建租户必须在事务之外执行")
	}
	var failures []error
	for ctx.Err() == nil {
		job, ok, err := claimTenantProvision(ctx)
		if err != nil {
			return errors.Join(append(failures, err)...)
		}
		if !ok {
			break
		}
		if err = s.runTenantProvision(ctx, job); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

// claimTenantProvision 领一行排队的建租户：pending 且到了下次尝试时间，或 running 但租约已过期（处理它的 Server
// 中途退出了）。多台 Server 同时领时 SKIP LOCKED 让每行只被一台领到。领到后改成 running、租约 10 分钟、尝试次数加 1，
// 提交后才开始建；返回的 Attempts 是这次的尝试序号，结束时按它核对租约还是自己的。已被中断 3 次的行标为创建失败，不再领。
func claimTenantProvision(ctx context.Context) (job entity.TenantProvision, ok bool, err error) {
	err = g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequiresNew}, func(ctx context.Context, tx gdb.TX) error {
		for {
			var row entity.TenantProvision
			if err := pgmodel.PublicTX(ctx, tx, dao.TenantProvision).Fields(tenantProvisionClaimFields).
				Where("(state = ? AND next_attempt_at <= NOW()) OR (state = ? AND lease_until <= NOW())",
					tenantProvisionPending, tenantProvisionRunning).
				Order("next_attempt_at,created_at,tenant_id").Limit(1).LockUpdateSkipLocked().
				Scan(&row); err != nil && !pgmodel.IsNoRows(err) {
				return err
			}
			if row.TenantId == "" {
				return nil
			}
			if row.State == tenantProvisionRunning && row.Attempts >= tenantProvisionMaxAttempts {
				g.Log().Errorf(ctx, "后台建租户多次中断，标为创建失败 tenant=%s attempts=%d", row.TenantId, row.Attempts)
				if err := finishTenantProvisionTx(tx, row, tenantProvisionFailed, i18n.M("tenant.provision_interrupted"), 0); err != nil {
					return err
				}
				continue
			}
			result, err := tx.Exec(`UPDATE public.tenant_provision
				SET state = ?, attempts = attempts + 1, lease_until = NOW() + ? * INTERVAL '1 second', updated_at = NOW()
				WHERE tenant_id = ? AND state = ? AND attempts = ?`,
				tenantProvisionRunning, int(tenantProvisionLease/time.Second), row.TenantId, row.State, row.Attempts)
			if err = pgmodel.RequireOne(result, err); err != nil {
				return err
			}
			row.State, row.Attempts = tenantProvisionRunning, row.Attempts+1
			job, ok = row, true
			return nil
		}
	})
	return job, ok && err == nil, err
}

// runTenantProvision 建好领到的租户；失败时按原因决定排队重试还是标为创建失败。
func (s *TenantService) runTenantProvision(ctx context.Context, job entity.TenantProvision) error {
	// 写进租户数据的创建人是提交新增的平台用户，和在请求里建时一样。
	buildCtx := bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: job.CreatedBy})
	err := s.provisionTenant(buildCtx, job)
	switch {
	case err == nil:
		g.Log().Infof(ctx, "后台建租户完成 tenant=%s attempt=%d", job.TenantId, job.Attempts)
		return nil
	case errors.Is(err, errTenantProvisionLeaseLost):
		g.Log().Warningf(ctx, "后台建租户的租约已被接手，放弃这次处理 tenant=%s attempt=%d", job.TenantId, job.Attempts)
		return nil
	case ctx.Err() != nil:
		// 进程正在退出：这一行留在 running，租约过期后由别的 Server 重新领取。
		return err
	}
	if recordErr := recordTenantProvisionFailure(ctx, job, err); recordErr != nil {
		return errors.Join(err, recordErr)
	}
	return err
}

// provisionTenant 在一个事务里建好租户：重新开通时先删掉已清除的旧租户行；租户行（含新增时填的配额覆盖值）、每张租户业务表的分区、默认运行环境、管理员、员工、角色菜单，并删掉
// 排队的这一行。事务开头锁住这一行并核对租约还是自己的（尝试次数对得上），别的处理者接手后不会重复建。
func (s *TenantService) provisionTenant(ctx context.Context, job entity.TenantProvision) error {
	owned := do.TenantProvision{TenantId: job.TenantId, State: tenantProvisionRunning, Attempts: job.Attempts}
	return g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequiresNew}, func(ctx context.Context, tx gdb.TX) error {
		locked, err := pgmodel.PublicTX(ctx, tx, dao.TenantProvision).Fields(dao.TenantProvision.Columns().TenantId).
			Where(owned).LockUpdate().Value()
		if err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if locked.IsEmpty() {
			return errTenantProvisionLeaseLost
		}
		// 挂分区要和别的 Server 排队，可能等一会儿：先排队，轮到以后再锁套餐、读套餐和平台的菜单。
		if err = tenancy.LockTenantPartitionsTx(ctx, tx); err != nil {
			return err
		}
		if err = ensureTenantPackageAssignable(ctx, job.PackageId, true); err != nil {
			return err
		}
		packageMenuIds, err := s.getPackageMenuIds(ctx, job.PackageId)
		if err != nil {
			return err
		}
		defaultMenus, err := s.getDefaultMenuSeedRows(ctx)
		if err != nil {
			return err
		}
		if job.Reprovision {
			if err = removePurgedTenantTx(ctx, tx, job.TenantId); err != nil {
				return err
			}
		}
		if err = insertProvisionedTenantTx(ctx, tx, job); err != nil {
			return err
		}
		if err = applyProvisionedQuotasTx(ctx, tx, job); err != nil {
			return err
		}
		// 先给新租户建好每张租户业务表的分区，下面写入的租户数据都落在这些分区里。
		if err = tenancy.EnsureTenantPartitionsTx(ctx, tx, job.TenantId); err != nil {
			return err
		}
		if err = tenancy.SetTenantScopeTx(ctx, tx, job.TenantId); err != nil {
			return err
		}
		if err = s.initTenantAgentRuntime(ctx, tx, job.TenantId, job.CreatedBy); err != nil {
			return err
		}
		if err = insertTenantAdminTx(ctx, tx, job); err != nil {
			return err
		}
		if err = systemorg.CreateLocalEmployeeTx(ctx, tx, job.TenantId, job.AdminUserId); err != nil {
			return err
		}
		if err = s.initTenantAccess(ctx, tx, job.TenantId, packageMenuIds, defaultMenus, job.AdminUserId, job.CreatedBy); err != nil {
			return err
		}
		return pgmodel.RequireOne(pgmodel.PublicTX(ctx, tx, dao.TenantProvision).Where(owned).Delete())
	})
}

// removePurgedTenantTx 重新开通时删掉旧租户行：数据已清除的租户只剩这一行（分区、平台表里的行都已删掉），核对它确实还是
// 已清除的再物理删除，之后按新增插入，全部从零建，不带任何旧数据。以前的备份留着，只能下载，不能恢复到新租户上。
func removePurgedTenantTx(ctx context.Context, tx gdb.TX, tenantId string) error {
	result, err := pgmodel.PublicTX(ctx, tx, dao.Tenant).Unscoped().
		Where(do.Tenant{Id: tenantId, ArchiveStatus: tenantArchivePurged}).WhereNotNull(dao.Tenant.Columns().DeletedAt).Delete()
	if err != nil {
		return err
	}
	return pgmodel.RequireSingleRow(result, "tenant.reprovision_not_purged")
}

// insertProvisionedTenantTx 写入租户行。排队时已查过租户号和域名，排队之后别的路径先用掉了才会撞上唯一约束。
// 新增的租户号是系统生成的，撞上了提示联系研发；重新开通的是管理员选的原租户号，报「已被占用」。
func insertProvisionedTenantTx(ctx context.Context, tx gdb.TX, job entity.TenantProvision) error {
	_, err := pgmodel.PublicTX(ctx, tx, dao.Tenant).Data(do.Tenant{
		Id: job.TenantId, Name: job.Name, PackageId: job.PackageId, ContactName: job.ContactName,
		ContactPhone: job.ContactPhone, ContactEmail: job.ContactEmail, Domain: job.Domain,
		ExpireAt: job.ExpireAt, GraceDays: job.GraceDays, Status: job.Status,
		Remark: job.Remark, CreatedBy: job.CreatedBy,
	}).Insert()
	if isTenantIdConflict(err) && job.Reprovision {
		return inputerror.Invalid("tenant.id_taken")
	}
	if isTenantIdConflict(err) {
		g.Log().Errorf(ctx, "后台建租户时系统生成的租户号已被别的租户占用 tenant=%s", job.TenantId)
		return inputerror.Invalid(tenantIdGenerationFailed)
	}
	if tenantvalidation.IsDomainConflict(err) {
		return inputerror.Invalid("tenant.domain_taken")
	}
	return err
}

// applyProvisionedQuotasTx 把新增时填的配额覆盖值写进刚插入的租户行，写法同配额接口（QuotaUpdate）：逐项校验，按配额项写
// 对应的 quota_* 列。没填的项列保持为空，用套餐的值或默认倍率。
func applyProvisionedQuotasTx(ctx context.Context, tx gdb.TX, job entity.TenantProvision) error {
	if job.QuotaOverrides == nil {
		return nil
	}
	var overrides map[string]int64
	if err := job.QuotaOverrides.Scan(&overrides); err != nil {
		return err
	}
	for key, value := range overrides {
		if err := tenantruntime.ValidateQuotaValue(key, value); err != nil {
			return err
		}
		data, err := tenantruntime.QuotaOverrideData(key, &value)
		if err != nil {
			return err
		}
		data.UpdatedBy = bizctx.UserID(ctx)
		if err = pgmodel.RequireOne(pgmodel.PublicTX(ctx, tx, dao.Tenant).Where(do.Tenant{Id: job.TenantId}).Data(data).Update()); err != nil {
			return err
		}
	}
	return nil
}

// insertTenantAdminTx 建租户管理员：用户编号和密码哈希是新增时生成的，重试也不变，新增时返回的初始密码一直有效。
func insertTenantAdminTx(ctx context.Context, tx gdb.TX, job entity.TenantProvision) error {
	_, err := dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{
		Id: job.AdminUserId, TenantId: job.TenantId, Username: "admin", Password: job.AdminPasswordHash,
		RealName: job.ContactName, Status: consts.StatusEnabled, MustChangePassword: job.AdminMustChangePassword,
		CreatedBy: job.CreatedBy,
	}).Insert()
	if err != nil {
		return gerror.Wrap(err, "创建租户管理员失败")
	}
	return nil
}

// recordTenantProvisionFailure 记下一次失败：确定性的失败和第 3 次失败标为创建失败，其余回到排队，按 10 秒、30 秒
// 推后再试。失败原因存编码和参数，列表按查看人的语言显示。只改自己领到的那一次，租约已被别人接手时不动。
func recordTenantProvisionFailure(ctx context.Context, job entity.TenantProvision, cause error) error {
	message := safelog.PublicMessage(cause, tenantProvisionErrorLimit)
	state, delay := tenantProvisionRetryPlan(job.Attempts, message.Key)
	g.Log().Warningf(ctx, "后台建租户失败 tenant=%s attempt=%d next=%s error=%s",
		job.TenantId, job.Attempts, state, safelog.DiagnosticError(cause))
	return g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequiresNew}, func(ctx context.Context, tx gdb.TX) error {
		return finishTenantProvisionTx(tx, job, state, message, delay)
	})
}

// tenantProvisionRetryPlan 返回第 attempt 次失败（原因编码 reason）之后的状态，回到排队时还返回等多久再试。
func tenantProvisionRetryPlan(attempt int, reason string) (string, time.Duration) {
	if tenantProvisionPermanentErrors[reason] || attempt >= tenantProvisionMaxAttempts {
		return tenantProvisionFailed, 0
	}
	index := min(max(attempt-1, 0), len(tenantProvisionBackoff)-1)
	return tenantProvisionPending, tenantProvisionBackoff[index]
}

// finishTenantProvisionTx 结束一次处理：改成 state（排队或创建失败），清掉租约，记下失败原因，delay 之后才能再领。
func finishTenantProvisionTx(tx gdb.TX, row entity.TenantProvision, state string, reason i18n.Message, delay time.Duration) error {
	result, err := tx.Exec(`UPDATE public.tenant_provision
		SET state = ?, lease_until = NULL, next_attempt_at = NOW() + ? * INTERVAL '1 second',
		    error = ?, text_params = ?, updated_at = NOW()
		WHERE tenant_id = ? AND state = ? AND attempts = ?`,
		state, int(delay/time.Second), reason.Key, i18n.ParamsJSON(reason.Params).MustToJsonString(),
		row.TenantId, row.State, row.Attempts)
	return pgmodel.RequireOne(result, err)
}
