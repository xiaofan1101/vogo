package member

import (
	"context"
	"math"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	membermenu "vogo/internal/service/member/menuaccess"
	systemaccess "vogo/internal/service/system/access"
	"vogo/utility/snowflake"
)

var memberPointsRequestID = regexp.MustCompile(`^[A-Za-z0-9_-]{16,64}$`)

// AdjustPoints commits the balance and its durable replay result together.
// The request key is tenant-wide, including requests targeting different members.
func (s *MemberService) AdjustPoints(ctx context.Context, req *model.MemberPointsAdjustInput) (*model.MemberPointsAdjustOutput, error) {
	if req == nil || !memberPointsRequestID.MatchString(req.RequestID) || req.MemberId <= 0 || req.Points == 0 || strings.TrimSpace(req.Reason) == "" || utf8.RuneCountInString(req.Reason) > 255 {
		return nil, membermenu.MemberOperationInputError("member.points_adjust_invalid")
	}
	tenantID, actor := bizctx.TenantIDOrDefault(ctx), bizctx.UserID(ctx)
	var output model.MemberPointsAdjustOutput
	err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		permissions, err := systemaccess.CurrentFieldPermissions(ctx)
		if err != nil {
			return err
		}
		if err = systemaccess.EnsureFieldWritable(permissions, "member:tenant-member", "points", true); err != nil {
			return err
		}
		// PostgreSQL transaction lock serializes this key before the member row lock.
		// The unique index remains the final invariant for every other writer.
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "member-points:"+tenantID+":"+req.RequestID); err != nil {
			return err
		}
		if err := checkMemberDataScopeTx(ctx, tx, req.MemberId); err != nil {
			return err
		}
		var previous entity.TenantMemberPointsLog
		err = dao.TenantMemberPointsLog.Ctx(ctx).TX(tx).Where(do.TenantMemberPointsLog{TenantId: tenantID, RequestId: req.RequestID}).Scan(&previous)
		if err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if previous.Id != 0 {
			if previous.MemberId != req.MemberId || previous.Points != req.Points || previous.Reason != req.Reason || previous.CreatedBy != actor || previous.ChangeType != memberPointsChangeAdjust {
				return membermenu.MemberOperationInputError("member.points_request_reused")
			}
			output = model.MemberPointsAdjustOutput{LogID: previous.Id, Balance: previous.Balance}
			return nil
		}
		current, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: tenantID, Id: req.MemberId}).Fields("points").LockUpdate().One()
		if err != nil {
			return err
		}
		if current.IsEmpty() {
			return membermenu.MemberOperationInputError("member.not_found")
		}
		balance := current["points"].Int64()
		if (req.Points < 0 && req.Points < -balance) || (req.Points > 0 && balance > math.MaxInt64-req.Points) {
			return membermenu.MemberOperationInputError("member.points_adjust_out_of_range")
		}
		result, err := tx.ExecContext(ctx, memberAdjustPointsUpdateSQL(), req.Points, actor, nowString(), req.MemberId, tenantID)
		if err != nil {
			return err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if affected != 1 {
			return membermenu.MemberOperationInputError("member.points_changed")
		}
		output = model.MemberPointsAdjustOutput{LogID: snowflake.GenID(), Balance: balance + req.Points}
		_, err = dao.TenantMemberPointsLog.Ctx(ctx).TX(tx).Data(do.TenantMemberPointsLog{
			Id: output.LogID, TenantId: tenantID, MemberId: req.MemberId, ChangeType: memberPointsChangeAdjust, Points: req.Points, Balance: output.Balance, Reason: req.Reason, CreatedBy: actor, RequestId: req.RequestID,
		}).Insert()
		return err
	})
	if err != nil {
		return nil, err
	}
	return &output, nil
}

func memberAdjustPointsUpdateSQL() string {
	return `UPDATE tenant_member
	   SET points = points + $1, updated_by = $2, updated_at = $3
	 WHERE id = $4
	   AND tenant_id = $5
	   AND deleted_at IS NULL
	   AND points + $1 >= 0`
}

func (s *MemberService) PointsLogList(ctx context.Context, req *model.MemberPointsLogListInput) (*model.MemberPointsLogListOutput, error) {
	// 页面列表：总数只数到上限，只能翻看前面这些。
	ctx = pgmodel.WithCappedListTotal(ctx)
	if err := pgmodel.CheckListPage(ctx, req.Page, req.PageSize); err != nil {
		return nil, err
	}
	createdRange, err := listfilter.ParseListCreatedRange(req.CreatedFrom, req.CreatedTo)
	if err != nil {
		return nil, err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	filters, err := listfilter.Prepare(ctx, nil, bizctx.TenantIDOrDefault(ctx), "memberPointsLog", req.Filters, nil)
	if err != nil {
		return nil, err
	}
	dataScope, err := systemaccess.CurrentDataScope(ctx)
	if err != nil {
		return nil, err
	}
	baseModel := func() *gdb.Model {
		model := memberChildListModel(dao.TenantMemberPointsLog.Ctx(ctx), "l", tenantId)
		model = applyMemberRowScope(ctx, model, tenantId, "l.member_id", dataScope)
		if req.MemberId > 0 {
			model = model.Where("l.member_id", req.MemberId)
		}
		model = createdRange.Apply(model, "l.created_at")
		if req.Username != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "m.username ILIKE ?"), pgmodel.LikeContains(strings.TrimSpace(req.Username)))
		}
		if req.ChangeType != "" {
			model = model.Where("l.change_type", strings.TrimSpace(req.ChangeType))
		}
		return applyMemberPointsReasonKeyword(ctx, model, req.Reason)
	}
	buildModel := func() *gdb.Model { return filters.Apply(baseModel()) }
	total, totalCapped, err := pgmodel.ListTotal(ctx, buildModel())
	if err != nil {
		return nil, err
	}
	order := listfilter.Order(ctx, "memberPointsLog", "l.", "l.created_at DESC, l.id DESC")
	ids, err := memberChildPageIDs(buildModel(), "l", order, req.Page, req.PageSize)
	if err != nil {
		return nil, err
	}
	var items []model.MemberPointsLogItem
	if len(ids) > 0 {
		if err := memberChildPageModel(dao.TenantMemberPointsLog.Ctx(ctx), "l", tenantId, ids).
			Fields("l.id, l.member_id, COALESCE(m.username, '') AS username, l.change_type, l.points, l.balance, l.reason, l.created_at").
			Order(order).
			Scan(&items); err != nil {
			return nil, err
		}
	}
	return &model.MemberPointsLogListOutput{Items: localizeMemberPointsLogItems(ctx, items), Total: total, TotalCapped: totalCapped}, nil
}
