package user

import (
	"context"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	systemcsvio "vogo/internal/service/system/csvio"
	systemorg "vogo/internal/service/system/org"
	"vogo/utility/tenantslots"
)

// maxDeptDepth 防止异常的部门父子环导致无限回溯。
const maxDeptDepth = 64

const (
	// maxConcurrentUserImports 导入逐行做密码哈希，CPU 开销大，进程内同时最多运行的导入数。
	maxConcurrentUserImports = 2
	// maxTenantUserImports 每个租户同时最多运行的导入数，一个租户占不满全站名额。
	maxTenantUserImports = 1
)

var userImportSlots = tenantslots.New(maxConcurrentUserImports, maxTenantUserImports)

// acquireUserImportSlot 为租户占用一个导入名额；本租户或全站名额用完时直接提示，不让请求排队占着连接。
func acquireUserImportSlot(tenantId string) (func(), error) {
	release, err := userImportSlots.Acquire(tenantId, "")
	switch {
	case errors.Is(err, tenantslots.ErrTenantBusy):
		return nil, inputerror.Invalid("user.import_tenant_busy")
	case errors.Is(err, tenantslots.ErrGlobalBusy):
		return nil, inputerror.Invalid("user.import_global_busy")
	case err != nil:
		return nil, err
	}
	return release, nil
}

// existingImportUsernames 返回导入文件里在租户内已存在的用户名。这些行直接记失败，不再逐行导入、不做密码哈希。
func existingImportUsernames(ctx context.Context, tenantId string, records []systemcsvio.CSVImportRow) (map[string]struct{}, error) {
	usernames := make([]string, 0, len(records))
	for _, row := range records {
		if username := strings.TrimSpace(row.Values["username"]); username != "" {
			usernames = append(usernames, username)
		}
	}
	existing := map[string]struct{}{}
	if len(usernames) == 0 {
		return existing, nil
	}
	err := tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		values, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenantId}).WhereIn("username", usernames).Fields("username").Array()
		if err != nil {
			return err
		}
		for _, value := range values {
			existing[value.String()] = struct{}{}
		}
		return nil
	})
	return existing, err
}

// userImportLookup 把导入文件中的部门名称路径、角色编码和岗位编码解析为 ID。
type userImportLookup struct {
	deptByPath map[string]int64
	// ambiguousPaths 是被同级同名部门共用的路径，按路径无法确定是哪个部门。
	ambiguousPaths map[string]struct{}
	deptByName     map[string][]int64
	// pathByID 是每个部门的名称路径，导出时用；同级同名的部门共用同一个路径。
	pathByID   map[int64]string
	roleByCode map[string]int64
	postByCode map[string]int64
}

type userImportDept struct {
	Id   int64  `json:"id"`
	Pid  int64  `json:"pid"`
	Name string `json:"name"`
}

func newUserImportLookup() *userImportLookup {
	return &userImportLookup{
		deptByPath: map[string]int64{}, ambiguousPaths: map[string]struct{}{}, deptByName: map[string][]int64{},
		pathByID: map[int64]string{}, roleByCode: map[string]int64{}, postByCode: map[string]int64{},
	}
}

// addDepts 按部门树算出每个部门的名称路径。内置部门的名称存内置数据编码：导出用 lang 语言的译文，
// 导入时中英文的写法都认（同一部门的几种写法不算同名冲突）。
func (l *userImportLookup) addDepts(depts []userImportDept, lang i18n.Lang) {
	byID := make(map[int64]int, len(depts))
	for index, dept := range depts {
		byID[dept.Id] = index
	}
	languages := append([]i18n.Lang{lang}, i18n.Languages...)
	for _, dept := range depts {
		seen := map[string]bool{}
		for _, language := range languages {
			names := []string{i18n.SeedText(language, dept.Name)}
			for parent, depth := dept.Pid, 0; parent > 0 && depth < maxDeptDepth; depth++ {
				index, ok := byID[parent]
				if !ok {
					break
				}
				names = append([]string{i18n.SeedText(language, depts[index].Name)}, names...)
				parent = depts[index].Pid
			}
			path := strings.Join(names, "/")
			if _, exported := l.pathByID[dept.Id]; !exported {
				l.pathByID[dept.Id] = path
			}
			if seen[path] {
				continue
			}
			seen[path] = true
			if existing, exists := l.deptByPath[path]; exists && existing != dept.Id {
				l.ambiguousPaths[path] = struct{}{}
			}
			l.deptByPath[path] = dept.Id
			name := names[len(names)-1]
			if !slices.Contains(l.deptByName[name], dept.Id) {
				l.deptByName[name] = append(l.deptByName[name], dept.Id)
			}
		}
	}
}

