package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/lib/pq"

	v1 "vogo/api/admin/v1"
	"vogo/internal/consts"
	"vogo/utility"
)

type sAppConfig struct{}

var appConfigService = &sAppConfig{}

func AppConfig() *sAppConfig {
	return appConfigService
}

// List 获取应用配置分页列表
func (s *sAppConfig) List(ctx context.Context, req *v1.AppConfigListReq) (*v1.AppConfigListRes, error) {
	where := "deleted_at IS NULL"
	args := []interface{}{}
	argIdx := 1

	if req.ConfigKey != "" {
		where += fmt.Sprintf(" AND config_key ILIKE $%d", argIdx)
		args = append(args, "%"+req.ConfigKey+"%")
		argIdx++
	}

	countArgs := make([]interface{}, len(args))
	copy(countArgs, args)
	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM app_config WHERE "+where, countArgs...).Value()
	if err != nil {
		return nil, err
	}
	total := totalVal.Int()

	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf(`
		SELECT id, config_key, config_value, value_type, status, sort, remark, created_at
		  FROM app_config
		 WHERE %s
		 ORDER BY sort ASC, id ASC
		 LIMIT $%d OFFSET $%d
	`, where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)

	var result []v1.AppConfigItem
	if err := g.DB().Ctx(ctx).Raw(query, args...).Scan(&result); err != nil {
		return nil, err
	}
	if result == nil {
		result = []v1.AppConfigItem{}
	}
	return &v1.AppConfigListRes{Items: result, Total: total}, nil
}

// Edit 创建或更新应用配置项
func (s *sAppConfig) Edit(ctx context.Context, req *v1.AppConfigEditReq) error {
	r := ghttp.RequestFromCtx(ctx)
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().UTC()
	configKey := strings.TrimSpace(req.ConfigKey)

	if req.Id > 0 {
		exists, err := s.configKeyExists(ctx, configKey, req.Id)
		if err != nil {
			return err
		}
		if exists {
			return appConfigDuplicateKeyError()
		}
		_, err = g.DB().Ctx(ctx).Exec(ctx, `
			UPDATE app_config
			   SET config_key=$1, config_value=$2, value_type=$3, status=$4,
			       sort=$5, remark=$6, updated_by=$7, updated_at=$8
			 WHERE id=$9 AND deleted_at IS NULL
		`, configKey, req.ConfigValue, req.ValueType, req.Status, req.Sort, req.Remark, userId, now, req.Id)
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

	_, err = g.DB().Ctx(ctx).Exec(ctx, buildAppConfigInsertSQL(),
		utility.GenID(),
		configKey,
		req.ConfigValue,
		req.ValueType,
		req.Status,
		req.Sort,
		req.Remark,
		userId,
		now,
	)
	if isAppConfigDuplicateKeyError(err) {
		return appConfigDuplicateKeyError()
	}
	return err
}

// Delete 删除应用配置项
func (s *sAppConfig) Delete(ctx context.Context, ids []int64) error {
	r := ghttp.RequestFromCtx(ctx)
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().UTC()

	for _, id := range ids {
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE app_config SET deleted_by=$1, deleted_at=$2 WHERE id=$3 AND deleted_at IS NULL`,
			userId, now, id,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

// GetByKey 根据配置键获取应用配置值。该方法不依赖 HTTP 请求上下文，适合业务代码直接读取运行配置。
func (s *sAppConfig) GetByKey(ctx context.Context, configKey string) (string, error) {
	val, err := g.DB().Ctx(ctx).Raw(
		`SELECT config_value
		   FROM app_config
		  WHERE config_key = $1
		    AND status = 1 AND deleted_at IS NULL`,
		strings.TrimSpace(configKey),
	).Value()
	if err != nil {
		return "", err
	}
	return val.String(), nil
}

func (s *sAppConfig) configKeyExists(ctx context.Context, configKey string, excludeId int64) (bool, error) {
	configKey = strings.TrimSpace(configKey)
	if configKey == "" {
		return false, nil
	}

	if excludeId > 0 {
		count, err := g.DB().Ctx(ctx).Raw(
			`SELECT COUNT(*) FROM app_config WHERE config_key = $1 AND id <> $2 AND deleted_at IS NULL`,
			configKey, excludeId,
		).Value()
		if err != nil {
			return false, err
		}
		return count.Int() > 0, nil
	}

	count, err := g.DB().Ctx(ctx).Raw(
		`SELECT COUNT(*) FROM app_config WHERE config_key = $1 AND deleted_at IS NULL`,
		configKey,
	).Value()
	if err != nil {
		return false, err
	}
	return count.Int() > 0, nil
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

func buildAppConfigInsertSQL() string {
	return `
		INSERT INTO app_config
			(id, config_key, config_value, value_type, status, sort, remark, created_by, created_at, updated_by, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $8, $9)
	`
}
