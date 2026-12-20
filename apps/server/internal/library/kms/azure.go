package kms

import (
	"context"
	"net/url"
	"strings"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	"github.com/Azure/azure-sdk-for-go/sdk/security/keyvault/azkeys"
	"github.com/gogf/gf/v2/errors/gerror"
)

func validateAzureVaultURL(value string) error {
	parsed, err := url.Parse(strings.TrimSpace(value))
	if err != nil || parsed.Scheme != "https" || parsed.User != nil || parsed.Port() != "" ||
		(parsed.Path != "" && parsed.Path != "/") || parsed.RawQuery != "" || parsed.Fragment != "" {
		return gerror.New("Azure Key Vault URL must be an official absolute HTTPS vault URL")
	}
	host := strings.ToLower(parsed.Hostname())
	for _, suffix := range []string{".vault.azure.net", ".vault.azure.cn", ".vault.usgovcloudapi.net", ".vault.microsoftazure.de"} {
		if name := strings.TrimSuffix(host, suffix); name != host && validAzureVaultName(name) {
			return nil
		}
	}
	return gerror.New("Azure Key Vault URL must use an official Azure vault domain")
}

func validAzureVaultName(value string) bool {
	if value == "" || len(value) > 63 || strings.Contains(value, ".") || value[0] == '-' || value[len(value)-1] == '-' {
		return false
	}
	for _, character := range value {
		if (character < 'a' || character > 'z') && (character < '0' || character > '9') && character != '-' {
			return false
		}
	}
	return true
}

func decryptAzure(ctx context.Context, config Config, ciphertext []byte) ([]byte, error) {
	if config.VaultURL == "" || config.KeyID == "" {
		return nil, gerror.New("kms.vaultUrl and kms.keyId are required for Azure Key Vault")
	}
	credential, err := azureKMSCredential(config)
	if err != nil {
		return nil, err
	}
	client, err := azkeys.NewClient(config.VaultURL, credential, nil)
	if err != nil {
		return nil, err
	}
	algorithm := azkeys.EncryptionAlgorithmRSAOAEP256
	if config.Algorithm != "" {
		algorithm = azkeys.EncryptionAlgorithm(config.Algorithm)
	}
	result, err := client.Decrypt(ctx, config.KeyID, config.KeyVersion, azkeys.KeyOperationParameters{
		Algorithm: &algorithm,
		Value:     ciphertext,
	}, nil)
	if err != nil {
		return nil, err
	}
	return result.Result, nil
}

func azureKMSCredential(config Config) (azcore.TokenCredential, error) {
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

func encryptAzure(ctx context.Context, config Config, plaintext []byte) ([]byte, error) {
	credential, err := azureKMSCredential(config)
	if err != nil {
		return nil, err
	}
	client, err := azkeys.NewClient(config.VaultURL, credential, nil)
	if err != nil {
		return nil, err
	}
	algorithm := azkeys.EncryptionAlgorithmRSAOAEP256
	if config.Algorithm != "" {
		algorithm = azkeys.EncryptionAlgorithm(config.Algorithm)
	}
	result, err := client.Encrypt(ctx, config.KeyID, config.KeyVersion, azkeys.KeyOperationParameters{
		Algorithm: &algorithm,
		Value:     plaintext,
	}, nil)
	if err != nil {
		return nil, err
	}
	return result.Result, nil
}
