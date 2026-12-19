package member

import (
	"context"
	"strconv"

	v1 "vogo/api/admin/member"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	memberservice "vogo/internal/service/member"
	"vogo/utility/viewtime"
)

func (c *cMember) SetGroup(ctx context.Context, req *v1.TenantMemberSetGroupReq) (*v1.TenantMemberSetGroupRes, error) {
	return &v1.TenantMemberSetGroupRes{}, memberservice.Member().SetGroup(ctx, req.MemberIds, req.GroupId)
}

func (c *cMember) GroupList(ctx context.Context, req *v1.TenantMemberGroupListReq) (*v1.TenantMemberGroupListRes, error) {
	ctx, sortErr := listfilter.WithSort(ctx, "memberGroup", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	output, err := memberservice.Member().GroupList(ctx, &model.MemberGroupListInput{Filters: req.Filters, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize, Keyword: req.Keyword, Status: req.Status})
	if err != nil {
		return nil, err
	}
	items := make([]v1.TenantMemberGroupItem, 0, len(output.Items))
	for _, item := range output.Items {
		menuIds := make([]string, 0, len(item.MenuIds))
		for _, id := range item.MenuIds {
			menuIds = append(menuIds, strconv.FormatInt(id, 10))
		}
		items = append(items, v1.TenantMemberGroupItem{AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, Name: item.Name, Code: item.Code, Status: item.Status,
			Sort: item.Sort, Remark: item.Remark, MenuIds: menuIds})
	}
	return &v1.TenantMemberGroupListRes{Items: items, Total: output.Total}, nil
}

func (c *cMember) GroupSave(ctx context.Context, req *v1.TenantMemberGroupSaveReq) (*v1.TenantMemberGroupSaveRes, error) {
	id, err := memberservice.Member().GroupSave(ctx, &model.MemberGroupSaveInput{Id: req.Id, Name: req.Name, Code: req.Code, Status: req.Status,
		Sort: req.Sort, Remark: req.Remark, MenuIds: req.MenuIds})
	if err != nil {
		return nil, err
	}
	return &v1.TenantMemberGroupSaveRes{Id: id}, nil
}

func (c *cMember) GroupDelete(ctx context.Context, req *v1.TenantMemberGroupDeleteReq) (*v1.TenantMemberGroupDeleteRes, error) {
	return &v1.TenantMemberGroupDeleteRes{}, memberservice.Member().GroupDelete(ctx, req.Ids)
}

func (c *cMember) GroupStatus(ctx context.Context, req *v1.TenantMemberGroupStatusReq) (*v1.TenantMemberGroupStatusRes, error) {
	return &v1.TenantMemberGroupStatusRes{}, memberservice.Member().GroupStatus(ctx, req.Ids, req.Status)
}

func (c *cMember) MenuList(ctx context.Context, req *v1.TenantMemberMenuListReq) (*v1.TenantMemberMenuListRes, error) {
	output, err := memberservice.Member().MenuList(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]v1.TenantMemberMenuItem, 0, len(output))
	for _, item := range output {
		items = append(items, mapMemberMenu(item))
	}
	return &v1.TenantMemberMenuListRes{Items: items}, nil
}

func (c *cMember) MenuSave(ctx context.Context, req *v1.TenantMemberMenuSaveReq) (*v1.TenantMemberMenuSaveRes, error) {
	id, err := memberservice.Member().MenuSave(ctx, &model.MemberMenuSaveInput{Id: req.Id, Pid: req.Pid, Name: req.Name, Path: req.Path,
		Icon: req.Icon, MenuType: req.MenuType, External: req.External, Status: req.Status, Remark: req.Remark})
	if err != nil {
		return nil, err
	}
	return &v1.TenantMemberMenuSaveRes{Id: id}, nil
}

func (c *cMember) MenuDelete(ctx context.Context, req *v1.TenantMemberMenuDeleteReq) (*v1.TenantMemberMenuDeleteRes, error) {
	return &v1.TenantMemberMenuDeleteRes{}, memberservice.Member().MenuDelete(ctx, req.Ids)
}

func (c *cMember) MenuStatus(ctx context.Context, req *v1.TenantMemberMenuStatusReq) (*v1.TenantMemberMenuStatusRes, error) {
	return &v1.TenantMemberMenuStatusRes{}, memberservice.Member().MenuStatus(ctx, req.Ids, req.Status)
}

func (c *cMember) BalanceAdjust(ctx context.Context, req *v1.TenantMemberBalanceAdjustReq) (*v1.TenantMemberBalanceAdjustRes, error) {
	return &v1.TenantMemberBalanceAdjustRes{}, memberservice.Member().AdjustBalance(ctx, &model.MemberBalanceAdjustInput{MemberId: req.MemberId,
		Amount: req.Amount, BizNo: req.BizNo, Reason: req.Reason})
}

func (c *cMember) BalanceLogList(ctx context.Context, req *v1.TenantMemberBalanceLogListReq) (*v1.TenantMemberBalanceLogListRes, error) {
	ctx, sortErr := listfilter.WithSort(ctx, "memberBalanceLog", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	ctx = pgmodel.WithExactListTotal(ctx, req.ExactTotal)
	output, err := memberservice.Member().BalanceLogList(ctx, &model.MemberBalanceLogListInput{Filters: req.Filters, Username: req.Username, BizNo: req.BizNo, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize,
		MemberId: req.MemberId, ChangeType: req.ChangeType})
	if err != nil {
		return nil, err
	}
	items := make([]v1.TenantMemberBalanceLogItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.TenantMemberBalanceLogItem{Id: item.Id, MemberId: item.MemberId, Username: item.Username,
			ChangeType: item.ChangeType, Amount: item.Amount, BeforeBalance: item.BeforeBalance, AfterBalance: item.AfterBalance,
			BizNo: item.BizNo, Reason: item.Reason, CreatedBy: item.CreatedBy, CreatedAt: viewtime.Format(item.CreatedAt)})
	}
	return &v1.TenantMemberBalanceLogListRes{Items: items, Total: output.Total, TotalCapped: output.TotalCapped}, nil
}

