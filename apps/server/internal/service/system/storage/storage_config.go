package storage

import (
	"context"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/envelope"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/objectstore"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	systemattachment "vogo/internal/service/system/attachment"
	"vogo/utility/snowflake"
	"vogo/utility/viewtime"
)

const (
	defaultStorageRegion = "us-east-1"
)

func init() {
	envelope.RegisterField(envelope.Field{Table: "public.sys_storage_config", Column: "secret_cipher", Platform: true})
}

type Service struct{}

func New() *Service { return &Service{} }

func ensurePlatformStorageAccess(ctx context.Context) error {
	if bizctx.TenantID(ctx) != consts.DefaultTenantId {
		return systemaccess.NewProtectedPlatformPermissionError()
	}
	return nil
}

// loadStorageConfigTx 锁住配置行后读取，供编辑、删除、设默认使用，与上传记录「已使用」互斥。
func loadStorageConfigTx(ctx context.Context, tx gdb.TX, id int64) (systemattachment.StorageConfig, error) {
	var row systemattachment.StorageConfigRow
	if err := pgmodel.PublicTX(ctx, tx, dao.SysStorageConfig).Where(do.SysStorageConfig{Id: id}).LockUpdate().Scan(&row); err != nil && !pgmodel.IsNoRows(err) {
		return systemattachment.StorageConfig{}, err
	}
	if row.Id == 0 {
		return systemattachment.StorageConfig{}, inputerror.Invalid("storage.not_found")
	}
	return systemattachment.DecodeStorageConfig(ctx, row)
}

// storageConfigCandidate 是按提交内容修改后的配置；未填写密钥时沿用已保存的密钥。
func storageConfigCandidate(current systemattachment.StorageConfig, in model.StorageConfigCreateInput) systemattachment.StorageConfig {
	candidate := current
	candidate.Driver, candidate.LocalPath, candidate.Endpoint = in.Driver, in.LocalPath, in.Endpoint
	candidate.Bucket, candidate.Region, candidate.AccessKey = in.Bucket, in.Region, in.AccessKey
	if in.SecretKey != "" {
		candidate.SecretKey = in.SecretKey
	}
	return candidate
}

// List 返回全部存储配置，不包含 SecretKey。
func (s *Service) List(ctx context.Context) ([]model.StorageConfigItem, error) {
	if err := ensurePlatformStorageAccess(ctx); err != nil {
		return nil, err
	}
	var rows []systemattachment.StorageConfigRow
	if err := pgmodel.Public(ctx, dao.SysStorageConfig).OrderDesc("is_default").OrderAsc("id").Scan(&rows); err != nil {
		return nil, err
	}
	items := make([]model.StorageConfigItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, model.StorageConfigItem{
			Id: row.Id, Name: row.Name, Driver: row.Driver, LocalPath: row.LocalPath, Endpoint: row.Endpoint,
			Bucket: row.Bucket, Region: row.Region, PublicBaseUrl: row.PublicBaseUrl, AccessKey: row.AccessKey,
			HasSecret: row.SecretCipher != "", IsDefault: row.IsDefault, Status: row.Status, InUse: row.InUse,
			Remark: row.Remark, UpdatedAt: viewtime.Format(row.UpdatedAt),
		})
	}
	return items, nil
}

// Create 新建存储配置。
func (s *Service) Create(ctx context.Context, in model.StorageConfigCreateInput) (int64, error) {
	if err := ensurePlatformStorageAccess(ctx); err != nil {
		return 0, err
	}
	in = normalizeStorageConfigInput(in)
	if err := validateStorageConfigInput(in); err != nil {
		return 0, err
	}

	id := int64(0)
	userId := bizctx.UserID(ctx)
	err := tenancy.Service().WithTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		secretKey := in.SecretKey

		id = snowflake.GenID()

		if objectstore.Rules(in.Driver).KeysRequired && (in.AccessKey == "" || secretKey == "") {
			return inputerror.Invalid("storage.keys_required", i18n.Params{"driver": strings.ToUpper(in.Driver)})
		}
		cipher, err := encryptStorageSecret(ctx, id, secretKey)
		if err != nil {
			return err
		}
		data := do.SysStorageConfig{
			Name: in.Name, Driver: in.Driver, LocalPath: in.LocalPath, Endpoint: in.Endpoint, Bucket: in.Bucket,
			Region: in.Region, PublicBaseUrl: in.PublicBaseUrl, AccessKey: in.AccessKey, SecretCipher: cipher,
			Status: in.Status, Remark: in.Remark, UpdatedBy: userId,
		}

		data.Id, data.CreatedBy = id, userId
		_, err = pgmodel.PublicTX(ctx, tx, dao.SysStorageConfig).Data(data).Insert()
		return err
	})
	return id, err
}

