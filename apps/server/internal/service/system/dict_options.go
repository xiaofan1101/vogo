package system

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/inputerror"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/security/safelog"
	"vogo/internal/sessioncache"
	"vogo/internal/tenancy"
)

const (
	dictOptionsCachePrefix = "vogo:dict:options:"
	dictOptionsCacheTTL    = 5 * time.Minute
	maxDictOptionTypes     = 20
)

// dictTypeCodePattern 与创建字典类型时的编码规则一致。
var dictTypeCodePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

// Options 返回各字典类型的启用选项。租户没有建立的类型继承平台字典；租户停用的类型返回空列表。
// 只缓存租户或平台已建立的类型，不存在的类型每次查库，避免任意编码填满缓存。
func (s *sDictData) Options(ctx context.Context, types []string) (map[string][]model.DictOption, error) {
	types, err := normalizeDictTypes(types)
	if err != nil {
		return nil, err
	}
	tenant := bizctx.TenantIDOrDefault(ctx)
	result := make(map[string][]model.DictOption, len(types))
	missing := make([]string, 0, len(types))
	for _, dictType := range types {
		if options, ok := cachedDictOptions(ctx, tenant, dictType); ok {
			result[dictType] = options
			continue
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
		if defined[dictType] {
			cacheDictOptions(ctx, tenant, dictType, options)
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
			return nil, inputerror.Invalid("字典类型无效")
		}
		seen[dictType] = true
		result = append(result, dictType)
	}
	if len(result) == 0 || len(result) > maxDictOptionTypes {
		return nil, inputerror.Invalid("请指定 1 到 20 个字典类型")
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

var errPlatformDictReadDone = errors.New("rollback platform dictionary read scope")

// readPlatformDictOptionsTx 在保存点里切到平台租户读取平台字典，并把平台已建立的类型记入 defined；
// 回滚保存点即恢复调用方的租户上下文。
func readPlatformDictOptionsTx(ctx context.Context, tx gdb.TX, types []string, result map[string][]model.DictOption, defined map[string]bool) error {
	err := tx.Transaction(ctx, func(ctx context.Context, nested gdb.TX) error {
		if err := tenancy.SetTenantScopeTx(ctx, nested, consts.DefaultTenantId, "shared"); err != nil {
			return err
		}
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
		if err := scanDictOptionsTx(ctx, nested, consts.DefaultTenantId, enabled, result); err != nil {
			return err
		}
		return errPlatformDictReadDone
	})
	if errors.Is(err, errPlatformDictReadDone) {
		return nil
	}
	return err
}

func dictOptionsCacheKey(tenant, dictType string) string {
	return dictOptionsCachePrefix + tenant + ":" + dictType
}

// 缓存只是加速，读写失败时记录日志并直接查库。
func cachedDictOptions(ctx context.Context, tenant, dictType string) ([]model.DictOption, bool) {
	value, err := g.Redis().Get(ctx, dictOptionsCacheKey(tenant, dictType))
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

func cacheDictOptions(ctx context.Context, tenant, dictType string, options []model.DictOption) {
	raw, err := json.Marshal(options)
	if err != nil {
		return
	}
	if err := g.Redis().SetEX(ctx, dictOptionsCacheKey(tenant, dictType), string(raw), int64(dictOptionsCacheTTL.Seconds())); err != nil {
		g.Log().Warningf(ctx, "写入字典缓存失败 error=%s", safelog.DiagnosticError(err))
	}
}

// InvalidateDictOptions 清除租户的字典选项缓存；平台字典变化会影响所有继承它的租户。
func InvalidateDictOptions(ctx context.Context, tenant string) {
	pattern := dictOptionsCachePrefix + tenant + ":*"
	if tenant == consts.DefaultTenantId {
		pattern = dictOptionsCachePrefix + "*"
	}
	if err := sessioncache.DeleteByPattern(ctx, pattern); err != nil {
		g.Log().Warningf(ctx, "清除字典缓存失败 tenant=%s error=%s", tenant, safelog.DiagnosticError(err))
	}
}

// invalidateDictOptionsAfter 在写操作成功提交后清除缓存。
func invalidateDictOptionsAfter(ctx context.Context, err error) error {
	if err == nil {
		InvalidateDictOptions(ctx, bizctx.TenantIDOrDefault(ctx))
	}
	return err
}
