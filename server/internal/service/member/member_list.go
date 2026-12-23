package member

import (
	"context"
	"strconv"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/service/audituser"
	systemaccess "vogo/internal/service/system/access"
	systemcsvio "vogo/internal/service/system/csvio"
	systemsession "vogo/internal/service/system/session"
)

// List 获取租户会员列表。
func (s *MemberService) List(ctx context.Context, req *model.MemberListInput) (*model.MemberListOutput, error) {
	// 页面列表：总数先数到上限，真实总数由页面再请求一次（导出复用 listTx，不带这个标记）。
	ctx = pgmodel.WithCappedListTotal(ctx)
	tenantId := bizctx.TenantIDOrDefault(ctx)
	result, err := s.listSnapshot(ctx, req)
	if err != nil {
		return nil, err
	}
	attachmentIDs := make([]int64, 0, len(result.Items))
	for _, item := range result.Items {
		if item.AvatarAttachmentId > 0 {
			attachmentIDs = append(attachmentIDs, item.AvatarAttachmentId)
		}
	}
	signedURLs, signErr := s.attachmentSvc.SignURLsForTenant(ctx, tenantId, attachmentIDs)
	if signErr != nil {
		g.Log().Warningf(ctx, "批量生成会员头像访问地址失败 error=%s", safelog.DiagnosticError(signErr))
	}
	for index := range result.Items {
		if signed := signedURLs[result.Items[index].AvatarAttachmentId]; signed != nil {
			result.Items[index].AvatarUrl = signed.URL
		}
	}
	return result, nil
}

