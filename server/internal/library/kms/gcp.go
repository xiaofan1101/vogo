package kms

import (
	"context"
	"net"

	"github.com/gogf/gf/v2/errors/gerror"

	gcpkms "cloud.google.com/go/kms/apiv1"
	"cloud.google.com/go/kms/apiv1/kmspb"
	"golang.org/x/oauth2/google"
	"google.golang.org/api/option"
)

func decryptGCP(ctx context.Context, config Config, ciphertext []byte) ([]byte, error) {
	if config.KeyID == "" {
		return nil, gerror.New("kms.keyId must contain the Google Cloud KMS CryptoKey resource name")
	}
	clientOptions := gcpKMSClientOptions(config)
	client, err := gcpkms.NewKeyManagementClient(ctx, clientOptions...)
	if err != nil {
		return nil, err
	}
	defer client.Close()
	result, err := client.Decrypt(ctx, &kmspb.DecryptRequest{Name: config.KeyID, Ciphertext: ciphertext})
	if err != nil {
		return nil, err
	}
	return result.Plaintext, nil
}

// gcpKMSClientOptions 用云服务器实例的服务账号访问 Cloud KMS：令牌只从 GCE 元数据服务取，不读
// GOOGLE_APPLICATION_CREDENTIALS 等环境变量和本机 gcloud 登录。
func gcpKMSClientOptions(config Config) []option.ClientOption {
	options := []option.ClientOption{option.WithTokenSource(google.ComputeTokenSource("", gcpCloudPlatformScope))}
	if config.Endpoint != "" {
		options = append(options, option.WithEndpoint(gcpGRPCEndpoint(config.Endpoint)))
	}
	return options
}

// gcpCloudPlatformScope 是访问 Cloud KMS 用的 OAuth 范围。
const gcpCloudPlatformScope = "https://www.googleapis.com/auth/cloud-platform"

func encryptGCP(ctx context.Context, config Config, plaintext []byte) ([]byte, error) {
	client, err := gcpkms.NewKeyManagementClient(ctx, gcpKMSClientOptions(config)...)
	if err != nil {
		return nil, err
	}
	defer client.Close()
	result, err := client.Encrypt(ctx, &kmspb.EncryptRequest{Name: config.KeyID, Plaintext: plaintext})
	if err != nil {
		return nil, err
	}
	return result.Ciphertext, nil
}

// gcpGRPCEndpoint 把配置里的 https 地址换成 gRPC 要的「主机:端口」。Google Cloud KMS 客户端走 gRPC，
// 整段 https:// 地址会被原样当成拨号目标，连不上；没写端口时用 443。
func gcpGRPCEndpoint(endpoint string) string {
	host := endpointHost(endpoint)
	if _, _, err := net.SplitHostPort(host); err == nil {
		return host
	}
	return net.JoinHostPort(host, "443")
}
