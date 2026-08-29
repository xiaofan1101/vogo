package system

import (
	"context"
	"errors"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/lib/pq"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/utility"
)

type sAppConfig struct{}

const internalAppConfigPrefix = "__vogo.internal."

const internalAppConfigPrefixLength = len(internalAppConfigPrefix)

var appConfigService = &sAppConfig{}

func AppConfig() *sAppConfig {
	return appConfigService
}

// List 获取应用配置分页列表
func (s *sAppConfig) List(ctx context.Context, in model.AppConfigListInput) (*model.AppConfigListOutput, error) {
	buildModel := func() *gdb.Model {
		model := dao.AppConfig.Ctx(ctx).Where("LEFT(LOWER(config_key), ?) <> ?", internalAppConfigPrefixLength, internalAppConfigPrefix)
		if in.ConfigKey != "" {
			model = model.Where("config_key ILIKE ?", "%"+in.ConfigKey+"%")
		}
		return model
	}

	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}

	offset := (in.Page - 1) * in.PageSize
	var result []model.AppConfigItem
	if err := buildModel().
		Fields("id,config_key,config_value,value_type,status,sort,remark,created_at").
		Order("sort ASC, id ASC").
		Limit(offset, in.PageSize).
		Scan(&result); err != nil {
		return nil, err
	}
	if result == nil {
		result = []model.AppConfigItem{}
	}
	return &model.AppConfigListOutput{Items: result, Total: total}, nil
}

// Edit 创建或更新应用配置项
func (s *sAppConfig) Edit(ctx context.Context, in model.AppConfigEditInput) error {
	r := ghttp.RequestFromCtx(ctx)
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	configKey := strings.TrimSpace(in.ConfigKey)
	if isInternalAppConfigKey(configKey) {
		return internalAppConfigAccessError()
	}

	if in.Id > 0 {
		existingKey, err := dao.AppConfig.Ctx(ctx).Fields("config_key").Where("id", in.Id).Value()
		if err != nil {
			return err
		}
		if isInternalAppConfigKey(existingKey.String()) {
			return internalAppConfigAccessError()
		}
		exists, err := s.configKeyExists(ctx, configKey, in.Id)
		if err != nil {
			return err
		}
		if exists {
			return appConfigDuplicateKeyError()
		}
		_, err = dao.AppConfig.Ctx(ctx).
			Where("id", in.Id).
			Data(do.AppConfig{
				ConfigKey:   configKey,
				ConfigValue: in.ConfigValue,
				ValueType:   in.ValueType,
				Status:      in.Status,
				Sort:        in.Sort,
				Remark:      in.Remark,
				UpdatedBy:   userId,
			}).
			Update()
		if isAppConfigDuplicateKeyError(err) {
			return appConfigDuplicateKeyError()
		}
		return err
	}

	exists, err := s.configKeyExists(ctx, configKey, 0)
	if err != nil {
		return err
	}
	if exists {
		return appConfigDuplicateKeyError()
	}

	_, err = dao.AppConfig.Ctx(ctx).Data(do.AppConfig{
		Id:          utility.GenID(),
		ConfigKey:   configKey,
		ConfigValue: in.ConfigValue,
		ValueType:   in.ValueType,
		Status:      in.Status,
		Sort:        in.Sort,
		Remark:      in.Remark,
		CreatedBy:   userId,
		UpdatedBy:   userId,
	}).Insert()
	if isAppConfigDuplicateKeyError(err) {
		return appConfigDuplicateKeyError()
	}
	return err
}

// Delete 删除应用配置项
func (s *sAppConfig) Delete(ctx context.Context, ids []int64) error {
	r := ghttp.RequestFromCtx(ctx)
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	reserved, err := dao.AppConfig.Ctx(ctx).WhereIn("id", ids).
		Where("LEFT(LOWER(config_key), ?) = ?", internalAppConfigPrefixLength, internalAppConfigPrefix).Count()
	if err != nil {
		return err
	}
	if reserved > 0 {
		return internalAppConfigAccessError()
	}

	for _, id := range ids {
		if _, err := dao.AppConfig.Ctx(ctx).
			Where("id", id).
			Data(do.AppConfig{DeletedBy: userId}).
			Update(); err != nil {
			return err
		}
		if _, err := dao.AppConfig.Ctx(ctx).Where("id", id).Delete(); err != nil {
			return err
		}
	}
	return nil
}

// GetByKey 根据配置键获取应用配置值。该方法不依赖 HTTP 请求上下文，适合业务代码直接读取运行配置。
func (s *sAppConfig) GetByKey(ctx context.Context, configKey string) (string, error) {
	if isInternalAppConfigKey(configKey) {
		return "", internalAppConfigAccessError()
	}
	val, err := dao.AppConfig.Ctx(ctx).
		Fields("config_value").
		Where("config_key", strings.TrimSpace(configKey)).
		Where("status", 1).
		Value()
	if err != nil {
		return "", err
	}
	return val.String(), nil
}

func isInternalAppConfigKey(configKey string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(configKey)), internalAppConfigPrefix)
}

func internalAppConfigAccessError() error {
	return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "内部应用配置不能通过通用接口访问")
}

func (s *sAppConfig) configKeyExists(ctx context.Context, configKey string, excludeId int64) (bool, error) {
	configKey = strings.TrimSpace(configKey)
	if configKey == "" {
		return false, nil
	}

	if excludeId > 0 {
		count, err := dao.AppConfig.Ctx(ctx).
			Where("config_key", configKey).
			Where("id <> ?", excludeId).
			Count()
		if err != nil {
			return false, err
		}
		return count > 0, nil
	}

	count, err := dao.AppConfig.Ctx(ctx).
		Where("config_key", configKey).
		Count()
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func appConfigDuplicateKeyError() error {
	return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "配置键已存在，不能重复创建或覆盖已有配置")
}

func isAppConfigDuplicateKeyError(err error) bool {
	if err == nil {
		return false
	}

	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		return string(pqErr.Code) == "23505" && (pqErr.Constraint == "uk_app_config_key" || strings.Contains(pqErr.Error(), "app_config"))
	}

	message := strings.ToLower(err.Error())
	return strings.Contains(message, "uk_app_config_key") || (strings.Contains(message, "duplicate key") && strings.Contains(message, "app_config"))
}
