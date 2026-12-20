package dict

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
)

const (
	dictOptionsCachePrefix = "vogo:dict:options:"
	// dictOptionsVersionPrefix 存平台和各租户的字典版本号，字典变化后加一；缓存键带着版本号，
	// 旧版本的缓存不再被读取，到期后自然清除，不需要扫描 Redis 删键。
	dictOptionsVersionPrefix = "vogo:dict:options-version:"
	dictOptionsCacheTTL      = 5 * time.Minute
	maxDictOptionTypes       = 20
)

// dictTypeCodePattern 与创建字典类型时的编码规则一致。
var dictTypeCodePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

// Options 返回各字典类型的启用选项。租户没有建立的类型继承平台字典；租户停用的类型返回空列表。
// 只缓存租户或平台已建立的类型，不存在的类型每次查库，避免任意编码填满缓存。
func (s *DictDataService) Options(ctx context.Context, types []string) (map[string][]model.DictOption, error) {
	types, err := normalizeDictTypes(types)
	if err != nil {
		return nil, err
	}
	tenant := bizctx.TenantIDOrDefault(ctx)
	scope, cacheable := dictOptionsCacheScope(ctx, tenant)
	result := make(map[string][]model.DictOption, len(types))
	missing := make([]string, 0, len(types))
	for _, dictType := range types {
		if cacheable {
			if options, ok := cachedDictOptions(ctx, dictOptionsCacheKey(scope, dictType)); ok {
				result[dictType] = options
				continue
			}
		}
		missing = append(missing, dictType)
	}
	if len(missing) == 0 {
		return result, nil
	}
	loaded, defined, err := loadDictOptions(ctx, tenant, missing)
	if err != nil {
		return nil, err
	}
	for _, dictType := range missing {
		options := loaded[dictType]
		if options == nil {
			options = []model.DictOption{}
		}
		result[dictType] = options
		if cacheable && defined[dictType] {
			cacheDictOptions(ctx, dictOptionsCacheKey(scope, dictType), options)
		}
	}
	return result, nil
}

func normalizeDictTypes(types []string) ([]string, error) {
	seen := make(map[string]bool, len(types))
	result := make([]string, 0, len(types))
	for _, dictType := range types {
		dictType = strings.TrimSpace(dictType)
		if dictType == "" || seen[dictType] {
			continue
		}
		if !dictTypeCodePattern.MatchString(dictType) {
			return nil, inputerror.Invalid("dict.type_invalid")
		}
		seen[dictType] = true
		result = append(result, dictType)
	}
	if len(result) == 0 || len(result) > maxDictOptionTypes {
		return nil, inputerror.Invalid("dict.types_count_invalid")
	}
	return result, nil
}

// loadDictOptions 返回各类型的启用选项，以及租户或平台已建立的类型。
func loadDictOptions(ctx context.Context, tenant string, types []string) (map[string][]model.DictOption, map[string]bool, error) {
	result := make(map[string][]model.DictOption, len(types))
	defined := make(map[string]bool, len(types))
	err := tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		rows, err := dao.SysDictType.Ctx(ctx).TX(tx).Where(do.SysDictType{TenantId: tenant}).WhereIn("type", types).Fields("type,status").All()
		if err != nil {
			return err
		}
		enabled := make([]string, 0, len(rows))
		for _, row := range rows {
			defined[row["type"].String()] = true
			if row["status"].Int() == consts.StatusEnabled {
				enabled = append(enabled, row["type"].String())
			}
		}
		if err := scanDictOptionsTx(ctx, tx, tenant, enabled, result); err != nil {
			return err
		}
		inherited := make([]string, 0, len(types))
		for _, dictType := range types {
			if !defined[dictType] {
				inherited = append(inherited, dictType)
			}
		}
		if tenant == consts.DefaultTenantId || len(inherited) == 0 {
			return nil
		}
		return readPlatformDictOptionsTx(ctx, tx, inherited, result, defined)
	})
	return result, defined, err
}

// scanDictOptionsTx 读取指定租户里这些类型的启用字典项，类型是否启用由调用方判断。
func scanDictOptionsTx(ctx context.Context, tx gdb.TX, tenant string, types []string, result map[string][]model.DictOption) error {
	if len(types) == 0 {
		return nil
	}
	var rows []struct {
		DictType  string `json:"dict_type"`
		Label     string `json:"label"`
		Value     string `json:"value"`
		ListClass string `json:"list_class"`
		CssClass  string `json:"css_class"`
		IsDefault bool   `json:"is_default"`
	}
	if err := dao.SysDictData.Ctx(ctx).TX(tx).
		Where(do.SysDictData{TenantId: tenant, Status: consts.StatusEnabled}).
		WhereIn("dict_type", types).
		Fields("dict_type,label,value,list_class,css_class,is_default").
		Order("sort ASC, id ASC").
		Scan(&rows); err != nil {
		return err
	}
	for _, row := range rows {
		result[row.DictType] = append(result[row.DictType], model.DictOption{
			Label: row.Label, Value: row.Value, ListClass: row.ListClass, CssClass: row.CssClass, IsDefault: row.IsDefault,
		})
	}
	return nil
}

