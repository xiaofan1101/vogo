package member

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/api/api/member/v1"
	"vogo/internal/consts"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/token"
	"vogo/internal/model"
	memberservice "vogo/internal/service/member"
	"vogo/utility/viewtime"
)

var Member = cMember{}

type cMember struct{}

func memberAuthInput(ctx context.Context) (context.Context, model.MemberPortalAuthenticatedInput, error) {
	r := ghttp.RequestFromCtx(ctx)
	if r == nil {
		return ctx, model.MemberPortalAuthenticatedInput{}, memberAuthError()
	}
	parts := strings.Fields(r.GetHeader("Authorization"))
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return ctx, model.MemberPortalAuthenticatedInput{}, memberAuthError()
	}
	claims, err := token.ParseMemberAccessToken(ctx, parts[1])
	if err != nil {
		return ctx, model.MemberPortalAuthenticatedInput{}, memberAuthError()
	}
	auth := model.MemberPortalAuthenticatedInput{TenantId: claims.TenantId, MemberId: claims.MemberId, Username: claims.Username,
		SessionId: claims.SessionId, SessionVersion: claims.SessionVersion}
	ctx, auth.MustChangePassword, auth.MfaSetupRequired, err = memberservice.Member().AccessRequirements(ctx, auth, r.URL.Path)
	return ctx, auth, err
}

func memberAuthError() error {
	return inputerror.New(consts.CodeNotLoggedIn, "auth.not_logged_in")
}

func (c *cMember) UpdateProfile(ctx context.Context, req *v1.UpdateProfileReq) (*v1.UpdateProfileRes, error) {
	ctx, auth, err := memberAuthInput(ctx)
	if err != nil {
		return nil, err
	}
	err = memberservice.Member().PortalUpdateProfile(ctx, &model.MemberPortalUpdateProfileInput{MemberPortalAuthenticatedInput: auth,
		Nickname: req.Nickname, RealName: req.RealName,
		AvatarAttachmentId: req.AvatarAttachmentId, Gender: req.Gender, Birthday: req.Birthday})
	return &v1.UpdateProfileRes{}, err
}

func (c *cMember) ChangePassword(ctx context.Context, req *v1.ChangePasswordReq) (*v1.ChangePasswordRes, error) {
	ctx, auth, err := memberAuthInput(ctx)
	if err != nil {
		return nil, err
	}
	err = memberservice.Member().PortalChangePassword(ctx, &model.MemberPortalChangePasswordInput{MemberPortalAuthenticatedInput: auth,
		OldPassword: req.OldPassword, NewPassword: req.NewPassword})
	return &v1.ChangePasswordRes{}, err
}

func (c *cMember) Checkin(ctx context.Context, req *v1.CheckinReq) (*v1.CheckinRes, error) {
	ctx, auth, err := memberAuthInput(ctx)
	if err != nil {
		return nil, err
	}
	output, err := memberservice.Member().PortalCheckin(ctx, auth)
	if err != nil {
		return nil, err
	}
	return &v1.CheckinRes{CheckedIn: output.CheckedIn, CheckinDate: output.CheckinDate, RewardPoints: output.RewardPoints, Points: output.Points}, nil
}

func (c *cMember) CheckinStatus(ctx context.Context, req *v1.CheckinStatusReq) (*v1.CheckinStatusRes, error) {
	ctx, auth, err := memberAuthInput(ctx)
	if err != nil {
		return nil, err
	}
	output, err := memberservice.Member().PortalCheckinStatus(ctx, auth)
	if err != nil {
		return nil, err
	}
	return &v1.CheckinStatusRes{CheckedIn: output.CheckedIn, CheckinDate: output.CheckinDate, RewardPoints: output.RewardPoints, Points: output.Points}, nil
}

func (c *cMember) PointsLogs(ctx context.Context, req *v1.PointsLogsReq) (*v1.PointsLogsRes, error) {
	ctx, auth, err := memberAuthInput(ctx)
	if err != nil {
		return nil, err
	}
	output, err := memberservice.Member().PortalPointsLogs(ctx, auth, req.Page, req.PageSize)
	if err != nil {
		return nil, err
	}
	items := make([]v1.PointsLogItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.PointsLogItem{Id: item.Id, ChangeType: item.ChangeType, Points: item.Points,
			Balance: item.Balance, Reason: item.Reason, CreatedAt: viewtime.Format(item.CreatedAt)})
	}
	return &v1.PointsLogsRes{Items: items, Total: output.Total}, nil
}

func (c *cMember) BalanceLogs(ctx context.Context, req *v1.BalanceLogsReq) (*v1.BalanceLogsRes, error) {
	ctx, auth, err := memberAuthInput(ctx)
	if err != nil {
		return nil, err
	}
	output, err := memberservice.Member().PortalBalanceLogs(ctx, auth, req.Page, req.PageSize)
	if err != nil {
		return nil, err
	}
	items := make([]v1.BalanceLogItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.BalanceLogItem{Id: item.Id, ChangeType: item.ChangeType, Amount: item.Amount,
			BeforeBalance: item.BeforeBalance, AfterBalance: item.AfterBalance, BizNo: item.BizNo, Reason: item.Reason, CreatedAt: viewtime.Format(item.CreatedAt)})
	}
	return &v1.BalanceLogsRes{Balance: output.Balance, Items: items, Total: output.Total}, nil
}

func (c *cMember) Notices(ctx context.Context, req *v1.NoticesReq) (*v1.NoticesRes, error) {
	ctx, auth, err := memberAuthInput(ctx)
	if err != nil {
		return nil, err
	}
	output, err := memberservice.Member().PortalNotices(ctx, auth, req.Page, req.PageSize)
	if err != nil {
		return nil, err
	}
	items := make([]v1.NoticeItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.NoticeItem{Id: item.Id, Title: item.Title, Content: item.Content, IsRead: item.IsRead,
			ReadAt: viewtime.Format(item.ReadAt), PublishedAt: viewtime.Format(item.PublishedAt)})
	}
	return &v1.NoticesRes{Items: items, Total: output.Total}, nil
}

func (c *cMember) NoticeRead(ctx context.Context, req *v1.NoticeReadReq) (*v1.NoticeReadRes, error) {
	ctx, auth, err := memberAuthInput(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.NoticeReadRes{}, memberservice.Member().PortalNoticeRead(ctx, auth, req.Ids)
}

func (c *cMember) Menus(ctx context.Context, req *v1.MenusReq) (*v1.MenusRes, error) {
	ctx, auth, err := memberAuthInput(ctx)
	if err != nil {
		return nil, err
	}
	output, err := memberservice.Member().PortalMenus(ctx, auth)
	if err != nil {
		return nil, err
	}
	items := make([]v1.MenuItem, 0, len(output))
	for _, item := range output {
		items = append(items, v1.MenuItem{Id: item.Id, Pid: item.Pid, Name: item.Name, Path: item.Path, Icon: item.Icon,
			MenuType: item.MenuType, External: item.External, Sort: item.Sort})
	}
	return &v1.MenusRes{Items: items}, nil
}
