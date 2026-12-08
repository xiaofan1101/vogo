package kms

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	gcpkms "cloud.google.com/go/kms/apiv1"
	"cloud.google.com/go/kms/apiv1/kmspb"
	"google.golang.org/api/option"
)

func validateGCPServiceAccountCredentials(value string) error {
	var credentials struct {
		Type        string `json:"type"`
		ClientEmail string `json:"client_email"`
		PrivateKey  string `json:"private_key"`
		TokenURI    string `json:"token_uri"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(value)), &credentials); err != nil {
		return fmt.Errorf("Google Cloud KMS credentialsJson must be valid JSON")
	}
	if credentials.Type != "service_account" || strings.TrimSpace(credentials.ClientEmail) == "" ||
		strings.TrimSpace(credentials.PrivateKey) == "" || credentials.TokenURI != "https://oauth2.googleapis.com/token" {
		return fmt.Errorf("Google Cloud KMS credentialsJson must contain explicit service-account credentials with the standard token URI")
	}
	return nil
}

func decryptGCP(ctx context.Context, config Config, ciphertext []byte) ([]byte, error) {
	if config.KeyID == "" {
		return nil, fmt.Errorf("kms.keyId must contain the Google Cloud KMS CryptoKey resource name")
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

func gcpKMSClientOptions(config Config) []option.ClientOption {
	options := make([]option.ClientOption, 0, 2)
	if config.Endpoint != "" {
		options = append(options, option.WithEndpoint(config.Endpoint))
	}
	if normalizedAuthMethod(config.AuthMethod) == "credentials_json" {
		options = append(options, option.WithCredentialsJSON([]byte(config.Auth["credentialsJson"])))
	}
	return options
}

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