// readPlatformDictOptionsTx 读取平台字典选项，并把平台已建立的类型记入 defined。
func readPlatformDictOptionsTx(ctx context.Context, tx gdb.TX, types []string, result map[string][]model.DictOption, defined map[string]bool) error {
	return withPlatformDictScopeTx(ctx, tx, func(ctx context.Context, nested gdb.TX) error {
		rows, err := dao.SysDictType.Ctx(ctx).TX(nested).
			Where(do.SysDictType{TenantId: consts.DefaultTenantId}).
			WhereIn("type", types).Fields("type,status").All()
		if err != nil {
			return err
		}
		enabled := make([]string, 0, len(rows))
		for _, row := range rows {
			defined[row["type"].String()] = true
			if row["status"].Int() == consts.StatusEnabled {
				enabled = append(enabled, row["type"].String())
			}
		}
		return scanDictOptionsTx(ctx, nested, consts.DefaultTenantId, enabled, result)
	})
}

// dictOptionsCacheScope 在查库之前取好带版本号的缓存键前缀：平台的版本号在所有租户的键里，平台字典变化让继承它的
// 租户一并失效。修改前开始读取的请求即使在失效之后才写缓存，写的也是旧版本的键。Redis 不可用时不使用缓存。
func dictOptionsCacheScope(ctx context.Context, tenant string) (string, bool) {
	versionKeys := []string{dictOptionsVersionPrefix + consts.DefaultTenantId}
	if tenant != consts.DefaultTenantId {
		versionKeys = append(versionKeys, dictOptionsVersionPrefix+tenant)
	}
	versions, err := g.Redis().MGet(ctx, versionKeys...)
	if err != nil {
		g.Log().Warningf(ctx, "读取字典缓存版本失败 error=%s", safelog.DiagnosticError(err))
		return "", false
	}
	scope := dictOptionsCachePrefix + tenant
	for _, versionKey := range versionKeys {
		scope += ":" + versions[versionKey].String()
	}
	return scope + ":", true
}

func dictOptionsCacheKey(scope, dictType string) string {
	return scope + dictType
}

// 缓存只是加速，读写失败时记录日志并直接查库。
func cachedDictOptions(ctx context.Context, key string) ([]model.DictOption, bool) {
	value, err := g.Redis().Get(ctx, key)
	if err != nil {
		g.Log().Warningf(ctx, "读取字典缓存失败 error=%s", safelog.DiagnosticError(err))
		return nil, false
	}
	if value.IsEmpty() {
		return nil, false
	}
	var options []model.DictOption
	if err := json.Unmarshal(value.Bytes(), &options); err != nil {
		return nil, false
	}
	return options, true
}

func cacheDictOptions(ctx context.Context, key string, options []model.DictOption) {
	raw, err := json.Marshal(options)
	if err != nil {
		return
	}
	if err := g.Redis().SetEX(ctx, key, string(raw), int64(dictOptionsCacheTTL.Seconds())); err != nil {
		g.Log().Warningf(ctx, "写入字典缓存失败 error=%s", safelog.DiagnosticError(err))
	}
}

// InvalidateDictOptions 让租户的字典选项缓存失效：加大该租户的版本号。平台的版本号在所有租户的缓存键里，
// 平台字典变化会让所有继承它的租户一并失效。
func InvalidateDictOptions(ctx context.Context, tenant string) {
	tenant = bizctx.NormalizeTenantID(tenant)
	if _, err := g.Redis().Incr(ctx, dictOptionsVersionPrefix+tenant); err != nil {
		g.Log().Warningf(ctx, "清除字典缓存失败 tenant=%s error=%s", tenant, safelog.DiagnosticError(err))
	}
}

// invalidateDictOptionsAfter 在写操作成功后登记清缓存，等请求事务提交后才执行：提交前清掉的缓存，
// 可能被并发的读取用旧数据按新版本号写回，一直留到过期。
func invalidateDictOptionsAfter(ctx context.Context, err error) error {
	if err == nil {
		tenant := bizctx.TenantIDOrDefault(ctx)
		tenancy.AfterCommit(ctx, func(ctx context.Context) { InvalidateDictOptions(ctx, tenant) })
	}
	return err
}
