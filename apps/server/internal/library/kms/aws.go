package kms

import (
	"context"
	"strings"
	"sync"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials/ec2rolecreds"
	"github.com/aws/aws-sdk-go-v2/feature/ec2/imds"
	awskms "github.com/aws/aws-sdk-go-v2/service/kms"
	awstypes "github.com/aws/aws-sdk-go-v2/service/kms/types"
)

// AWSRegionFromARN 从 AWS KMS 密钥 ARN（arn:aws:kms:<region>:<account>:key/<id>）取出区域；不是 ARN 返回空。
func AWSRegionFromARN(keyID string) string {
	parts := strings.Split(keyID, ":")
	if len(parts) < 6 || parts[0] != "arn" || parts[2] != "kms" {
		return ""
	}
	return parts[3]
}

func decryptAWS(ctx context.Context, config Config, ciphertext []byte) ([]byte, error) {
	awsCfg := loadAWSKMSConfig(config)
	client := awskms.NewFromConfig(awsCfg, func(options *awskms.Options) {
		if config.Endpoint != "" {
			options.BaseEndpoint = aws.String(config.Endpoint)
		}
	})
	input := &awskms.DecryptInput{CiphertextBlob: ciphertext}
	if config.KeyID != "" {
		input.KeyId = aws.String(config.KeyID)
	}
	if config.Algorithm != "" {
		input.EncryptionAlgorithm = awstypes.EncryptionAlgorithmSpec(config.Algorithm)
	}
	result, err := client.Decrypt(ctx, input)
	if err != nil {
		return nil, err
	}
	return result.Plaintext, nil
}

// awsInstanceMetadataEndpoint 是 EC2 实例元数据服务的固定地址。
const awsInstanceMetadataEndpoint = "http://169.254.169.254"

// awsInstanceRoleCredentials 是云服务器实例角色凭据：只从实例元数据服务取，不读环境变量和本机凭据文件
// （Server 的生产启动项只在运行时挂载的 config.yaml，见后端开发规范）。全进程共用一份，临时凭据快过期时自动换新。
var awsInstanceRoleCredentials = sync.OnceValue(func() aws.CredentialsProvider {
	client := imds.New(imds.Options{ClientEnableState: imds.ClientEnabled, Endpoint: awsInstanceMetadataEndpoint})
	return aws.NewCredentialsCache(ec2rolecreds.New(func(options *ec2rolecreds.Options) { options.Client = client }))
})

// loadAWSKMSConfig 用实例角色访问 AWS KMS；区域没填时从密钥 ARN 里取。
func loadAWSKMSConfig(config Config) aws.Config {
	region := config.Region
	if region == "" {
		region = AWSRegionFromARN(config.KeyID)
	}
	return aws.Config{Region: region, Credentials: awsInstanceRoleCredentials()}
}

func encryptAWS(ctx context.Context, config Config, plaintext []byte) ([]byte, error) {
	awsCfg := loadAWSKMSConfig(config)
	client := awskms.NewFromConfig(awsCfg, func(options *awskms.Options) {
		if config.Endpoint != "" {
			options.BaseEndpoint = aws.String(config.Endpoint)
		}
	})
	result, err := client.Encrypt(ctx, &awskms.EncryptInput{KeyId: aws.String(config.KeyID), Plaintext: plaintext})
	if err != nil {
		return nil, err
	}
	return result.CiphertextBlob, nil
}