// loadUserImportLookup 部门只取操作人在部门树里看得到的（与部门列表同一规则），名称路径从可见的根算起：
// 范围外的部门与不存在的部门同样解析不到，导入报错不会透露范围外的部门是否存在。
func loadUserImportLookup(ctx context.Context, tenantId string) (*userImportLookup, error) {
	lookup := newUserImportLookup()
	err := tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		scope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
		if err != nil {
			return err
		}
		query := dao.AdminDept.Ctx(ctx).TX(tx).Fields("id,pid,name").Where(do.AdminDept{TenantId: tenantId})
		if scope.Scope != systemaccess.DataScopeAll {
			visible := systemorg.ScopedVisibleDeptIds(scope)
			if len(visible) == 0 {
				query = query.Where("1 = 0")
			} else {
				query = query.WhereIn("id", visible)
			}
		}
		var depts []userImportDept
		if err := query.Scan(&depts); err != nil {
			return err
		}
		lookup.addDepts(depts, i18n.FromContext(ctx))
		var codes []struct {
			Id   int64  `json:"id"`
			Code string `json:"code"`
		}
		if err := dao.AdminRole.Ctx(ctx).TX(tx).Fields("id,code").Where(do.AdminRole{TenantId: tenantId}).Scan(&codes); err != nil {
			return err
		}
		for _, role := range codes {
			lookup.roleByCode[role.Code] = role.Id
		}
		codes = nil
		if err := dao.AdminPost.Ctx(ctx).TX(tx).Fields("id,code").Where(do.AdminPost{TenantId: tenantId}).Scan(&codes); err != nil {
			return err
		}
		for _, post := range codes {
			lookup.postByCode[post.Code] = post.Id
		}
		return nil
	})
	return lookup, err
}

// userExportNames 把部门、岗位、角色编号换成导入模板使用的部门名称路径和编码。
type userExportNames struct {
	deptPath map[int64]string
	roleCode map[int64]string
	postCode map[int64]string
}

func loadUserExportNames(ctx context.Context, tenantId string) (*userExportNames, error) {
	lookup, err := loadUserImportLookup(ctx, tenantId)
	if err != nil {
		return nil, err
	}
	names := &userExportNames{deptPath: lookup.pathByID, roleCode: map[int64]string{}, postCode: map[int64]string{}}
	for code, id := range lookup.roleByCode {
		names.roleCode[id] = code
	}
	for code, id := range lookup.postByCode {
		names.postCode[id] = code
	}
	return names, nil
}

func (n *userExportNames) codes(byId map[int64]string, ids []int64) string {
	codes := make([]string, 0, len(ids))
	for _, id := range ids {
		if code := byId[id]; code != "" {
			codes = append(codes, code)
		}
	}
	return strings.Join(codes, ",")
}

// dept 解析部门：优先按完整名称路径（如「总部/研发」）匹配，名称唯一时也可只填名称。只在操作人看得到的部门里解析。
func (l *userImportLookup) dept(value string) (int64, error) {
	value = strings.Trim(strings.TrimSpace(value), "/")
	if value == "" {
		return 0, nil
	}
	if _, ambiguous := l.ambiguousPaths[value]; ambiguous {
		return 0, inputerror.Invalid("user.import_dept_path_ambiguous", i18n.Params{"path": value})
	}
	if id, ok := l.deptByPath[value]; ok {
		return id, nil
	}
	if !strings.Contains(value, "/") {
		switch ids := l.deptByName[value]; len(ids) {
		case 1:
			return ids[0], nil
		case 0:
		default:
			return 0, inputerror.Invalid("user.import_dept_name_ambiguous", i18n.Params{"name": value})
		}
	}
	return 0, inputerror.Invalid("user.import_dept_not_found", i18n.Params{"name": value})
}

// validateUserImportProfile 与用户编辑表单使用相同的格式和长度规则，长度与数据库字段一致。
func validateUserImportProfile(ctx context.Context, username, realName, email, phone string) error {
	profile := struct {
		Username string `v:"max-length:64#auth.username_too_long"`
		RealName string `v:"max-length:64#user.real_name_too_long"`
		Email    string `v:"email|max-length:128#common.email_invalid|user.email_too_long"`
		Phone    string `v:"regex:^[0-9+() -]*$|max-length:20#common.phone_invalid|user.phone_too_long"`
	}{Username: username, RealName: realName, Email: email, Phone: phone}
	// 校验标签里写的是提示编码，转成按编码翻译的报错；导入报告按请求语言显示（见 AppendCSVImportFailure）。
	if err := g.Validator().Data(profile).Run(ctx); err != nil {
		return inputerror.Invalid(err.FirstError().Error())
	}
	return nil
}

// splitImportCodes 拆分以逗号或竖线分隔的编码列表。
func splitImportCodes(value string) []string {
	parts := strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == '|' })
	codes := make([]string, 0, len(parts))
	for _, part := range parts {
		if code := strings.TrimSpace(part); code != "" {
			codes = append(codes, code)
		}
	}
	return codes
}

