package objectstore

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awshttp "github.com/aws/aws-sdk-go-v2/aws/transport/http"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/credentials/ec2rolecreds"
	"github.com/aws/aws-sdk-go-v2/feature/ec2/imds"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
)

// awsStore 用 aws-sdk-go-v2 访问 AWS S3 和 UCloud US3 的 S3 兼容网关。
type awsStore struct {
	client  *s3.Client
	presign *s3.PresignClient
	bucket  string
}

// instanceMetadataEndpoint 是云服务器实例元数据服务的地址（AWS 和兼容它的云厂商都用这个链路本地地址）。
const instanceMetadataEndpoint = "http://169.254.169.254"

// instanceRoleCredentials 是没填访问密钥时用的云服务器实例角色凭据（从实例元数据服务取），S3 和 MinIO 共用一份，
// 由 SDK 缓存、到期前刷新。只用实例角色，不读环境变量和 ~/.aws 共享配置（Server 不读环境变量）：元数据客户端显式给出
// 地址和开启状态，SDK 就不再看 AWS_EC2_METADATA_* 这些环境变量。容器任务角色、EKS 的 IRSA 要靠环境变量传入，不支持。
// 取凭证用 SDK 自己的 HTTP 客户端：实例元数据地址是链路本地地址，出站客户端会拦掉。
var instanceRoleCredentials = sync.OnceValue(func() aws.CredentialsProvider {
	client := imds.New(imds.Options{ClientEnableState: imds.ClientEnabled, Endpoint: instanceMetadataEndpoint})
	return aws.NewCredentialsCache(ec2rolecreds.New(func(options *ec2rolecreds.Options) { options.Client = client }))
})

// openAWS 建立 S3 客户端。pathStyle 为 true 时地址写成「域名/桶名/对象键」（US3 各地域的 HTTPS 都支持这种写法）。
// 校验和只在接口要求时计算：SDK 默认给上传加 CRC32 尾部校验，S3 兼容的存储大多不支持。
func openAWS(ctx context.Context, cfg Config, httpClient *http.Client, pathStyle bool) (Store, error) {
	var provider aws.CredentialsProvider = credentials.NewStaticCredentialsProvider(cfg.AccessKey, cfg.SecretKey, "")
	if cfg.AccessKey == "" || cfg.SecretKey == "" {
		provider = instanceRoleCredentials()
	}
	region := cfg.Region
	if region == "" {
		region = "us-east-1"
	}
	client := s3.New(s3.Options{
		Region:                     region,
		Credentials:                provider,
		BaseEndpoint:               aws.String(cfg.Endpoint),
		UsePathStyle:               pathStyle,
		HTTPClient:                 httpClient,
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
		ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired,
	})
	return &awsStore{client: client, presign: s3.NewPresignClient(client), bucket: cfg.Bucket}, nil
}

func (s *awsStore) Put(ctx context.Context, key string, body io.ReadSeeker, size int64, contentType string) error {
	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(s.bucket), Key: aws.String(key), Body: body, ContentLength: aws.Int64(size), ContentType: optionalString(contentType),
	})
	return awsError(err)
}

func (s *awsStore) Get(ctx context.Context, key string) (io.ReadCloser, int64, error) {
	output, err := s.client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)})
	if err != nil {
		return nil, 0, awsError(err)
	}
	return output.Body, aws.ToInt64(output.ContentLength), nil
}

func (s *awsStore) Head(ctx context.Context, key string) (int64, error) {
	output, err := s.client.HeadObject(ctx, &s3.HeadObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)})
	if err != nil {
		return 0, awsError(err)
	}
	return aws.ToInt64(output.ContentLength), nil
}

func (s *awsStore) Delete(ctx context.Context, key string) error {
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)})
	if err = awsError(err); errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

