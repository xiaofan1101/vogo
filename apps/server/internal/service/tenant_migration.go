package service

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
)

const tenantMigrationDir = "manifest/tenant_migrations"

var tenantMigrationFilenamePattern = regexp.MustCompile(`^([0-9]{6})_.+\.up\.sql$`)

type sTenantMigration struct{}

type tenantMigrationFile struct {
	Version string
	Path    string
}

var tenantMigrationService = &sTenantMigration{}

var sharedCompatibilityStatements = []string{
	`ALTER TABLE IF EXISTS shared.admin_user ADD COLUMN IF NOT EXISTS must_change_password BOOLEAN NOT NULL DEFAULT FALSE`,
	`UPDATE shared.admin_user
	    SET username = username || '_legacy_' || id
	  WHERE tenant_id = 'default'
	    AND id <> 1
	    AND username = 'admin'
	    AND EXISTS (
	      SELECT 1
	        FROM shared.admin_user
	       WHERE tenant_id = 'default'
	         AND id = 1
	         AND username = 'vben'
	    )`,
	`UPDATE shared.admin_user
	    SET username = 'admin',
	        real_name = 'Admin'
	  WHERE tenant_id = 'default'
	    AND id = 1
	    AND username = 'vben'`,
	`INSERT INTO shared.admin_role_menu (id, tenant_id, role_id, menu_id, created_at)
	  SELECT 900000000000 + m.id, 'default', 1, m.id, NOW()
	    FROM shared.admin_menu m
	   WHERE m.tenant_id = 'default'
	     AND m.deleted_at IS NULL
	     AND EXISTS (
	       SELECT 1
	         FROM shared.admin_role r
	        WHERE r.tenant_id = 'default'
	          AND r.id = 1
	          AND r.code = 'super'
	          AND r.deleted_at IS NULL
	     )
	  ON CONFLICT DO NOTHING`,
}

func TenantMigration() *sTenantMigration {
	return tenantMigrationService
}

func tenantMigrationVersionFromFilename(filename string) (string, bool) {
	matches := tenantMigrationFilenamePattern.FindStringSubmatch(filepath.Base(filename))
	if len(matches) != 2 {
		return "", false
	}
	return matches[1], true
}

func renderTenantMigrationSQL(schemaName, sql string) (string, error) {
	if !tenantScopeSchemaPattern.MatchString(schemaName) {
		return "", fmt.Errorf("无效的租户 schema")
	}
	return strings.ReplaceAll(sql, "{{schema}}", schemaName), nil
}

func pendingTenantMigrationFiles(files []tenantMigrationFile, currentVersion string) []tenantMigrationFile {
	pending := make([]tenantMigrationFile, 0, len(files))
	for _, file := range files {
		if file.Version > currentVersion {
			pending = append(pending, file)
		}
	}
	return pending
}

func loadTenantMigrationFiles(baseDir string) ([]tenantMigrationFile, error) {
	entries, err := os.ReadDir(baseDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []tenantMigrationFile{}, nil
		}
		return nil, err
	}

	files := make([]tenantMigrationFile, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		version, ok := tenantMigrationVersionFromFilename(entry.Name())
		if !ok {
			continue
		}
		files = append(files, tenantMigrationFile{
			Version: version,
			Path:    filepath.Join(baseDir, entry.Name()),
		})
	}
	sort.Slice(files, func(i, j int) bool {
		return files[i].Version < files[j].Version
	})
	return files, nil
}

func (s *sTenantMigration) latestVersion(ctx context.Context) (string, error) {
	files, err := loadTenantMigrationFiles(tenantMigrationBaseDir(ctx))
	if err != nil {
		return "", err
	}
	if len(files) == 0 {
		return "000000", nil
	}
	return files[len(files)-1].Version, nil
}

func tenantMigrationBaseDir(ctx context.Context) string {
	if dir := strings.TrimSpace(g.Cfg().MustGet(ctx, "tenant.migrationDir", "").String()); dir != "" {
		return dir
	}
	return tenantMigrationDir
}

