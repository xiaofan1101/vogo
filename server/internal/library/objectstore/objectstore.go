// Package objectstore 用各云厂商的官方 SDK 读写对象存储，业务只通过 Store 调用；签名、对象地址的写法、
// 请求格式和错误解析都交给 SDK：
//   - AWS S3：aws-sdk-go-v2（地址写成「桶名.域名/对象键」，SDK 默认）；
//   - MinIO：minio-go（地址写成「域名/桶名/对象键」）；
//   - 阿里云 OSS：alibabacloud-oss-go-sdk-v2；
//   - 腾讯云 COS：cos-go-sdk-v5；
//   - UCloud US3：UCloud 的 S3 兼容网关加 aws-sdk-go-v2（UCloud 自己的 ufile-gosdk 的分片上传不能跨请求继续，
//     支撑不了断点续传；S3 兼容网关的分片固定 8 MB，与浏览器的分片一致）。
//
// 所有请求都走调用方传入的出站 HTTP 客户端（拦截内网地址、统一超时）。
package objectstore

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
)

// Config 是一套对象存储的位置和凭据。
type Config struct {
	Driver    string
	Endpoint  string
	Bucket    string
	Region    string
	AccessKey string
	SecretKey string
}

// PresignOptions 是预签名下载地址要求存储在响应里使用的下载方式和内容类型；为空时不指定。
type PresignOptions struct {
	ContentDisposition string
	ContentType        string
}

// Part 是分片上传里已上传的一片：编号从 1 开始，ETag 是存储返回的值。
type Part struct {
	Number int
	ETag   string
}

// Store 是一个存储桶的对象读写。请求体用可以重读的 io.ReadSeeker（文件），SDK 签名或重试时可以从头再读。
type Store interface {
	// Put 一次写入一个对象。
	Put(ctx context.Context, key string, body io.ReadSeeker, size int64, contentType string) error
	// Get 读取对象，返回内容和大小（存储没给出时为 -1）；对象不存在时返回 ErrNotFound。
	Get(ctx context.Context, key string) (io.ReadCloser, int64, error)
	// Head 返回对象大小；对象不存在时返回 ErrNotFound。
	Head(ctx context.Context, key string) (int64, error)
	// Delete 删除对象；对象已不存在视为成功。
	Delete(ctx context.Context, key string) error
	// PresignGet 生成限时下载地址。
	PresignGet(ctx context.Context, key string, expires time.Duration, options PresignOptions) (string, error)
	// CreateMultipart 开始分片上传，返回 UploadId。
	CreateMultipart(ctx context.Context, key, contentType string) (string, error)
	// UploadPart 上传一片（可以乱序、重传），返回 ETag。
	UploadPart(ctx context.Context, key, uploadID string, number int, body io.ReadSeeker, size int64) (string, error)
	// CompleteMultipart 按编号顺序拼成对象；存储里已没有这次上传时返回 ErrUploadNotFound。
	CompleteMultipart(ctx context.Context, key, uploadID string, parts []Part) error
	// AbortMultipart 放弃分片上传；存储里已没有这次上传视为成功。
	AbortMultipart(ctx context.Context, key, uploadID string) error
}

var (
	// ErrNotFound 表示对象不存在。
	ErrNotFound = errors.New("objectstore: object not found")
	// ErrUploadNotFound 表示存储里已经没有这次分片上传（已完成或已放弃）。
	ErrUploadNotFound = errors.New("objectstore: multipart upload not found")
	// ErrUnsupportedDriver 表示不认识的存储驱动。
	ErrUnsupportedDriver = errors.New("objectstore: unsupported driver")
)

// ServiceError 是存储拒绝请求时给出的 HTTP 状态码、错误码和说明，供页面显示原因。
type ServiceError struct {
	Status  int
	Code    string
	Message string
}

func (e *ServiceError) Error() string {
	return fmt.Sprintf("object storage rejected the request: HTTP %d %s", e.Status, e.Detail())
}

