package member

import (
	memberapi "vogo/api/admin/member"
	"vogo/internal/model"
)

func MapOAuthItems(items []model.MemberAuthConfigItem) []memberapi.OAuthConfigItem {
	if items == nil {
		return nil
	}
	result := make([]memberapi.OAuthConfigItem, 0, len(items))
	for _, item := range items {
		result = append(result, memberapi.OAuthConfigItem{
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
