package objectstore

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/aliyun/alibabacloud-oss-go-sdk-v2/oss"
	osscredentials "github.com/aliyun/alibabacloud-oss-go-sdk-v2/oss/credentials"
)

// ossStore 用阿里云 OSS Go SDK v2 访问 OSS。SDK 默认用 V4 签名（需要地域）和「桶名.域名」的地址写法。
type ossStore struct {
	client *oss.Client
	bucket string
}

func openOSS(cfg Config, httpClient *http.Client) (Store, error) {
	config := oss.LoadDefaultConfig().
		WithCredentialsProvider(osscredentials.NewStaticCredentialsProvider(cfg.AccessKey, cfg.SecretKey)).
		WithRegion(cfg.Region).
		WithEndpoint(cfg.Endpoint).
		WithHttpClient(httpClient)
	return &ossStore{client: oss.NewClient(config), bucket: cfg.Bucket}, nil
}

func (s *ossStore) Put(ctx context.Context, key string, body io.ReadSeeker, size int64, contentType string) error {
	_, err := s.client.PutObject(ctx, &oss.PutObjectRequest{
		Bucket: oss.Ptr(s.bucket), Key: oss.Ptr(key), Body: body, ContentLength: oss.Ptr(size), ContentType: optionalString(contentType),
	})
	return ossError(err)
}

func (s *ossStore) Get(ctx context.Context, key string) (io.ReadCloser, int64, error) {
	result, err := s.client.GetObject(ctx, &oss.GetObjectRequest{Bucket: oss.Ptr(s.bucket), Key: oss.Ptr(key)})
	if err != nil {
		return nil, 0, ossError(err)
	}
	return result.Body, result.ContentLength, nil
}

func (s *ossStore) Head(ctx context.Context, key string) (int64, error) {
	result, err := s.client.HeadObject(ctx, &oss.HeadObjectRequest{Bucket: oss.Ptr(s.bucket), Key: oss.Ptr(key)})
	if err != nil {
		return 0, ossError(err)
	}
	return result.ContentLength, nil
}

func (s *ossStore) Delete(ctx context.Context, key string) error {
	_, err := s.client.DeleteObject(ctx, &oss.DeleteObjectRequest{Bucket: oss.Ptr(s.bucket), Key: oss.Ptr(key)})
	if err = ossError(err); errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

func (s *ossStore) PresignGet(ctx context.Context, key string, expires time.Duration, options PresignOptions) (string, error) {
	result, err := s.client.Presign(ctx, &oss.GetObjectRequest{
		Bucket: oss.Ptr(s.bucket), Key: oss.Ptr(key),
		ResponseContentDisposition: optionalString(options.ContentDisposition),
		ResponseContentType:        optionalString(options.ContentType),
	}, oss.PresignExpires(expires))
	if err != nil {
		return "", err
	}
	return result.URL, nil
}

func (s *ossStore) CreateMultipart(ctx context.Context, key, contentType string) (string, error) {
	result, err := s.client.InitiateMultipartUpload(ctx, &oss.InitiateMultipartUploadRequest{
		Bucket: oss.Ptr(s.bucket), Key: oss.Ptr(key), ContentType: optionalString(contentType),
	})
	if err != nil {
		return "", ossError(err)
	}
	return oss.ToString(result.UploadId), nil
}

func (s *ossStore) UploadPart(ctx context.Context, key, uploadID string, number int, body io.ReadSeeker, size int64) (string, error) {
	result, err := s.client.UploadPart(ctx, &oss.UploadPartRequest{
		Bucket: oss.Ptr(s.bucket), Key: oss.Ptr(key), UploadId: oss.Ptr(uploadID),
		PartNumber: int32(number), Body: body, ContentLength: oss.Ptr(size),
	})
	if err != nil {
		return "", ossError(err)
	}
	return oss.ToString(result.ETag), nil
}

func (s *ossStore) CompleteMultipart(ctx context.Context, key, uploadID string, parts []Part) error {
	completed := make([]oss.UploadPart, 0, len(parts))
	for _, part := range sortedParts(parts) {
		completed = append(completed, oss.UploadPart{PartNumber: int32(part.Number), ETag: oss.Ptr(part.ETag)})
	}
	_, err := s.client.CompleteMultipartUpload(ctx, &oss.CompleteMultipartUploadRequest{
		Bucket: oss.Ptr(s.bucket), Key: oss.Ptr(key), UploadId: oss.Ptr(uploadID),
		CompleteMultipartUpload: &oss.CompleteMultipartUpload{Parts: completed},
	})
	return ossError(err)
}

func (s *ossStore) AbortMultipart(ctx context.Context, key, uploadID string) error {
	_, err := s.client.AbortMultipartUpload(ctx, &oss.AbortMultipartUploadRequest{
		Bucket: oss.Ptr(s.bucket), Key: oss.Ptr(key), UploadId: oss.Ptr(uploadID),
	})
	if err = ossError(err); errors.Is(err, ErrUploadNotFound) {
		return nil
	}
	return err
}

// ossError 把 SDK 的错误转成 ErrNotFound、ErrUploadNotFound 或 ServiceError；网络错误原样返回。
func ossError(err error) error {
	if err == nil {
		return nil
	}
	var service *oss.ServiceError
	if !errors.As(err, &service) {
		return err
	}
	switch {
	case service.Code == "NoSuchUpload":
		return ErrUploadNotFound
	case service.Code == "NoSuchKey" || service.StatusCode == http.StatusNotFound:
		return ErrNotFound
	}
	return &ServiceError{Status: service.StatusCode, Code: service.Code, Message: service.Message}
}
