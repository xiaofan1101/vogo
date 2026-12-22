package objectstore

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// minioStore 用 minio-go 访问 MinIO：普通读写用 Client，分片上传用 Core 的单片接口（续传时自己管理分片）。
type minioStore struct {
	client *minio.Client
	core   minio.Core
	bucket string
}

// minioDefaultCredentials 是没填密钥时用的云服务器实例角色凭据，和 S3 共用 instanceRoleCredentials。minio-go 自带的
// IAM 凭据会先读 AWS_CONTAINER_*、AWS_WEB_IDENTITY_TOKEN_FILE 等环境变量，Server 不读环境变量，所以不用它。
var minioDefaultCredentials = sync.OnceValue(func() *credentials.Credentials {
	return credentials.New(&instanceRoleProvider{})
})

// instanceRoleProvider 把实例角色凭据交给 minio-go，到期前 5 分钟换新的。
type instanceRoleProvider struct {
	credentials.Expiry
}

// instanceRoleRefreshWindow 是凭据到期前提前换新的时间。
const instanceRoleRefreshWindow = 5 * time.Minute

func (p *instanceRoleProvider) RetrieveWithCredContext(cc *credentials.CredContext) (credentials.Value, error) {
	ctx := context.Background()
	if cc != nil && cc.Context != nil {
		ctx = cc.Context
	}
	value, err := instanceRoleCredentials().Retrieve(ctx)
	if err != nil {
		return credentials.Value{}, err
	}
	if value.CanExpire {
		p.SetExpiration(value.Expires, -instanceRoleRefreshWindow)
	}
	return credentials.Value{AccessKeyID: value.AccessKeyID, SecretAccessKey: value.SecretAccessKey, SessionToken: value.SessionToken,
		Expiration: value.Expires, SignerType: credentials.SignatureV4}, nil
}

func (p *instanceRoleProvider) Retrieve() (credentials.Value, error) {
	return p.RetrieveWithCredContext(nil)
}

// openMinio 建立 MinIO 客户端，地址写成「域名/桶名/对象键」。minio-go 只接受 Transport：出站客户端的拦截在 Transport 里，
// 整体超时由调用方的 ctx 控制。
func openMinio(cfg Config, httpClient *http.Client) (Store, error) {
	endpoint, err := url.Parse(cfg.Endpoint)
	if err != nil || endpoint.Host == "" {
		return nil, errors.New("objectstore: invalid MinIO endpoint")
	}
	creds := credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, "")
	if cfg.AccessKey == "" || cfg.SecretKey == "" {
		creds = minioDefaultCredentials()
	}
	transport := httpClient.Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	client, err := minio.New(endpoint.Host, &minio.Options{
		Creds: creds, Secure: endpoint.Scheme == "https", Region: cfg.Region,
		BucketLookup: minio.BucketLookupPath, Transport: transport,
	})
	if err != nil {
		return nil, err
	}
	return &minioStore{client: client, core: minio.Core{Client: client}, bucket: cfg.Bucket}, nil
}

func (s *minioStore) Put(ctx context.Context, key string, body io.ReadSeeker, size int64, contentType string) error {
	_, err := s.core.PutObject(ctx, s.bucket, key, body, size, "", "", minio.PutObjectOptions{ContentType: contentType})
	return minioError(err)
}

func (s *minioStore) Get(ctx context.Context, key string) (io.ReadCloser, int64, error) {
	body, info, _, err := s.core.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, 0, minioError(err)
	}
	return body, info.Size, nil
}

func (s *minioStore) Head(ctx context.Context, key string) (int64, error) {
	info, err := s.client.StatObject(ctx, s.bucket, key, minio.StatObjectOptions{})
	if err != nil {
		return 0, minioError(err)
	}
	return info.Size, nil
}

func (s *minioStore) Delete(ctx context.Context, key string) error {
	err := minioError(s.client.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{}))
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

func (s *minioStore) PresignGet(ctx context.Context, key string, expires time.Duration, options PresignOptions) (string, error) {
	params := url.Values{}
	if options.ContentDisposition != "" {
		params.Set("response-content-disposition", options.ContentDisposition)
	}
	if options.ContentType != "" {
		params.Set("response-content-type", options.ContentType)
	}
	signed, err := s.client.PresignedGetObject(ctx, s.bucket, key, expires, params)
	if err != nil {
		return "", err
	}
	return signed.String(), nil
}

func (s *minioStore) CreateMultipart(ctx context.Context, key, contentType string) (string, error) {
	uploadID, err := s.core.NewMultipartUpload(ctx, s.bucket, key, minio.PutObjectOptions{ContentType: contentType})
	return uploadID, minioError(err)
}

func (s *minioStore) UploadPart(ctx context.Context, key, uploadID string, number int, body io.ReadSeeker, size int64) (string, error) {
	part, err := s.core.PutObjectPart(ctx, s.bucket, key, uploadID, number, body, size, minio.PutObjectPartOptions{})
	if err != nil {
		return "", minioError(err)
	}
	return part.ETag, nil
}

func (s *minioStore) CompleteMultipart(ctx context.Context, key, uploadID string, parts []Part) error {
	completed := make([]minio.CompletePart, 0, len(parts))
	for _, part := range sortedParts(parts) {
		completed = append(completed, minio.CompletePart{PartNumber: part.Number, ETag: part.ETag})
	}
	_, err := s.core.CompleteMultipartUpload(ctx, s.bucket, key, uploadID, completed, minio.PutObjectOptions{})
	return minioError(err)
}

func (s *minioStore) AbortMultipart(ctx context.Context, key, uploadID string) error {
	err := minioError(s.core.AbortMultipartUpload(ctx, s.bucket, key, uploadID))
	if errors.Is(err, ErrUploadNotFound) {
		return nil
	}
	return err
}

// minioError 把 SDK 的错误转成 ErrNotFound、ErrUploadNotFound 或 ServiceError；网络错误原样返回。
func minioError(err error) error {
	if err == nil {
		return nil
	}
	response := minio.ToErrorResponse(err)
	switch {
	case response.Code == "NoSuchUpload":
		return ErrUploadNotFound
	case response.Code == "NoSuchKey" || response.Code == "NoSuchObject":
		return ErrNotFound
	case response.Code == "" && response.StatusCode == 0:
		return err
	case response.Code == "" && response.StatusCode == http.StatusNotFound:
		return ErrNotFound
	}
	return &ServiceError{Status: response.StatusCode, Code: response.Code, Message: response.Message}
}