// Update 修改存储配置，SecretKey 留空时保留原密钥。
func (s *Service) Update(ctx context.Context, in model.StorageConfigUpdateInput) (int64, error) {
	if in.Id <= 0 {
		return 0, inputerror.Invalid("common.id_required")
	}
	if err := ensurePlatformStorageAccess(ctx); err != nil {
		return 0, err
	}
	in.StorageConfigCreateInput = normalizeStorageConfigInput(in.StorageConfigCreateInput)
	if err := validateStorageConfigInput(in.StorageConfigCreateInput); err != nil {
		return 0, err
	}
	// 默认配置决定所有新上传：保存前在事务外先用新设置测试连通性。
	probedDefault := false

	current, err := systemattachment.LoadStorageConfig(ctx, in.Id)
	if err != nil {
		return 0, err
	}
	if current.IsDefault {
		if err := probeStorage(ctx, storageConfigCandidate(current, in.StorageConfigCreateInput)); err != nil {
			return 0, storageConnectivityError(ctx, err)
		}
		probedDefault = true
	}

	id := in.Id
	userId := bizctx.UserID(ctx)
	err = tenancy.Service().WithTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		secretKey := in.SecretKey

		current, err := loadStorageConfigTx(ctx, tx, id)
		if err != nil {
			return err
		}
		if current.IsDefault && !probedDefault {
			return inputerror.Invalid("storage.just_set_default")
		}
		if in.Status != consts.StatusEnabled {
			if err := rejectBackupStorageInUseTx(ctx, tx, id, "storage.backup_target_cannot_disable"); err != nil {
				return err
			}
		}
		if err := validateStorageConfigChange(current, in.StorageConfigCreateInput); err != nil {
			return err
		}
		if secretKey == "" {
			secretKey = current.SecretKey
		}

		if objectstore.Rules(in.Driver).KeysRequired && (in.AccessKey == "" || secretKey == "") {
			return inputerror.Invalid("storage.keys_required", i18n.Params{"driver": strings.ToUpper(in.Driver)})
		}
		cipher, err := encryptStorageSecret(ctx, id, secretKey)
		if err != nil {
			return err
		}
		data := do.SysStorageConfig{
			Name: in.Name, Driver: in.Driver, LocalPath: in.LocalPath, Endpoint: in.Endpoint, Bucket: in.Bucket,
			Region: in.Region, PublicBaseUrl: in.PublicBaseUrl, AccessKey: in.AccessKey, SecretCipher: cipher,
			Status: in.Status, Remark: in.Remark, UpdatedBy: userId,
		}

		return pgmodel.RequireOne(pgmodel.PublicTX(ctx, tx, dao.SysStorageConfig).Where(do.SysStorageConfig{Id: id}).Data(data).Update())
	})
	return id, err
}

// SetDefault 指定新上传使用的配置：只能选择启用的配置，并且要先通过连通性测试。
func (s *Service) SetDefault(ctx context.Context, id int64) error {
	if err := ensurePlatformStorageAccess(ctx); err != nil {
		return err
	}
	probed, err := systemattachment.LoadStorageConfig(ctx, id)
	if err != nil {
		return err
	}
	if probed.Status != consts.StatusEnabled {
		return inputerror.Invalid("storage.disabled_cannot_be_default")
	}
	if err := probeStorage(ctx, probed); err != nil {
		return storageConnectivityError(ctx, err)
	}
	return tenancy.Service().WithTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		config, err := loadStorageConfigTx(ctx, tx, id)
		if err != nil {
			return err
		}
		if config.Status != consts.StatusEnabled {
			return inputerror.Invalid("storage.disabled_cannot_be_default")
		}
		migrating, err := pgmodel.PublicTX(ctx, tx, dao.SysStorageMigration).
			Where(do.SysStorageMigration{SourceConfigId: id, Status: storageMigrationRunning}).Count()
		if err != nil {
			return err
		}
		if migrating > 0 {
			return inputerror.Invalid("storage.migrating_cannot_be_default")
		}
		if !systemattachment.SameStorageLocation(config.Driver, config.LocalPath, config.Endpoint, config.Bucket, config.Region, probed) ||
			config.AccessKey != probed.AccessKey || config.SecretKey != probed.SecretKey {
			return inputerror.Invalid("storage.changed_during_default_test")
		}
		if _, err := pgmodel.PublicTX(ctx, tx, dao.SysStorageConfig).Where(do.SysStorageConfig{IsDefault: true}).Data(do.SysStorageConfig{IsDefault: false}).Update(); err != nil {
			return err
		}
		return pgmodel.RequireOne(pgmodel.PublicTX(ctx, tx, dao.SysStorageConfig).Where(do.SysStorageConfig{Id: id}).Data(do.SysStorageConfig{IsDefault: true, UpdatedBy: bizctx.UserID(ctx)}).Update())
	})
}

