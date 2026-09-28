package member

import (
	"context"
	"math"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	membermenu "vogo/internal/service/member/menuaccess"
	systemservice "vogo/internal/service/system"
	"vogo/internal/tenancy"
	"vogo/utility"
)

var memberPointsRequestID = regexp.MustCompile(`^[A-Za-z0-9_-]{16,64}$`)

// AdjustPoints commits the balance and its durable replay result together.
// The request key is tenant-wide, including requests targeting different members.
func (s *sMember) AdjustPoints(ctx context.Context, req *model.MemberPointsAdjustInput) (*model.MemberPointsAdjustOutput, error) {
	if req == nil || !memberPointsRequestID.MatchString(req.RequestID) || req.MemberId <= 0 || req.Points == 0 || strings.TrimSpace(req.Reason) == "" || utf8.RuneCountInString(req.Reason) > 255 {
		return nil, membermenu.MemberOperationInputError("请填写有效的积分调整参数和请求标识")
	}
	tenantID, actor := bizctx.TenantIDOrDefault(ctx), bizctx.UserID(ctx)
	var output model.MemberPointsAdjustOutput
	err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		permissions, err := systemservice.Role().CurrentFieldPermissions(ctx)
		if err != nil {
			return err
		}
		if err = systemservice.EnsureFieldWritable(permissions, "member:tenant-member", "points", true); err != nil {
			return err
		}
		// PostgreSQL transaction lock serializes this key before the member row lock.
		// The unique index remains the final invariant for every other writer.
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "member-points:"+tenantID+":"+req.RequestID); err != nil {
			return err
		}
		if err := systemservice.CheckCreatorDataScopeAccessTx(ctx, tx, "tenant_member", "m", req.MemberId); err != nil {
			return err
		}
		var previous entity.TenantMemberPointsLog
		err = dao.TenantMemberPointsLog.Ctx(ctx).TX(tx).Where(do.TenantMemberPointsLog{TenantId: tenantID, RequestId: req.RequestID}).Scan(&previous)
		if err != nil && !dbmodel.IsNoRows(err) {
			return err
		}
		if previous.Id != 0 {
			if previous.MemberId != req.MemberId || previous.Points != req.Points || previous.Reason != req.Reason || previous.CreatedBy != actor || previous.ChangeType != "adjust" {
				return membermenu.MemberOperationInputError("请求标识已用于其他积分调整，请核对原请求")
			}
			output = model.MemberPointsAdjustOutput{LogID: previous.Id, Balance: previous.Balance}
			return nil
		}
		current, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: tenantID, Id: req.MemberId}).Fields("points").LockUpdate().One()
		if err != nil {
			return err
		}
		if current.IsEmpty() {
			return membermenu.MemberOperationInputError("会员不存在")
		}
		balance := current["points"].Int64()
		if (req.Points < 0 && req.Points < -balance) || (req.Points > 0 && balance > math.MaxInt64-req.Points) {
			return membermenu.MemberOperationInputError("积分余额不足或超过允许范围")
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
			return membermenu.MemberOperationInputError("会员积分已变化，请重试")
		}
		output = model.MemberPointsAdjustOutput{LogID: utility.GenID(), Balance: balance + req.Points}
		_, err = dao.TenantMemberPointsLog.Ctx(ctx).TX(tx).Data(do.TenantMemberPointsLog{
			Id: output.LogID, TenantId: tenantID, MemberId: req.MemberId, ChangeType: "adjust", Points: req.Points, Balance: output.Balance, Reason: req.Reason, CreatedBy: actor, RequestId: req.RequestID,
		}).Insert()
		return err
	})
	if err != nil {
		return nil, err
	}
	return &output, nil
}
