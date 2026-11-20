package member

import (
	"context"
	"strings"
	"sync"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/inputerror"
	"vogo/internal/model/do"
	systemservice "vogo/internal/service/system"
	"vogo/internal/tenancy"
)

// maxConcurrentMemberImports 会员导入逐行做密码哈希，CPU 开销大，进程内同时最多运行的导入数。
const maxConcurrentMemberImports = 2

var memberImportSlots = make(chan struct{}, maxConcurrentMemberImports)

// acquireMemberImportSlot 占用一个导入名额；名额用完时直接提示稍后再试，不让请求排队占着连接。
func acquireMemberImportSlot() (func(), error) {
	select {
	case memberImportSlots <- struct{}{}:
		var once sync.Once
		return func() { once.Do(func() { <-memberImportSlots }) }, nil
	default:
		return nil, inputerror.Invalid("导入任务较多，请稍后再试")
	}
}

// existingImportMemberUsernames 返回导入文件里在租户内已存在的会员账号（按规范化后的账号，不区分大小写）。
// 这些行直接记失败，不再逐行导入、不做密码哈希。
func existingImportMemberUsernames(ctx context.Context, tenantId string, records []systemservice.CSVImportRow) (map[string]struct{}, error) {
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
		values, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: tenantId}).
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