func (s *MemberService) listSnapshot(ctx context.Context, req *model.MemberListInput) (*model.MemberListOutput, error) {
	tenantId := bizctx.TenantIDOrDefault(ctx)
	var result *model.MemberListOutput
	err := tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		var err error
		result, err = s.listTx(ctx, tx, tenantId, req, memberListOptions{withTotal: true})
		return err
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// memberListOptions 是导出逐页读取时对会员列表查询的调整，页面列表用 withTotal: true。
type memberListOptions struct {
	// withTotal 为 false 时不数总数（Total 为 0）：导出逐页读到不满一页为止，用不着每页都把符合条件的会员重新数一遍。
	withTotal bool
	// after 非空时取排在这个会员后面的一页（游标的列和方向须与列表完全一致），忽略 req.Page：
	// 按页码跳过前面的行时，越往后的页要跳过的行越多，带筛选条件时翻到第几百页要几秒。
	after *memberListCursor
	// 已预检的导出总数只用于选择查询方式，查询本身仍按当前权限与筛选条件取数。
	expectedTotal *int
}

// memberListCursor 是导出读到的上一页最后一个会员的排序键。
type memberListCursor struct {
	username  string
	createdAt *gtime.Time
	id        int64
}

func (s *MemberService) listTx(ctx context.Context, tx gdb.TX, tenantId string, req *model.MemberListInput, opts memberListOptions) (*model.MemberListOutput, error) {
	dataScope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
	if err != nil {
		return nil, err
	}

	ctx, policyErr := systemaccess.PrepareExportReadContext(ctx, "member:tenant-member", req)
	if policyErr != nil {
		return nil, policyErr
	}
	fieldPermissions, err := systemaccess.CurrentFieldPermissions(ctx)
	if err != nil {
		return nil, err
	}
	filters, err := listfilter.Prepare(ctx, tx, tenantId, "member", req.Filters, func(field string) bool { return fieldPermissions.CanView("member:tenant-member", field) })
	if err != nil {
		return nil, err
	}
	baseModel := func() *gdb.Model {
		// 连表的等级、分组、创建人在 ON 里已经只匹配未删除的行。Unscoped 不让 GoFrame 再给这三张表在 WHERE 里补
		// 「deleted_at IS NULL」：那几条恒为真，却让数据库在只数总数时省不掉这几次连表（500 万会员时总数要多花 1.6 秒）；
		// 会员自己的「未删除」条件显式写上。
		model := dao.TenantMember.Ctx(ctx).TX(tx).Unscoped().
			As("m").
			LeftJoin("tenant_member_level l", "l.id = m.level_id AND l.tenant_id = m.tenant_id AND l.deleted_at IS NULL").
			LeftJoin("tenant_member_group member_group", "member_group.id = m.group_id AND member_group.tenant_id = m.tenant_id AND member_group.deleted_at IS NULL").
			LeftJoin("admin_user creator", "creator.id = m.created_by AND creator.tenant_id = m.tenant_id AND creator.deleted_at IS NULL").
			Where("m.tenant_id", tenantId).
			WhereNull("m.deleted_at")
		if req.Status >= 0 {
			model = model.Where("m.status", req.Status)
		}
		if req.LevelId > 0 {
			model = model.Where("m.level_id", req.LevelId)
		}
		if req.GroupId > 0 {
			model = model.Where("m.group_id", req.GroupId)
		}
		return systemaccess.ApplyDataScopeModelCondition(model, systemaccess.DataScopeColumns{
			Alias:        "creator",
			UserIdColumn: "id",
			DeptIdColumn: "dept_id",
		}, dataScope)
	}

	scoped := filters.Apply(baseModel())
	search, err := prepareMemberKeyword(ctx, tx, scoped, fieldPermissions, req.Keyword, opts.withTotal)
	if err != nil {
		return nil, err
	}
	buildModel := func() *gdb.Model { return search.apply(scoped.Clone()) }
	total, totalCapped := 0, false
	if opts.withTotal {
		if total, totalCapped, err = pgmodel.ListTotal(ctx, buildModel()); err != nil {
			return nil, err
		}
	}

	pageQuery := buildModel()
	if opts.after != nil {
		switch {
		case !listfilter.Active(ctx, "member"):
			pageQuery = pageQuery.Where("(m.created_at, m.id) < (?, ?)", opts.after.createdAt, opts.after.id)
		case listfilter.Descending(ctx, "member"):
			pageQuery = pageQuery.Where("(LOWER(m.username), m.id) < (LOWER(?), ?)", opts.after.username, opts.after.id)
		default:
			pageQuery = pageQuery.Where("(LOWER(m.username), m.id) > (LOWER(?), ?)", opts.after.username, opts.after.id)
		}
	}
	// 关键词命中稀疏时，沿用户名索引逐行检查可能要扫过百万条才能凑够一页。
	// 先用关键词索引找少量候选。探测多取一条，超出时完全不限制 ID，不能截掉排序范围。
	const candidateLimit = 1000
	// 页面列表由 LargePage 做这件事，这里只管不数总数的导出。
	small := !opts.withTotal && (opts.expectedTotal == nil || *opts.expectedTotal <= candidateLimit)
	usernameOrder := listfilter.Active(ctx, "member")
	if small && req.Keyword != "" && usernameOrder {
		ids, err := pageQuery.Clone().Fields("m.id").Limit(candidateLimit + 1).Array()
		if err != nil {
			return nil, err
		}
		if len(ids) == 0 {
			pageQuery = pageQuery.Where("1 = 0")
		} else if len(ids) <= candidateLimit {
			pageQuery = pageQuery.WhereIn("m.id", ids)
		}
	}
	order := listfilter.Order(ctx, "member", "m.", "m.created_at DESC, m.id DESC")
	switch {
	case opts.withTotal && search.combined && !usernameOrder && total >= pgmodel.ListTotalCap && req.Page*req.PageSize <= pgmodel.ListTotalCap:
		// 命中很多时，靠前的页多半在最近注册的会员里，先只查那一段；更靠后的页用 LargePage 从最近的位置数。
		ids := memberKeywordPageIDs(ctx, tx, scoped, pageQuery, order, req.Page, req.PageSize)
		pageQuery = pageQuery.WhereIn("m.id", ids).Order(order)
	case opts.withTotal:
		if pageQuery, err = pgmodel.LargePage(pageQuery, "m.id", order, pgmodel.ListPage{Page: req.Page, Size: req.PageSize, Total: total, TotalCapped: totalCapped}); err != nil {
			return nil, err
		}
	default:
		// 导出直接从上批游标向后取，不使用页码或偏移量。
		pageQuery = pageQuery.Order(order).Limit(req.PageSize)
	}
	var items []model.MemberItem
	if err := pageQuery.
		Fields(`m.id, m.user_id, m.username, m.phone, m.email, m.email_verified_at IS NOT NULL AS email_verified, m.nickname, m.real_name,
				COALESCE(m.avatar_attachment_id, 0) AS avatar_attachment_id, m.gender,
			        COALESCE(TO_CHAR(m.birthday, 'YYYY-MM-DD'), '') AS birthday,
			        COALESCE(m.level_id, 0) AS level_id, COALESCE(l.name, '') AS level_name,
		        COALESCE(m.group_id, 0) AS group_id, COALESCE(member_group.name, '') AS group_name,
		        m.mfa_enabled_at IS NOT NULL AS mfa_enabled, (m.local_login_enabled AND m.password <> '') AS has_local_password,
                 m.password_change_request_id <> 0 AS password_change_requested,
                 m.locked_until > now() AS is_locked, m.locked_until, m.valid_from, m.valid_until,
                 m.points, m.balance, m.status, m.register_at, m.register_ip, m.last_login_at, m.remark,
		        m.terms_version, m.privacy_version, m.legal_accepted_at,
		        m.created_by, m.updated_by, m.created_at, m.updated_at`).
		Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []model.MemberItem{}
	}
	for index := range items {
		if !fieldPermissions.CanView("member:tenant-member", "phone") {
			items[index].Phone = ""
		}
		if !fieldPermissions.CanView("member:tenant-member", "email") {
			items[index].Email = ""
			items[index].EmailVerified = false
		}
		if !fieldPermissions.CanView("member:tenant-member", "realName") {
			items[index].RealName = ""
		}
		if !fieldPermissions.CanView("member:tenant-member", "birthday") {
			items[index].Birthday = ""
		}
		if !fieldPermissions.CanView("member:tenant-member", "balance") {
			items[index].Balance = 0
		}
		if !fieldPermissions.CanView("member:tenant-member", "points") {
			items[index].Points = 0
		}
		if !fieldPermissions.CanView("member:tenant-member", "remark") {
			items[index].Remark = ""
		}
	}
	if err := audituser.FillTx(ctx, tx, tenantId, items, func(item *model.MemberItem) *model.AuditInfo {
		return &item.AuditInfo
	}); err != nil {
		return nil, err
	}
	searchable := []string{}
	for _, field := range []string{"phone", "email", "realName", "birthday", "balance", "points", "remark"} {
		if fieldPermissions.CanView("member:tenant-member", field) {
			searchable = append(searchable, field)
		}
	}
	return &model.MemberListOutput{Items: items, Total: total, TotalCapped: totalCapped, SearchableFields: searchable}, nil
}

