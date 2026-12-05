package system

import (
	"context"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"vogo/internal/inputerror"
)

// PresignObjectDownloadURL 为私有对象签一个限时下载地址（s3、minio 用 SigV4 查询串签名，oss 用 OSS 查询串签名，
// 有效期按附件下载的同一规则收敛：默认 300 秒，最长 3600 秒），要求对象存储按附件下载并使用 fileName 作为文件名，
// 内容类型固定为 application/octet-stream：浏览器直接打开这个地址时只会下载，不会显示或执行文件内容。
func PresignObjectDownloadURL(driver, endpoint, bucket, key, region, accessKey, secretKey, fileName string, expires int64, now time.Time) (string, error) {
	response := url.Values{
		"response-content-disposition": {mime.FormatMediaType(attachmentDispositionDownload, map[string]string{"filename": fileName})},
		"response-content-type":        {attachmentDownloadContentType},
	}
	expires = normalizeAttachmentSignExpires(expires)
	switch strings.ToLower(strings.TrimSpace(driver)) {
	case "s3", "minio":
		return buildS3PresignedGetURLWithResponse(endpoint, bucket, key, region, accessKey, secretKey, "", response, expires, now)
	case "oss":
		return buildOssPresignedGetURLWithResponse(endpoint, bucket, key, accessKey, secretKey, response, expires, now)
	default:
		return "", inputerror.Internal("storage.driver_sign_unsupported")
	}
}

// SignS3RequestWithPayloadSHA256 用调用方已算好的请求体 SHA-256（十六进制）签名，供流式上传大文件：
// 先单独读一遍文件算摘要，上传时直接以文件为请求体，不把整个文件读进内存。
func SignS3RequestWithPayloadSHA256(req *http.Request, payloadSHA256, region, accessKey, secretKey string, now time.Time) {
	signS3RequestWithPayloadHash(req, payloadSHA256, region, accessKey, secretKey, "", now)
}

// DeletePrivateObject 删除备份类私有对象：s3、minio 用 SigV4 签名，oss 用 OSS 签名；对象已不存在视为删除成功。
func DeletePrivateObject(ctx context.Context, driver, endpoint, bucket, key, region, accessKey, secretKey string) error {
	endpoint = strings.TrimRight(strings.TrimSpace(endpoint), "/")
	if err := ValidateRemoteDeleteTarget(endpoint, bucket, key); err != nil {
		return err
	}
	switch strings.ToLower(strings.TrimSpace(driver)) {
	case "s3", "minio":
		return executeS3Delete(ctx, endpoint, bucket, region, key, s3Credentials{AccessKey: accessKey, SecretKey: secretKey})
	case "oss":
		return executeOssDelete(ctx, endpoint, bucket, key, accessKey, secretKey)
	default:
		return inputerror.Internal("storage.driver_delete_unsupported")
	}
}