func (c *cMember) CheckinList(ctx context.Context, req *v1.TenantMemberCheckinListReq) (*v1.TenantMemberCheckinListRes, error) {
	ctx, sortErr := listfilter.WithSort(ctx, "memberCheckin", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	ctx = pgmodel.WithExactListTotal(ctx, req.ExactTotal)
	output, err := memberservice.Member().CheckinList(ctx, &model.MemberCheckinListInput{Filters: req.Filters, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize,
		MemberId: req.MemberId, BeginDate: req.BeginDate, EndDate: req.EndDate})
	if err != nil {
		return nil, err
	}
	items := make([]v1.TenantMemberCheckinItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.TenantMemberCheckinItem{Id: item.Id, MemberId: item.MemberId, Username: item.Username,
			CheckinDate: item.CheckinDate, RewardPoints: item.RewardPoints, CreatedAt: viewtime.Format(item.CreatedAt)})
	}
	return &v1.TenantMemberCheckinListRes{Items: items, Total: output.Total, TotalCapped: output.TotalCapped}, nil
}

func (c *cMember) NoticeList(ctx context.Context, req *v1.TenantMemberNoticeListReq) (*v1.TenantMemberNoticeListRes, error) {
	ctx, sortErr := listfilter.WithSort(ctx, "memberNotice", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	output, err := memberservice.Member().NoticeList(ctx, &model.MemberNoticeListInput{Filters: req.Filters, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize,
		Keyword: req.Keyword, Status: req.Status, TargetType: req.TargetType})
	if err != nil {
		return nil, err
	}
	items := make([]v1.TenantMemberNoticeItem, 0, len(output.Items))
	for _, item := range output.Items {
		targetIds := make([]string, 0, len(item.TargetIds))
		for _, id := range item.TargetIds {
			targetIds = append(targetIds, strconv.FormatInt(id, 10))
		}
		items = append(items, v1.TenantMemberNoticeItem{AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, Title: item.Title, Content: item.Content, TargetType: item.TargetType,
			TargetIds: targetIds, Status: item.Status, PublishedAt: item.PublishedAt, Remark: item.Remark,
			RecipientCount: item.RecipientCount, ReadCount: item.ReadCount})
	}
	return &v1.TenantMemberNoticeListRes{Items: items, Total: output.Total}, nil
}

func (c *cMember) NoticeSave(ctx context.Context, req *v1.TenantMemberNoticeSaveReq) (*v1.TenantMemberNoticeSaveRes, error) {
	id, err := memberservice.Member().NoticeSave(ctx, &model.MemberNoticeSaveInput{Id: req.Id, Title: req.Title, Content: req.Content,
		TargetType: req.TargetType, TargetIds: req.TargetIds, Status: req.Status, Remark: req.Remark})
	if err != nil {
		return nil, err
	}
	return &v1.TenantMemberNoticeSaveRes{Id: id}, nil
}

func (c *cMember) NoticeDelete(ctx context.Context, req *v1.TenantMemberNoticeDeleteReq) (*v1.TenantMemberNoticeDeleteRes, error) {
	return &v1.TenantMemberNoticeDeleteRes{}, memberservice.Member().NoticeDelete(ctx, req.Ids)
}

func (c *cMember) NoticeStatus(ctx context.Context, req *v1.TenantMemberNoticeStatusReq) (*v1.TenantMemberNoticeStatusRes, error) {
	return &v1.TenantMemberNoticeStatusRes{}, memberservice.Member().NoticeStatus(ctx, req.Ids, req.Status)
}

func (c *cMember) NoticeRecipientList(ctx context.Context, req *v1.TenantMemberNoticeRecipientListReq) (*v1.TenantMemberNoticeRecipientListRes, error) {
	output, err := memberservice.Member().NoticeRecipientList(pgmodel.WithExactListTotal(ctx, req.ExactTotal), &model.MemberNoticeRecipientInput{Page: req.Page, PageSize: req.PageSize,
		NoticeId: req.NoticeId, IsRead: req.IsRead})
	if err != nil {
		return nil, err
	}
	items := make([]v1.TenantMemberNoticeRecipientItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.TenantMemberNoticeRecipientItem{MemberId: item.MemberId, Username: item.Username,
			IsRead: item.IsRead, ReadAt: viewtime.Format(item.ReadAt), CreatedAt: viewtime.Format(item.CreatedAt)})
	}
	return &v1.TenantMemberNoticeRecipientListRes{Items: items, TotalCapped: output.TotalCapped, Total: output.Total}, nil
}

func mapMemberMenu(item model.MemberMenuItem) v1.TenantMemberMenuItem {
	return v1.TenantMemberMenuItem{AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, Pid: item.Pid, Name: item.Name, Path: item.Path, Icon: item.Icon,
		MenuType: item.MenuType, External: item.External, Status: item.Status, Sort: item.Sort, Remark: item.Remark}
}

func (c *cMember) MenuSort(ctx context.Context, req *v1.TenantMemberMenuSortReq) (*v1.TenantMemberMenuSortRes, error) {
	err := memberservice.Member().MenuSort(ctx, req.Pid, req.OriginalIds, req.Ids)
	return &v1.TenantMemberMenuSortRes{}, err
}
