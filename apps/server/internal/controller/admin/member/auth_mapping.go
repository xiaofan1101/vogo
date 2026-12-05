package member

import (
	v1 "vogo/api/admin/member"
	"vogo/internal/model"
)

func mapOAuthHealth(out *model.MemberAuthHealth, err error) (*v1.OAuthHealthRes, error) {
	if err != nil || out == nil {
		return nil, err
	}
	res := &v1.OAuthHealthRes{
		OrphanCredentials: out.OrphanCredentials,
	}
	if out.FailedRevocations != nil {
		res.FailedRevocations = make([]v1.OAuthRevokeItem, 0, len(out.FailedRevocations))
		for _, item := range out.FailedRevocations {
			res.FailedRevocations = append(res.FailedRevocations, v1.OAuthRevokeItem{
				ID:        item.ID,
				Attempts:  item.Attempts,
				ErrorCode: item.ErrorCode,
				Error:     item.Error,
			})
		}
	}
	return res, nil
}
func mapOAuthItems(items []model.MemberAuthConfigItem) []v1.OAuthConfigItem {
	if items == nil {
		return nil
	}
	result := make([]v1.OAuthConfigItem, 0, len(items))
	for _, item := range items {
		result = append(result, v1.OAuthConfigItem{
			EventURL:          item.EventURL,
			PrimaryAppID:      item.PrimaryAppID,
			ID:                item.ID,
			Provider:          item.Provider,
			Name:              item.Name,
			Mode:              item.Mode,
			PlatformAppID:     item.PlatformAppID,
			ClientID:          item.ClientID,
			CallbackURL:       item.CallbackURL,
			TeamID:            item.TeamID,
			KeyID:             item.KeyID,
			SubjectType:       item.SubjectType,
			Status:            item.Status,
			Version:           item.Version,
			Configured:        item.Configured,
			AllowRegistration: item.AllowRegistration,
			Primary:           item.Primary,
			MigrationUntil:    item.MigrationUntil,
			Scenes:            item.Scenes,
		})
	}
	return result
}
