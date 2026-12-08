package member

import (
	"context"
	"errors"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	systemcsvio "vogo/internal/service/system/csvio"
	"vogo/utility/tenantslots"
)

const (
	// maxConcurrentMemberImports 会员导入逐行做密码哈希，CPU 开销大，进程内同时最多运行的导入数。
	maxConcurrentMemberImports = 2
	// maxTenantMemberImports 每个租户同时最多运行的会员导入数，一个租户占不满全站名额。
	maxTenantMemberImports = 1
)

var memberImportSlots = tenantslots.New(maxConcurrentMemberImports, maxTenantMemberImports)

// acquireMemberImportSlot 为租户占用一个导入名额；本租户或全站名额用完时直接提示，不让请求排队占着连接。
func acquireMemberImportSlot(tenantId string) (func(), error) {
	release, err := memberImportSlots.Acquire(tenantId, "")
	switch {
	case errors.Is(err, tenantslots.ErrTenantBusy):
		return nil, inputerror.Invalid("member.import_tenant_busy")
	case errors.Is(err, tenantslots.ErrGlobalBusy):
		return nil, inputerror.Invalid("member.import_global_busy")
	case err != nil:
		return nil, err
	}
	return release, nil
}

// existingImportMemberUsernames 返回导入文件里在租户内已存在的会员账号（按规范化后的账号，不区分大小写）。
// 这些行直接记失败，不再逐行导入、不做密码哈希。
func existingImportMemberUsernames(ctx context.Context, tenantId string, records []systemcsvio.CSVImportRow) (map[string]struct{}, error) {
	usernames := make([]string, 0, len(records))
	for _, row := range records {
		if username := normalizeMemberIdentity(row.Values["username"]); username != "" {
			usernames = append(usernames, username)
		}
	}
	existing := map[string]struct{}{}
	if len(usernames) == 0 {
		return existing, nil
	}
	err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		// 账号名唯一索引包含已删除的会员：删除的会员保留期内可以恢复，账号名仍被占用。
		values, err := dao.TenantMember.Ctx(ctx).TX(tx).Unscoped().Where(do.TenantMember{TenantId: tenantId}).
			Where("LOWER(username) IN(?)", usernames).Fields("username").Array()
		if err != nil {
			return err
		}
		for _, value := range values {
			existing[strings.ToLower(value.String())] = struct{}{}
		}
		return nil
	})
	return existing, err
}
