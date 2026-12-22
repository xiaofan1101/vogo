package objectstore

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/tencentyun/cos-go-sdk-v5"
)

// cosStore 用腾讯云 COS Go SDK v5 访问 COS。COS 2024 年起新建的桶只接受「桶名.域名」的地址写法，
// SDK 按存储桶地址（BucketURL）发请求。
type cosStore struct {
	client    *cos.Client
	accessKey string
	secretKey string
}

// openCOS 建立 COS 客户端：存储桶地址由 Endpoint（地域地址，例如 https://cos.ap-guangzhou.myqcloud.com）前面加桶名得到。
// SDK 的签名 Transport 包在出站客户端的 Transport 外面，请求仍经过出站拦截。
func openCOS(cfg Config, httpClient *http.Client) (Store, error) {
	endpoint, err := url.Parse(cfg.Endpoint)
	if err != nil || endpoint.Host == "" {
		return nil, errors.New("objectstore: invalid COS endpoint")
	}
	bucketURL := &url.URL{Scheme: endpoint.Scheme, Host: cfg.Bucket + "." + endpoint.Host}
	transport := httpClient.Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	client := cos.NewClient(&cos.BaseURL{BucketURL: bucketURL}, &http.Client{
		Timeout:       httpClient.Timeout,
		CheckRedirect: httpClient.CheckRedirect,
		Transport:     &cos.AuthorizationTransport{SecretID: cfg.AccessKey, SecretKey: cfg.SecretKey, Transport: transport},
	})
	return &cosStore{client: client, accessKey: cfg.AccessKey, secretKey: cfg.SecretKey}, nil
}

func (s *cosStore) Put(ctx context.Context, key string, body io.ReadSeeker, size int64, contentType string) error {
	_, err := s.client.Object.Put(ctx, key, body, &cos.ObjectPutOptions{
		ObjectPutHeaderOptions: &cos.ObjectPutHeaderOptions{ContentType: contentType, ContentLength: size},
	})
	return cosError(err)
}

func (s *cosStore) Get(ctx context.Context, key string) (io.ReadCloser, int64, error) {
	response, err := s.client.Object.Get(ctx, key, nil)
	if err != nil {
		return nil, 0, cosError(err)
	}
	return response.Body, response.ContentLength, nil
}

func (s *cosStore) Head(ctx context.Context, key string) (int64, error) {
	response, err := s.client.Object.Head(ctx, key, nil)
	if err != nil {
		return 0, cosError(err)
	}
	return response.ContentLength, nil
}

func (s *cosStore) Delete(ctx context.Context, key string) error {
	_, err := s.client.Object.Delete(ctx, key)
	if err = cosError(err); errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

func (s *cosStore) PresignGet(ctx context.Context, key string, expires time.Duration, options PresignOptions) (string, error) {
	query := url.Values{}
	if options.ContentDisposition != "" {
		query.Set("response-content-disposition", options.ContentDisposition)
	}
	if options.ContentType != "" {
		query.Set("response-content-type", options.ContentType)
	}
	signed, err := s.client.Object.GetPresignedURL(ctx, http.MethodGet, key, s.accessKey, s.secretKey, expires, &cos.PresignedURLOptions{Query: &query})
	if err != nil {
		return "", err
	}
	return signed.String(), nil
}

func (s *cosStore) CreateMultipart(ctx context.Context, key, contentType string) (string, error) {
	result, _, err := s.client.Object.InitiateMultipartUpload(ctx, key, &cos.InitiateMultipartUploadOptions{
		ObjectPutHeaderOptions: &cos.ObjectPutHeaderOptions{ContentType: contentType},
	})
	if err != nil {
		return "", cosError(err)
	}
	return result.UploadID, nil
}

func (s *cosStore) UploadPart(ctx context.Context, key, uploadID string, number int, body io.ReadSeeker, size int64) (string, error) {
	response, err := s.client.Object.UploadPart(ctx, key, uploadID, number, body, &cos.ObjectUploadPartOptions{ContentLength: size})
	if err != nil {
		return "", cosError(err)
	}
	return response.Header.Get("ETag"), nil
}

func (s *cosStore) CompleteMultipart(ctx context.Context, key, uploadID string, parts []Part) error {
	completed := make([]cos.Object, 0, len(parts))
	for _, part := range sortedParts(parts) {
		completed = append(completed, cos.Object{PartNumber: part.Number, ETag: part.ETag})
	}
	_, _, err := s.client.Object.CompleteMultipartUpload(ctx, key, uploadID, &cos.CompleteMultipartUploadOptions{Parts: completed})
	return cosError(err)
}

func (s *cosStore) AbortMultipart(ctx context.Context, key, uploadID string) error {
	_, err := s.client.Object.AbortMultipartUpload(ctx, key, uploadID)
	if err = cosError(err); errors.Is(err, ErrUploadNotFound) {
		return nil
	}
	return err
}

// cosError 把 SDK 的错误转成 ErrNotFound、ErrUploadNotFound 或 ServiceError；网络错误原样返回。
func cosError(err error) error {
	if err == nil {
		return nil
	}
	response, ok := cos.IsCOSError(err)
	if !ok {
		if cos.IsNotFoundError(err) {
			return ErrNotFound
		}
		return err
	}
	status := 0
	if response.Response != nil {
		status = response.Response.StatusCode
	}
	switch {
	case response.Code == "NoSuchUpload":
		return ErrUploadNotFound
	case response.Code == "NoSuchKey" || status == http.StatusNotFound:
		return ErrNotFound
	}
	return &ServiceError{Status: status, Code: response.Code, Message: response.Message}
}
