package system

import (
	"context"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/inputerror"
	"vogo/internal/model/do"
	"vogo/internal/security/envelope"
)

const (
	// storageCredentialRefPrefix 写在附件定位快照里，下载和删除据此找到上传时使用的存储配置。
	storageCredentialRefPrefix = "storage:"
	storageSecretPurpose       = "sys_storage_config.secret"
	storageSecretTenant        = "platform"
)

func decodeStorageConfig(ctx context.Context, row storageConfigRow) (storageConfig, error) {
	config := storageConfig{
		Id: row.Id, Name: row.Name, Driver: row.Driver, LocalPath: row.LocalPath, Endpoint: row.Endpoint,
		Bucket: row.Bucket, Region: row.Region, PublicBaseUrl: row.PublicBaseUrl, AccessKey: row.AccessKey,
		IsDefault: row.IsDefault, Status: row.Status, InUse: row.InUse,
	}
	if row.SecretCipher == "" {
		return config, nil
	}
	secret, err := envelope.DecryptText(ctx, storageSecretTenant, row.Id, storageSecretPurpose, row.SecretCipher)
	if err != nil {
		return storageConfig{}, err
	}
	config.SecretKey = secret
	return config, nil
}

// defaultStorageConfig 返回新上传使用的默认配置。
func defaultStorageConfig(ctx context.Context) (storageConfig, error) {
	var row storageConfigRow
	if err := dbmodel.Public(ctx, dao.SysStorageConfig).Where(do.SysStorageConfig{IsDefault: true, Status: consts.StatusEnabled}).Scan(&row); err != nil && !dbmodel.IsNoRows(err) {
		return storageConfig{}, err
	}
	if row.Id == 0 {
		return storageConfig{}, inputerror.Invalid("storage.default_missing")
	}
	return decodeStorageConfig(ctx, row)
}

// loadStorageConfig 在调用方事务之外读取存储配置；停用的配置仍可读取，已有附件需要继续下载和删除。
func loadStorageConfig(ctx context.Context, id int64) (storageConfig, error) {
	var row storageConfigRow
	if err := dbmodel.Public(ctx, dao.SysStorageConfig).Where(do.SysStorageConfig{Id: id}).Scan(&row); err != nil && !dbmodel.IsNoRows(err) {
		return storageConfig{}, err
	}
	if row.Id == 0 {
		return storageConfig{}, inputerror.Invalid("storage.attachment_config_not_found")
	}
	return decodeStorageConfig(ctx, row)
}

// markStorageConfigInUseTx 记录配置已有附件或备份使用；之后不能删除，也不能改存储位置。
// 上传在事务外写文件，记录前锁住配置行并确认它仍存在、存储位置没变，否则这次上传失败。
func markStorageConfigInUseTx(ctx context.Context, tx gdb.TX, used storageConfig) error {
	var row storageConfigRow
	if err := dbmodel.PublicTX(ctx, tx, dao.SysStorageConfig).Where(do.SysStorageConfig{Id: used.Id}).LockUpdate().Scan(&row); err != nil && !dbmodel.IsNoRows(err) {
		return err
	}
	if row.Id == 0 || !sameStorageLocation(row.Driver, row.LocalPath, row.Endpoint, row.Bucket, row.Region, used) {
		return inputerror.Invalid("storage.changed_during_upload")
	}
	if row.InUse {
		return nil
	}
	_, err := dbmodel.PublicTX(ctx, tx, dao.SysStorageConfig).Where(do.SysStorageConfig{Id: used.Id}).Data(do.SysStorageConfig{InUse: true}).Update()
	return err
}

func sameStorageLocation(driver, localPath, endpoint, bucket, region string, config storageConfig) bool {
	return driver == config.Driver && localPath == config.LocalPath && endpoint == config.Endpoint &&
		bucket == config.Bucket && region == config.Region
}

// storageConfig 是一套存储配置；SecretKey 为解密后的值，只在服务端使用。
type storageConfig struct {
	Id            int64
	Name          string
	Driver        string
	LocalPath     string
	Endpoint      string
	Bucket        string
	Region        string
	PublicBaseUrl string
	AccessKey     string
	SecretKey     string
	IsDefault     bool
	Status        int
	InUse         bool
}

func storageConfigIdFromRef(ref string) (int64, bool) {
	value, found := strings.CutPrefix(strings.TrimSpace(ref), storageCredentialRefPrefix)
	id, err := strconv.ParseInt(value, 10, 64)
	return id, found && err == nil && id > 0
}

type storageConfigRow struct {
	Id            int64  `json:"id"`
	Name          string `json:"name"`
	Driver        string `json:"driver"`
	LocalPath     string `json:"local_path"`
	Endpoint      string `json:"endpoint"`
	Bucket        string `json:"bucket"`
	Region        string `json:"region"`
	PublicBaseUrl string `json:"public_base_url"`
	AccessKey     string `json:"access_key"`
	SecretCipher  string `json:"secret_cipher"`
	IsDefault     bool   `json:"is_default"`
	Status        int    `json:"status"`
	InUse         bool   `json:"in_use"`
	Remark        string `json:"remark"`
	UpdatedAt     string `json:"updated_at"`
}

func storageCredentialRef(id int64) string {
	return storageCredentialRefPrefix + strconv.FormatInt(id, 10)
}

// storageMigrationTextParams 返回进度说明参数列的 JSON 文本，没有参数时为空。
func storageMigrationTextParams(params *gjson.Json) string {
	if params == nil {
		return ""
	}
	return params.MustToJsonString()
}

// storageProbeReasonMaxRunes 是探测失败原因里原文（系统、网络或存储服务返回的、没有登记编码的文字）的最大长度。
const storageProbeReasonMaxRunes = 180
