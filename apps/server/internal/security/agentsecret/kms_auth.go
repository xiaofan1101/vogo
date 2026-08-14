package agentsecret

import (
	"context"
	"net/url"
	"strconv"
	"strings"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	aliyuncredentials "github.com/aliyun/credentials-go/credentials"
	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	awscredentials "github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/credentials/stscreds"
	awssts "github.com/aws/aws-sdk-go-v2/service/sts"
	huaweiauth "github.com/huaweicloud/huaweicloud-sdk-go-v3/core/auth"
	huaweiprovider "github.com/huaweicloud/huaweicloud-sdk-go-v3/core/auth/provider"
	tencentcommon "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common"
	"google.golang.org/api/option"
)

func loadAWSKMSConfig(ctx context.Context, config KMSConfig) (aws.Config, error) {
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

func gcpKMSClientOptions(config KMSConfig) []option.ClientOption {
	options := make([]option.ClientOption, 0, 2)
	if config.Endpoint != "" {
		options = append(options, option.WithEndpoint(config.Endpoint))
	}
	if normalizedAuthMethod(config.AuthMethod) == "credentials_json" {
		options = append(options, option.WithCredentialsJSON([]byte(config.Auth["credentialsJson"])))
	}
	return options
}

func azureKMSCredential(config KMSConfig) (azcore.TokenCredential, error) {
	switch normalizedAuthMethod(config.AuthMethod) {
	case "client_secret":
		return azidentity.NewClientSecretCredential(config.Auth["tenantId"], config.Auth["clientId"], config.Auth["clientSecret"], nil)
	case "client_certificate":
		certificates, privateKey, err := azidentity.ParseCertificates([]byte(config.Auth["certificatePem"]), []byte(config.Auth["certificatePassword"]))
		if err != nil {
			return nil, err
		}
		return azidentity.NewClientCertificateCredential(config.Auth["tenantId"], config.Auth["clientId"], certificates, privateKey, nil)
	case "workload_identity":
		return azidentity.NewWorkloadIdentityCredential(&azidentity.WorkloadIdentityCredentialOptions{
			TenantID: config.Auth["tenantId"], ClientID: config.Auth["clientId"], TokenFilePath: config.Auth["tokenFilePath"],
		})
	case "managed_identity":
		options := &azidentity.ManagedIdentityCredentialOptions{}
		if clientID := strings.TrimSpace(config.Auth["clientId"]); clientID != "" {
			options.ID = azidentity.ClientID(clientID)
		}
		return azidentity.NewManagedIdentityCredential(options)
	case "azure_cli":
		return azidentity.NewAzureCLICredential(&azidentity.AzureCLICredentialOptions{TenantID: config.Auth["tenantId"]})
	case "azure_developer_cli":
		return azidentity.NewAzureDeveloperCLICredential(&azidentity.AzureDeveloperCLICredentialOptions{TenantID: config.Auth["tenantId"]})
	case "azure_powershell":
		return azidentity.NewAzurePowerShellCredential(&azidentity.AzurePowerShellCredentialOptions{TenantID: config.Auth["tenantId"]})
	default:
		return azidentity.NewDefaultAzureCredential(nil)
	}
}

func alibabaKMSCredential(config KMSConfig) (aliyuncredentials.Credential, error) {
	method := normalizedAuthMethod(config.AuthMethod)
	if method == "default" {
		return aliyuncredentials.NewCredential(nil)
	}
	credentialConfig := (&aliyuncredentials.Config{}).SetType(method)
	setAlibabaString(credentialConfig.SetAccessKeyId, config.Auth["accessKeyId"])
	setAlibabaString(credentialConfig.SetAccessKeySecret, config.Auth["accessKeySecret"])
	setAlibabaString(credentialConfig.SetSecurityToken, config.Auth["securityToken"])
	setAlibabaString(credentialConfig.SetRoleArn, config.Auth["roleArn"])
	setAlibabaString(credentialConfig.SetRoleSessionName, config.Auth["roleSessionName"])
	setAlibabaString(credentialConfig.SetExternalId, config.Auth["externalId"])
	setAlibabaString(credentialConfig.SetOIDCProviderArn, config.Auth["oidcProviderArn"])
	setAlibabaString(credentialConfig.SetOIDCTokenFilePath, config.Auth["oidcTokenFilePath"])
	setAlibabaString(credentialConfig.SetRoleName, config.Auth["roleName"])
	setAlibabaString(credentialConfig.SetURLCredential, config.Auth["credentialsUri"])
	setAlibabaString(credentialConfig.SetSTSEndpoint, endpointHost(config.Auth["stsEndpoint"]))
	if duration := parsePositiveInt(config.Auth["durationSeconds"]); duration > 0 {
		credentialConfig.SetRoleSessionExpiration(duration)
	}
	return aliyuncredentials.NewCredential(credentialConfig)
}

func tencentKMSCredential(config KMSConfig) (tencentcommon.CredentialIface, error) {
	switch normalizedAuthMethod(config.AuthMethod) {
	case "static":
		if token := config.Auth["token"]; token != "" {
			return tencentcommon.NewTokenCredential(config.Auth["secretId"], config.Auth["secretKey"], token), nil
		}
		return tencentcommon.NewCredential(config.Auth["secretId"], config.Auth["secretKey"]), nil
	case "profile":
		return tencentcommon.DefaultProfileProvider().GetCredential()
	case "cvm_role":
		return tencentcommon.NewCvmRoleProvider(config.Auth["roleName"]).GetCredential()
	case "role_arn":
		duration := int64(parsePositiveInt(config.Auth["durationSeconds"]))
		if duration == 0 {
			duration = 7200
		}
		provider := tencentcommon.NewRoleArnProvider(config.Auth["secretId"], config.Auth["secretKey"], config.Auth["roleArn"], config.Auth["roleSessionName"], duration)
		if endpoint := endpointHost(config.Auth["stsEndpoint"]); endpoint != "" {
			provider.Endpoint = endpoint
		}
		return provider.GetCredential()
	case "oidc_role_arn":
		duration := int64(parsePositiveInt(config.Auth["durationSeconds"]))
		if duration == 0 {
			duration = 7200
		}
		provider := tencentcommon.NewOIDCRoleArnProvider(config.Region, config.Auth["providerId"], config.Auth["webIdentityToken"], config.Auth["roleArn"], config.Auth["roleSessionName"], duration)
		if endpoint := endpointHost(config.Auth["stsEndpoint"]); endpoint != "" {
			provider.Endpoint = endpoint
		}
		return provider.GetCredential()
	default:
		return tencentcommon.DefaultProviderChain().GetCredential()
	}
}

func huaweiKMSCredential(config KMSConfig) (huaweiauth.ICredential, error) {
	switch normalizedAuthMethod(config.AuthMethod) {
	case "static":
		builder := huaweiauth.NewBasicCredentialsBuilder().WithAk(config.Auth["accessKey"]).WithSk(config.Auth["secretKey"])
		if token := config.Auth["securityToken"]; token != "" {
			builder.WithSecurityToken(token)
		}
		if projectID := config.Auth["projectId"]; projectID != "" {
			builder.WithProjectId(projectID)
		}
		return builder.SafeBuild()
	case "profile":
		return huaweiprovider.BasicCredentialProfileProvider().GetCredentials()
	case "metadata":
		return huaweiprovider.BasicCredentialMetadataProvider().GetCredentials()
	case "pod_identity":
		return huaweiprovider.BasicCredentialPodIdentityProvider().GetCredentials()
	default:
		return huaweiprovider.BasicCredentialProviderChain().GetCredentials()
	}
}

func normalizedAuthMethod(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return "default"
	}
	return value
}

func parsePositiveInt(value string) int {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || parsed <= 0 {
		return 0
	}
	return parsed
}

func setAlibabaString(setter func(string) *aliyuncredentials.Config, value string) {
	if value != "" {
		setter(value)
	}
}

func endpointHost(value string) string {
	parsed, err := url.Parse(strings.TrimSpace(value))
	if err != nil || parsed.Host == "" {
		return strings.TrimSpace(value)
	}
	return parsed.Host
}
