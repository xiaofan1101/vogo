package kms

import (
	"context"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	awscredentials "github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/credentials/stscreds"
	awskms "github.com/aws/aws-sdk-go-v2/service/kms"
	awstypes "github.com/aws/aws-sdk-go-v2/service/kms/types"
	awssts "github.com/aws/aws-sdk-go-v2/service/sts"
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
	awsCfg, err := loadAWSKMSConfig(ctx, config)
	if err != nil {
		return nil, err
	}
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

func loadAWSKMSConfig(ctx context.Context, config Config) (aws.Config, error) {
	loadOptions := []func(*awsconfig.LoadOptions) error{awsconfig.WithRegion(config.Region)}
	method := normalizedAuthMethod(config.AuthMethod)
	switch method {
	case "static":
		loadOptions = append(loadOptions, awsconfig.WithCredentialsProvider(awscredentials.NewStaticCredentialsProvider(
			config.Auth["accessKeyId"], config.Auth["secretAccessKey"], config.Auth["sessionToken"],
		)))
	case "profile":
		loadOptions = append(loadOptions, awsconfig.WithSharedConfigProfile(config.Auth["profile"]))
	}
	awsConfig, err := awsconfig.LoadDefaultConfig(ctx, loadOptions...)
	if err != nil {
		return aws.Config{}, err
	}
	switch method {
	case "web_identity":
		provider := stscreds.NewWebIdentityRoleProvider(
			awssts.NewFromConfig(awsConfig), config.Auth["roleArn"], stscreds.IdentityTokenFile(config.Auth["tokenFilePath"]),
			func(options *stscreds.WebIdentityRoleOptions) {
				options.RoleSessionName = config.Auth["roleSessionName"]
			},
		)
		awsConfig.Credentials = aws.NewCredentialsCache(provider)
	case "assume_role":
		provider := stscreds.NewAssumeRoleProvider(awssts.NewFromConfig(awsConfig), config.Auth["roleArn"], func(options *stscreds.AssumeRoleOptions) {
			options.RoleSessionName = config.Auth["roleSessionName"]
			if externalID := strings.TrimSpace(config.Auth["externalId"]); externalID != "" {
				options.ExternalID = aws.String(externalID)
			}
		})
		awsConfig.Credentials = aws.NewCredentialsCache(provider)
	}
	return awsConfig, nil
}

func encryptAWS(ctx context.Context, config Config, plaintext []byte) ([]byte, error) {
	awsCfg, err := loadAWSKMSConfig(ctx, config)
	if err != nil {
		return nil, err
	}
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