func (s *MemberService) ExportCSV(ctx context.Context, input model.MemberCSVExportInput) (*systemcsvio.CSVDownload, int64, error) {
	return systemaccess.PrepareFieldCSVDownload(ctx, "member:tenant-member", func(writer *systemcsvio.CsvDownloadWriter) error {
		if err := writer.WriteHeader("member", systemaccess.ExportFieldColumns["member"]); err != nil {
			return err
		}
		// 逐页读到不满一页为止，下一页从上一页最后一个会员之后接着读（不按页码跳过前面的行），也不再每页都数一遍总数：
		// 最多 5 万行的导出要读 500 页，按页码跳行时越往后越慢，每页数总数要把符合条件的会员全数一遍。
		written := 0
		var after *memberListCursor
		for {
			result, err := s.exportCSVPage(ctx, input, 1, memberListOptions{after: after})
			if err != nil {
				return err
			}
			written += len(result.Items)
			if input.ExpectedTotal != nil && (written > *input.ExpectedTotal || len(result.Items) < memberCSVExportPageSize && written != *input.ExpectedTotal) {
				return inputerror.Invalid("export.data_scope_changed")
			}
			for _, item := range result.Items {
				if err := writer.Write([]string{
					item.UserId, item.Username, "", item.Phone, item.Email, item.Nickname, item.RealName,
					item.Birthday, writer.ValueName("gender", strconv.Itoa(item.Gender)),
					strconv.FormatInt(item.LevelId, 10), item.LevelName, strconv.FormatInt(item.Points, 10),
					writer.ValueName("enabled", strconv.Itoa(item.Status)), item.RegisterAt.String(), item.RegisterIp, item.Remark, item.CreatedAt.String(),
				}); err != nil {
					return err
				}
			}
			if err := writer.Flush(); err != nil {
				return err
			}
			if len(result.Items) < memberCSVExportPageSize {
				return systemsession.ValidateAdminCSVExportActor(
					ctx,
					bizctx.TenantIDOrDefault(ctx),
					input.ActorUserId,
					input.ActorSessionVersion,
				)
			}
			last := result.Items[len(result.Items)-1]
			after = &memberListCursor{createdAt: last.CreatedAt, id: last.Id, username: last.Username}
		}
	})
}

// memberCSVExportPageSize 是导出会员时每页读的行数。
const memberCSVExportPageSize = 100

// ExportCSVPage 读导出的一页会员，带符合条件的会员总数（导出任务按它判断是否超过行数上限）。
func (s *MemberService) ExportCSVPage(ctx context.Context, input model.MemberCSVExportInput, page int) (*model.MemberListOutput, error) {
	return s.exportCSVPage(ctx, input, page, memberListOptions{withTotal: true})
}

func (s *MemberService) exportCSVPage(ctx context.Context, input model.MemberCSVExportInput, page int, opts memberListOptions) (*model.MemberListOutput, error) {
	opts.expectedTotal = input.ExpectedTotal
	tenantId := bizctx.TenantIDOrDefault(ctx)
	var result *model.MemberListOutput
	err := tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := systemsession.ValidateAdminCSVExportActorTx(ctx, tx, tenantId, input.ActorUserId, input.ActorSessionVersion); err != nil {
			return err
		}
		var err error
		result, err = s.listTx(ctx, tx, tenantId, &model.MemberListInput{
			Filters: input.Filters,
			Page:    page, PageSize: memberCSVExportPageSize, Keyword: input.Keyword, Status: input.Status, LevelId: input.LevelId, GroupId: input.GroupId,
		}, opts)
		if err != nil {
			return err
		}
		return systemsession.ValidateAdminCSVExportActorTx(ctx, tx, tenantId, input.ActorUserId, input.ActorSessionVersion)
	})
	return result, err
}
