package identitysource

import (
	identitysourcev1 "vogo/api/admin/system/identitysource/v1"
	adminsystemctrl "vogo/internal/controller/admin/system"
	"vogo/internal/model"
	"vogo/utility/viewtime"
)

func identityListResponse(items []model.IdentitySourceItem, total int) (*identitysourcev1.GetListRes, error) {
	res, err := adminsystemctrl.IdentityDTO[identitysourcev1.GetListRes](struct {
		Items []model.IdentitySourceItem
		Total int
	}{items, total})
	if err != nil {
		return nil, err
	}
	for i, item := range items {
		res.Items[i].LastSyncAt = viewtime.Format(item.LastSyncAt)
	}
	return res, nil
}

func identityDetailResponse(item model.IdentitySourceItem) (*identitysourcev1.GetOneRes, error) {
	res, err := adminsystemctrl.IdentityDTO[identitysourcev1.GetOneRes](item)
	if err != nil {
		return nil, err
	}
	res.LastSyncAt = viewtime.Format(item.LastSyncAt)
	return res, nil
}

func identityAccountsResponse(items []model.IdentityAccount, total int) (*identitysourcev1.AccountsRes, error) {
	res, err := adminsystemctrl.IdentityDTO[identitysourcev1.AccountsRes](struct {
		Items []model.IdentityAccount
		Total int
	}{items, total})
	if err != nil {
		return nil, err
	}
	for i, item := range items {
		res.Items[i].VerifiedAt = viewtime.Format(item.VerifiedAt)
		res.Items[i].ValidUntil = viewtime.Format(item.ValidUntil)
	}
	return res, nil
}

func identityRunsResponse(items []model.IdentitySyncRun, total int) (*identitysourcev1.RunsRes, error) {
	res, err := adminsystemctrl.IdentityDTO[identitysourcev1.RunsRes](struct {
		Items []model.IdentitySyncRun
		Total int
	}{items, total})
	if err != nil {
		return nil, err
	}
	for i, item := range items {
		res.Items[i].CreatedAt = viewtime.Format(item.CreatedAt)
		res.Items[i].FinishedAt = viewtime.Format(item.FinishedAt)
	}
	return res, nil
}

func identityQuery(q identitysourcev1.Query) model.IdentityQuery {
	return model.IdentityQuery{Page: q.Page, PageSize: q.PageSize, SourceId: q.SourceId, RunId: q.RunId, Status: q.Status, Keyword: q.Keyword}
}