// Delete 删除从未被附件或备份使用的非默认配置；已使用的配置只能停用。正被选为备份存放位置的配置不能删除。
func (s *Service) Delete(ctx context.Context, id int64) error {
	if err := ensurePlatformStorageAccess(ctx); err != nil {
		return err
	}
	return tenancy.Service().WithTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		config, err := loadStorageConfigTx(ctx, tx, id)
		if err != nil {
			return err
		}
		if config.IsDefault {
			return inputerror.Invalid("storage.default_cannot_delete")
		}
		if config.InUse {
			return inputerror.Invalid("storage.in_use_cannot_delete")
		}
		if err := rejectBackupStorageInUseTx(ctx, tx, id, "storage.backup_target_cannot_delete"); err != nil {
			return err
		}
		return pgmodel.RequireOne(pgmodel.PublicTX(ctx, tx, dao.SysStorageConfig).Where(do.SysStorageConfig{Id: id}).Delete())
	})
}

// Test 写入并删除一个探测文件，确认配置可用。
func (s *Service) Test(ctx context.Context, id int64) error {
	if err := ensurePlatformStorageAccess(ctx); err != nil {
		return err
	}
	config, err := systemattachment.LoadStorageConfig(ctx, id)
	if err != nil {
		return err
	}
	return probeStorage(ctx, config)
}

func encryptStorageSecret(ctx context.Context, id int64, secret string) (string, error) {
	if secret == "" {
		return "", nil
	}
	return envelope.EncryptText(ctx, systemattachment.StorageSecretTenant, id, systemattachment.StorageSecretPurpose, secret)
}

func normalizeStorageConfigInput(in model.StorageConfigCreateInput) model.StorageConfigCreateInput {
	trim := strings.TrimSpace
	in.Name, in.Driver, in.LocalPath = trim(in.Name), strings.ToLower(trim(in.Driver)), trim(in.LocalPath)
	in.Endpoint, in.Bucket, in.Region = strings.TrimRight(trim(in.Endpoint), "/"), trim(in.Bucket), trim(in.Region)
	in.PublicBaseUrl, in.AccessKey, in.SecretKey, in.Remark = trim(in.PublicBaseUrl), trim(in.AccessKey), trim(in.SecretKey), trim(in.Remark)
	if in.Driver != "local" && in.Region == "" && !objectstore.Rules(in.Driver).RegionRequired {
		in.Region = defaultStorageRegion
	}
	if in.Driver == "local" {
		in.Endpoint, in.Bucket, in.Region, in.PublicBaseUrl, in.AccessKey, in.SecretKey = "", "", "", "", "", ""
	} else {
		in.LocalPath = ""
	}
	return in
}

func validateStorageConfigInput(in model.StorageConfigCreateInput) error {
	if in.Name == "" || len([]rune(in.Name)) > 64 {
		return inputerror.Invalid("storage.name_invalid")
	}
	if in.Status != consts.StatusEnabled && in.Status != 2 {
		return inputerror.Invalid("storage.status_invalid")
	}
	switch {
	case in.Driver == "local":
		if in.LocalPath == "" {
			return inputerror.Invalid("storage.local_path_missing")
		}
		// 本地存储只能放在数据目录的 upload/ 下：填相对它的子目录，不能是绝对路径或用 .. 跳出去。
		if !filepath.IsLocal(in.LocalPath) {
			return inputerror.Invalid("storage.local_path_outside_data_dir")
		}
		return nil
	case objectstore.IsDriver(in.Driver):
		if !isWebAddress(in.Endpoint) {
			return inputerror.Invalid("storage.endpoint_invalid")
		}
		if in.Bucket == "" {
			return inputerror.Invalid("storage.bucket_required")
		}
		if in.Region == "" && objectstore.Rules(in.Driver).RegionRequired {
			return inputerror.Invalid("storage.region_required", i18n.Params{"driver": strings.ToUpper(in.Driver)})
		}
		if in.PublicBaseUrl != "" && !isWebAddress(in.PublicBaseUrl) {
			return inputerror.Invalid("storage.public_base_url_invalid")
		}
		return nil
	default:
		return inputerror.Invalid("storage.driver_invalid")
	}
}

// validateStorageConfigChange 已有附件的配置只能改名称、状态、凭据和公开域名，存储位置不能变。
func validateStorageConfigChange(current systemattachment.StorageConfig, in model.StorageConfigCreateInput) error {
	if current.IsDefault && in.Status != consts.StatusEnabled {
		return inputerror.Invalid("storage.default_cannot_disable")
	}
	if current.InUse && !systemattachment.SameStorageLocation(in.Driver, in.LocalPath, in.Endpoint, in.Bucket, in.Region, current) {
		return inputerror.Invalid("storage.location_locked")
	}
	return nil
}

func isWebAddress(value string) bool {
	address, err := url.Parse(value)
	return err == nil && (address.Scheme == "http" || address.Scheme == "https") && address.Host != ""
}