func (s *awsStore) PresignGet(ctx context.Context, key string, expires time.Duration, options PresignOptions) (string, error) {
	request, err := s.presign.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.bucket), Key: aws.String(key),
		ResponseContentDisposition: optionalString(options.ContentDisposition),
		ResponseContentType:        optionalString(options.ContentType),
	}, s3.WithPresignExpires(expires))
	if err != nil {
		return "", err
	}
	return request.URL, nil
}

func (s *awsStore) CreateMultipart(ctx context.Context, key, contentType string) (string, error) {
	output, err := s.client.CreateMultipartUpload(ctx, &s3.CreateMultipartUploadInput{
		Bucket: aws.String(s.bucket), Key: aws.String(key), ContentType: optionalString(contentType),
	})
	if err != nil {
		return "", awsError(err)
	}
	return aws.ToString(output.UploadId), nil
}

func (s *awsStore) UploadPart(ctx context.Context, key, uploadID string, number int, body io.ReadSeeker, size int64) (string, error) {
	output, err := s.client.UploadPart(ctx, &s3.UploadPartInput{
		Bucket: aws.String(s.bucket), Key: aws.String(key), UploadId: aws.String(uploadID),
		PartNumber: aws.Int32(int32(number)), Body: body, ContentLength: aws.Int64(size),
	})
	if err != nil {
		return "", awsError(err)
	}
	return aws.ToString(output.ETag), nil
}

func (s *awsStore) CompleteMultipart(ctx context.Context, key, uploadID string, parts []Part) error {
	completed := make([]types.CompletedPart, 0, len(parts))
	for _, part := range sortedParts(parts) {
		completed = append(completed, types.CompletedPart{PartNumber: aws.Int32(int32(part.Number)), ETag: aws.String(part.ETag)})
	}
	_, err := s.client.CompleteMultipartUpload(ctx, &s3.CompleteMultipartUploadInput{
		Bucket: aws.String(s.bucket), Key: aws.String(key), UploadId: aws.String(uploadID),
		MultipartUpload: &types.CompletedMultipartUpload{Parts: completed},
	})
	return awsError(err)
}

func (s *awsStore) AbortMultipart(ctx context.Context, key, uploadID string) error {
	_, err := s.client.AbortMultipartUpload(ctx, &s3.AbortMultipartUploadInput{
		Bucket: aws.String(s.bucket), Key: aws.String(key), UploadId: aws.String(uploadID),
	})
	if err = awsError(err); errors.Is(err, ErrUploadNotFound) || errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

// awsError 把 SDK 的错误转成 ErrNotFound、ErrUploadNotFound 或带状态码和错误码的 ServiceError；网络错误原样返回。
func awsError(err error) error {
	if err == nil {
		return nil
	}
	var (
		noSuchUpload *types.NoSuchUpload
		noSuchKey    *types.NoSuchKey
		notFound     *types.NotFound
		response     *awshttp.ResponseError
		apiError     smithy.APIError
	)
	switch {
	case errors.As(err, &noSuchUpload):
		return ErrUploadNotFound
	case errors.As(err, &noSuchKey), errors.As(err, &notFound):
		return ErrNotFound
	}
	status := 0
	if errors.As(err, &response) {
		status = response.HTTPStatusCode()
	}
	if errors.As(err, &apiError) {
		switch apiError.ErrorCode() {
		case "NoSuchUpload":
			return ErrUploadNotFound
		case "NoSuchKey", "NotFound":
			return ErrNotFound
		}
		return &ServiceError{Status: status, Code: apiError.ErrorCode(), Message: apiError.ErrorMessage()}
	}
	if status == http.StatusNotFound {
		return ErrNotFound
	}
	if status != 0 {
		return &ServiceError{Status: status}
	}
	return err
}

func optionalString(value string) *string {
	if value == "" {
		return nil
	}
	return aws.String(value)
}

// sortedParts 按编号排序：完成分片上传要求按编号升序列出。
func sortedParts(parts []Part) []Part {
	sorted := slices.Clone(parts)
	slices.SortFunc(sorted, func(a, b Part) int { return a.Number - b.Number })
	return sorted
}
