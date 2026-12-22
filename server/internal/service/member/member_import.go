package member

import (
	"context"
	"errors"
	"io"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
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
	err := tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		// 账号名唯一索引包含删除不满 30 天的会员：冷静期内可以恢复，账号名仍被占用；满 30 天释放后不再占用。
		values, err := dao.TenantMember.Ctx(ctx).TX(tx).Unscoped().Where(do.TenantMember{TenantId: tenantId}).WhereNull("released_at").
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

// ImportCSV 逐行新建会员。进程内和每个租户同时运行的导入数有上限；账号已存在的行在写库前直接记失败，不做密码哈希。
func (s *MemberService) ImportCSV(ctx context.Context, reader io.Reader) (model.CSVImportResult, error) {
	release, err := acquireMemberImportSlot(bizctx.TenantIDOrDefault(ctx))
	if err != nil {
		return model.CSVImportResult{}, err
	}
	defer release()
	records, err := systemcsvio.DecodeCSVImport(reader, systemcsvio.NewImportColumns("member", systemaccess.ExportFieldColumns["member"]), []string{"username", "password"}, 2000)
	if err != nil {
		return model.CSVImportResult{}, systemcsvio.CsvImportClientError(err)
	}
	existing, err := existingImportMemberUsernames(ctx, bizctx.TenantIDOrDefault(ctx), records)
	if err != nil {
		return model.CSVImportResult{}, err
	}
	result := model.CSVImportResult{Errors: []string{}}
	seenUsernames := make(map[string]struct{}, len(records))
	for _, row := range records {
		line, record := row.Line, row.Values
		username := strings.TrimSpace(record["username"])
		password := record["password"]
		if username == "" || password == "" {
			systemcsvio.AppendCSVImportFailure(ctx, &result, line, inputerror.Invalid("member.import_username_password_required"))
			continue
		}
		normalizedUsername := normalizeMemberIdentity(username)
		if _, exists := seenUsernames[normalizedUsername]; exists {
			systemcsvio.AppendCSVImportFailure(ctx, &result, line, inputerror.Invalid("member.import_username_duplicate"))
			continue
		}
		seenUsernames[normalizedUsername] = struct{}{}
		if _, taken := existing[normalizedUsername]; taken {
			systemcsvio.AppendCSVImportFailure(ctx, &result, line, inputerror.Invalid("member.import_username_exists"))
			continue
		}
		gender, genderErr := systemcsvio.ParseCSVInt(systemcsvio.ImportValueCode("gender", record["gender"]), 0)
		if genderErr == nil && (gender < 0 || gender > 2) {
			genderErr = inputerror.Invalid("member.import_gender_invalid")
		}
		levelId, levelErr := systemcsvio.ParseCSVInt64(record["level_id"], 0)
		status, statusErr := systemcsvio.ParseCSVStatus(systemcsvio.ImportValueCode("enabled", record["status"]), consts.StatusEnabled)
		if genderErr != nil || levelErr != nil || statusErr != nil {
			systemcsvio.AppendCSVImportFailure(ctx, &result, line, systemcsvio.FirstCSVImportError(genderErr, levelErr, statusErr))
			continue
		}

		err = s.Create(ctx, &model.MemberCreateInput{
			Username: username, Password: password, Phone: record["phone"], Email: record["email"],
			Nickname: record["nickname"], RealName: record["real_name"], Birthday: record["birthday"],
			Gender: gender, LevelId: levelId,
			Status: status, Remark: record["remark"],
		})
		if err != nil {
			systemcsvio.AppendCSVImportFailure(ctx, &result, line, systemcsvio.SafeCSVWriteError(ctx, err))
			continue
		}
		result.Imported++
	}
	return result, nil
}
