package audituser

import (
	"context"
	"sort"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
)

type userRow struct {
	Id       int64  `json:"id"`
	Username string `json:"username"`
	RealName string `json:"real_name"`
}

// Fill resolves creator and last-modifier names in one tenant-scoped batch query.
func Fill[T any](
	ctx context.Context,
	tenantId string,
	items []T,
	auditInfo func(item *T) *model.AuditInfo,
) error {
	return fill(dao.AdminUser.Ctx(ctx), tenantId, items, auditInfo)
}

// FillTx resolves audit users on the caller's transaction.
func FillTx[T any](
	ctx context.Context,
	tx gdb.TX,
	tenantId string,
	items []T,
	auditInfo func(item *T) *model.AuditInfo,
) error {
	return fill(dao.AdminUser.Ctx(ctx).TX(tx), tenantId, items, auditInfo)
}

func fill[T any](
	userModel *gdb.Model,
	tenantId string,
	items []T,
	auditInfo func(item *T) *model.AuditInfo,
) error {
	infos := make([]*model.AuditInfo, 0, len(items))
	for index := range items {
		if info := auditInfo(&items[index]); info != nil {
			infos = append(infos, info)
		}
	}
	actorIds := collectActorIds(infos)
	if len(actorIds) == 0 {
		return nil
	}

	var users []userRow
	if err := userModel.
		Unscoped().
		Fields("id, username, real_name").
		Where(do.AdminUser{TenantId: tenantId}).
		WhereIn("id", actorIds).
		Scan(&users); err != nil {
		return err
	}

	names := make(map[int64]string, len(users))
	for _, user := range users {
		names[user.Id] = displayName(user.Username, user.RealName)
	}
	for _, info := range infos {
		info.CreatedByName = names[info.CreatedBy]
		info.UpdatedByName = names[info.UpdatedBy]
	}
	return nil
}

func collectActorIds(items []*model.AuditInfo) []int64 {
	unique := make(map[int64]struct{}, len(items)*2)
	for _, item := range items {
		if item == nil {
			continue
		}
		if item.CreatedBy > 0 {
			unique[item.CreatedBy] = struct{}{}
		}
		if item.UpdatedBy > 0 {
			unique[item.UpdatedBy] = struct{}{}
		}
	}
	result := make([]int64, 0, len(unique))
	for id := range unique {
		result = append(result, id)
	}
	sort.Slice(result, func(i, j int) bool { return result[i] < result[j] })
	return result
}

func displayName(username, realName string) string {
	username = strings.TrimSpace(username)
	realName = strings.TrimSpace(realName)
	switch {
	case realName != "" && username != "":
		return realName + " (" + username + ")"
	case realName != "":
		return realName
	default:
		return username
	}
}