// Detail 是「错误码: 说明」，没有时为空。
func (e *ServiceError) Detail() string {
	switch {
	case e.Code != "" && e.Message != "":
		return e.Code + ": " + e.Message
	case e.Code != "":
		return e.Code
	default:
		return e.Message
	}
}

// DriverRules 是一种对象存储的配置规则。
type DriverRules struct {
	// KeysRequired 为 true 时必须填写 AccessKey 和 SecretKey；S3、MinIO 不填时用环境变量或云上角色的凭据。
	KeysRequired bool
	// RegionRequired 为 true 时必须填写存储桶所在地域（SDK 签名要用，不能用默认值）。
	RegionRequired bool
	// MaxSinglePut 是一次 Put 能写入的最大对象；更大的文件只能分片上传。
	MaxSinglePut int64
}

const defaultMaxSinglePut int64 = 5 << 30

var driverRules = map[string]DriverRules{
	"s3":    {MaxSinglePut: defaultMaxSinglePut},
	"minio": {MaxSinglePut: defaultMaxSinglePut},
	"oss":   {KeysRequired: true, RegionRequired: true, MaxSinglePut: defaultMaxSinglePut},
	"cos":   {KeysRequired: true, RegionRequired: true, MaxSinglePut: defaultMaxSinglePut},
	// US3 的 S3 兼容网关一次 PUT 最大 1 GB。
	"us3": {KeysRequired: true, MaxSinglePut: 1 << 30},
}

// Drivers 是支持的对象存储驱动，按存储配置页的顺序排列。
var Drivers = []string{"s3", "minio", "oss", "cos", "us3"}

// NormalizeDriver 统一驱动编码的大小写和空白。
func NormalizeDriver(driver string) string {
	return strings.ToLower(strings.TrimSpace(driver))
}

// IsDriver 判断是不是支持的对象存储驱动。
func IsDriver(driver string) bool {
	_, ok := driverRules[NormalizeDriver(driver)]
	return ok
}

// Rules 返回驱动的配置规则；不认识的驱动返回零值。
func Rules(driver string) DriverRules {
	return driverRules[NormalizeDriver(driver)]
}

// MaxSinglePut 返回驱动一次 Put 能写入的最大对象。
func MaxSinglePut(driver string) int64 {
	if limit := Rules(driver).MaxSinglePut; limit > 0 {
		return limit
	}
	return defaultMaxSinglePut
}

// Open 按驱动用对应的 SDK 建立一个存储桶的客户端；httpClient 是出站 HTTP 客户端，所有对象请求都经过它。
func Open(ctx context.Context, cfg Config, httpClient *http.Client) (Store, error) {
	cfg.Driver = NormalizeDriver(cfg.Driver)
	cfg.Endpoint = strings.TrimRight(strings.TrimSpace(cfg.Endpoint), "/")
	cfg.Bucket, cfg.Region = strings.TrimSpace(cfg.Bucket), strings.TrimSpace(cfg.Region)
	if httpClient == nil {
		return nil, errors.New("objectstore: http client is required")
	}
	if cfg.Endpoint == "" || cfg.Bucket == "" {
		return nil, errors.New("objectstore: endpoint and bucket are required")
	}
	if Rules(cfg.Driver).KeysRequired && (cfg.AccessKey == "" || cfg.SecretKey == "") {
		return nil, gerror.Newf("objectstore: %s requires an access key and a secret key", cfg.Driver)
	}
	switch cfg.Driver {
	case "s3":
		return openAWS(ctx, cfg, httpClient, false)
	case "us3":
		return openAWS(ctx, cfg, httpClient, true)
	case "minio":
		return openMinio(cfg, httpClient)
	case "oss":
		return openOSS(cfg, httpClient)
	case "cos":
		return openCOS(cfg, httpClient)
	default:
		return nil, ErrUnsupportedDriver
	}
}