func (l *userImportLookup) roles(value string) ([]int64, error) {
	codes := splitImportCodes(value)
	ids := make([]int64, 0, len(codes))
	for _, code := range codes {
		id, ok := l.roleByCode[code]
		if !ok {
			return nil, inputerror.Invalid("user.import_role_not_found", i18n.Params{"code": code})
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func (l *userImportLookup) posts(value string) (string, error) {
	codes := splitImportCodes(value)
	ids := make([]string, 0, len(codes))
	for _, code := range codes {
		id, ok := l.postByCode[code]
		if !ok {
			return "", inputerror.Invalid("user.import_post_not_found", i18n.Params{"code": code})
		}
		ids = append(ids, strconv.FormatInt(id, 10))
	}
	return strings.Join(ids, ","), nil
}

// ImportCSV 按导入模板创建用户：部门填名称路径，角色和岗位填编码，所有失败行都会返回。
func (s *UserService) ImportCSV(ctx context.Context, reader io.Reader) (model.CSVImportResult, error) {
	release, err := acquireUserImportSlot(bizctx.TenantIDOrDefault(ctx))
	if err != nil {
		return model.CSVImportResult{}, err
	}
	defer release()
	records, err := systemcsvio.DecodeCSVImport(reader, systemcsvio.NewImportColumns("user", systemaccess.ExportFieldColumns["user"]), []string{"username", "password"}, 2000)
	if err != nil {
		return model.CSVImportResult{}, systemcsvio.CsvImportClientError(err)
	}
	lookup, err := loadUserImportLookup(ctx, bizctx.TenantID(ctx))
	if err != nil {
		return model.CSVImportResult{}, err
	}
	existing, err := existingImportUsernames(ctx, bizctx.TenantID(ctx), records)
	if err != nil {
		return model.CSVImportResult{}, err
	}
	result := model.CSVImportResult{Errors: []string{}}
	seen := make(map[string]struct{}, len(records))
	for _, row := range records {
		line, record := row.Line, row.Values
		username := strings.TrimSpace(record["username"])
		password := record["password"]
		if username == "" || password == "" {
			systemcsvio.AppendCSVImportFailure(ctx, &result, line, inputerror.Invalid("user.import_credentials_required"))
			continue
		}
		// 和数据库唯一约束（tenant_id, username）、单个新增账号一致，用户名区分大小写：Alice 和 alice 是两个账号。
		if _, exists := seen[username]; exists {
			systemcsvio.AppendCSVImportFailure(ctx, &result, line, inputerror.Invalid("user.import_username_duplicate"))
			continue
		}
		seen[username] = struct{}{}
		if _, taken := existing[username]; taken {
			systemcsvio.AppendCSVImportFailure(ctx, &result, line, inputerror.Invalid("user.username_exists"))
			continue
		}

		gender, parseErr := systemcsvio.ParseCSVInt(systemcsvio.ImportValueCode("gender", record["gender"]), 0)
		if parseErr == nil && (gender < 0 || gender > 2) {
			parseErr = inputerror.Invalid("user.import_gender_invalid")
		}
		deptId, deptErr := lookup.dept(record["dept"])
		roleIds, roleErr := lookup.roles(record["role_codes"])
		postIds, postErr := lookup.posts(record["post_codes"])
		validFrom, validFromErr := systemcsvio.ParseCSVOptionalTime(record["valid_from"])
		validUntil, validUntilErr := systemcsvio.ParseCSVOptionalTime(record["valid_until"])
		status, statusErr := systemcsvio.ParseCSVStatus(systemcsvio.ImportValueCode("enabled", record["status"]), consts.StatusEnabled)
		validityErr := systemaccess.ValidateAccountValidityWindow(validFrom, validUntil)
		contactErr := validateUserImportProfile(ctx, username, record["real_name"], record["email"], record["phone"])
		if failure := systemcsvio.FirstCSVImportError(parseErr, contactErr, deptErr, roleErr, postErr, validFromErr, validUntilErr, validityErr, statusErr); failure != nil {
			systemcsvio.AppendCSVImportFailure(ctx, &result, line, failure)
			continue
		}

		err = s.Create(ctx, &model.UserCreateInput{
			Username: username, Password: password, RealName: record["real_name"],
			Email: record["email"], Phone: record["phone"], Gender: gender, DeptId: deptId,
			PostIds: postIds, RoleIds: roleIds, ValidFrom: validFrom, ValidUntil: validUntil,
			Status: status,
			Remark: record["remark"],
		})
		if err != nil {
			systemcsvio.AppendCSVImportFailure(ctx, &result, line, systemcsvio.SafeCSVWriteError(ctx, err))
			continue
		}
		result.Imported++
	}
	return result, nil
}
