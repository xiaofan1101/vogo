package agentmanager

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	coreService "vogo/internal/service"
)

var (
	runtimeSchemaPattern       = regexp.MustCompile(`^tenant_[a-z0-9_]+$`)
	safeEnvironmentCodePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
)

func tenantIDFromContext(ctx context.Context) string {
	if request := g.RequestFromCtx(ctx); request != nil {
		if tenantID := strings.TrimSpace(request.GetCtxVar(consts.CtxKeyTenantId).String()); tenantID != "" {
			return tenantID
		}
	}
	return "default"
}

func userIDFromContext(ctx context.Context) int64 {
	if request := g.RequestFromCtx(ctx); request != nil {
		return request.GetCtxVar(consts.CtxKeyUserId).Int64()
	}
	return 0
}

func (s *Service) withTenant(ctx context.Context, tenantID string, fn func(context.Context, gdb.TX) error) error {
	var route struct {
		Id         string `json:"id"`
		SchemaMode string `json:"schema_mode"`
		SchemaName string `json:"schema_name"`
	}
	if err := normalizeOptionalScan(g.DB().Ctx(ctx).Raw(
		"SELECT id,schema_mode,schema_name FROM public.tenant WHERE id=$1 AND deleted_at IS NULL", tenantID,
	).Scan(&route)); err != nil {
		return err
	}
	if route.Id == "" {
		return adminBusinessError("租户不存在")
	}
	schemaName := "shared"
	if strings.TrimSpace(route.SchemaMode) == "isolated" {
		if !runtimeSchemaPattern.MatchString(route.SchemaName) {
			return adminBusinessError("无效的租户 schema")
		}
		schemaName = route.SchemaName
	} else if route.SchemaMode != "" && route.SchemaMode != "shared" {
		return adminBusinessError("无效的租户 schema 模式")
	}
	return g.DB().Ctx(ctx).Transaction(ctx, func(txCtx context.Context, tx gdb.TX) error {
		if _, err := tx.ExecContext(txCtx, "SELECT set_config('app.tenant_id',$1,true)", route.Id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(txCtx, "SET LOCAL search_path TO "+schemaName+", public"); err != nil {
			return err
		}
		return fn(txCtx, tx)
	})
}

func requireAllDataScope(ctx context.Context) error {
	scope, err := coreService.Role().CurrentDataScope(ctx)
	if err != nil {
		return err
	}
	if scope.Scope != coreService.DataScopeAll {
		return adminPermissionError("该操作仅允许全数据范围用户执行")
	}
	return nil
}

func adminInputError(message string) error {
	return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), message)
}

func adminBusinessError(message string) error {
	return gerror.NewCode(gcode.New(30005, "", nil), message)
}

func adminPermissionError(message string) error {
	return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), message)
}

func normalizeOptionalScan(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	return err
}

func normalizePage(page, pageSize int) (int, int) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 200 {
		pageSize = 200
	}
	return page, pageSize
}

func ensurePositiveID(id int64, name string) error {
	if id <= 0 {
		return adminInputError(fmt.Sprintf("%s 无效", name))
	}
	return nil
}