func (s *sTenantMigration) RecordInitialVersionTx(ctx context.Context, tx gdb.TX, tenantId, schemaName string) error {
	if schemaName == "shared" {
		return nil
	}
	version, err := s.latestVersion(ctx)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO public.tenant_schema_version
			(tenant_id, schema_name, version, status, applied_at, created_at, updated_at)
		VALUES ($1, $2, $3, 'success', NOW(), NOW(), NOW())
		ON CONFLICT (tenant_id)
		DO UPDATE SET schema_name = EXCLUDED.schema_name,
		              version = EXCLUDED.version,
		              status = 'success',
		              error = '',
		              applied_at = NOW(),
		              updated_at = NOW()
	`, tenantId, schemaName, version)
	return err
}

func (s *sTenantMigration) SyncIsolatedSchemas(ctx context.Context) error {
	files, err := loadTenantMigrationFiles(tenantMigrationBaseDir(ctx))
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return nil
	}

	scopes, err := Tenant().listTenantScopes(ctx, false)
	if err != nil {
		return err
	}
	for _, scope := range scopes {
		if normalizeTenantSchemaMode(scope.SchemaMode) != "isolated" {
			continue
		}
		if err := s.syncOne(ctx, scope, files); err != nil {
			return err
		}
	}
	return nil
}

func (s *sTenantMigration) EnsureSharedCompatibility(ctx context.Context) error {
	return g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if _, err := tx.ExecContext(ctx, "SELECT set_config('app.tenant_id', $1, true)", "default"); err != nil {
			return err
		}
		for _, statement := range sharedCompatibilityStatements {
			if _, err := tx.ExecContext(ctx, statement); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *sTenantMigration) syncOne(ctx context.Context, scope tenantScope, files []tenantMigrationFile) error {
	currentVersion, err := s.currentVersion(ctx, scope.Id)
	if err != nil {
		return err
	}
	pending := pendingTenantMigrationFiles(files, currentVersion)
	if len(pending) == 0 {
		return nil
	}

	schemaName, err := resolveTenantDataSchema(scope.SchemaMode, scope.SchemaName)
	if err != nil {
		return err
	}

	return g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		for _, file := range pending {
			rawSQL, err := os.ReadFile(file.Path)
			if err != nil {
				return err
			}
			sqlText, err := renderTenantMigrationSQL(schemaName, string(rawSQL))
			if err != nil {
				return err
			}
			if _, err = tx.ExecContext(ctx, "SELECT set_config('app.tenant_id', $1, true)", scope.Id); err != nil {
				return err
			}
			if _, err = tx.ExecContext(ctx, tenantSearchPathSQL(schemaName)); err != nil {
				return err
			}
			if _, err = tx.ExecContext(ctx, sqlText); err != nil {
				_ = s.recordFailure(ctx, tx, scope, file.Version, err)
				return err
			}
			if err = s.recordSuccess(ctx, tx, scope, file.Version); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *sTenantMigration) currentVersion(ctx context.Context, tenantId string) (string, error) {
	val, err := g.DB().Ctx(ctx).Raw(
		`SELECT version FROM public.tenant_schema_version WHERE tenant_id = $1`, tenantId,
	).Value()
	if err != nil {
		return "", err
	}
	if val.IsNil() {
		return "000000", nil
	}
	return val.String(), nil
}

func (s *sTenantMigration) recordSuccess(ctx context.Context, tx gdb.TX, scope tenantScope, version string) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO public.tenant_schema_version
			(tenant_id, schema_name, version, status, error, applied_at, created_at, updated_at)
		VALUES ($1, $2, $3, 'success', '', $4, $4, $4)
		ON CONFLICT (tenant_id)
		DO UPDATE SET schema_name = EXCLUDED.schema_name,
		              version = EXCLUDED.version,
		              status = 'success',
		              error = '',
		              applied_at = EXCLUDED.applied_at,
		              updated_at = EXCLUDED.updated_at
	`, scope.Id, scope.SchemaName, version, time.Now())
	return err
}

func (s *sTenantMigration) recordFailure(ctx context.Context, tx gdb.TX, scope tenantScope, version string, migrateErr error) error {
	if migrateErr == nil {
		return nil
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO public.tenant_schema_version
			(tenant_id, schema_name, version, status, error, created_at, updated_at)
		VALUES ($1, $2, $3, 'failed', $4, NOW(), NOW())
		ON CONFLICT (tenant_id)
		DO UPDATE SET schema_name = EXCLUDED.schema_name,
		              version = EXCLUDED.version,
		              status = 'failed',
		              error = EXCLUDED.error,
		              updated_at = NOW()
	`, scope.Id, scope.SchemaName, version, migrateErr.Error())
	return err
}

func (s *sTenantMigration) assertVersionTable(ctx context.Context) error {
	count, err := g.DB().Ctx(ctx).Raw(
		`SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'tenant_schema_version'`,
	).Value()
	if err != nil {
		return err
	}
	if count.Int() == 0 {
		return gerror.NewCode(gcode.New(50001, "", nil), "租户 schema 版本表不存在，请先执行数据库迁移")
	}
	return nil
}
