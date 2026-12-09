package attachment

import (
	"context"
	"testing"
)

func TestBatchAttachmentSigningResolvesCredentialsOncePerStorageConfig(t *testing.T) {
	targets := []AttachmentSignTarget{
		{ID: 1, Driver: "s3", Expires: 300, Locator: testRemoteAttachmentLocator("s3", "one.png")},
		{ID: 2, Driver: "s3", Expires: 300, Locator: testRemoteAttachmentLocator("s3", "two.png")},
		{ID: 3, Driver: "minio", Expires: 300, Locator: testRemoteAttachmentLocator("minio", "three.png")},
	}
	credentialCalls := map[string]int{}
	urls, err := signAttachmentSignTargets(context.Background(), "tenant-a", targets, func(_ context.Context, locator AttachmentObjectLocator) (storageCredentials, error) {
		credentialCalls[locator.CredentialRef]++
		return storageCredentials{AccessKey: "AK", SecretKey: "SK"}, nil
	})
	if err != nil {
		t.Fatalf("batch sign attachments: %v", err)
	}
	if len(urls) != len(targets) {
		t.Fatalf("signed URL count = %d, want %d", len(urls), len(targets))
	}
	if credentialCalls[StorageCredentialRef(11)] != 1 || credentialCalls[StorageCredentialRef(12)] != 1 {
		t.Fatalf("credential calls = %#v, want one call per storage config", credentialCalls)
	}
}

func testRemoteAttachmentLocator(driver, name string) AttachmentObjectLocator {
	return AttachmentObjectLocator{
		Version:       AttachmentLocatorVersion,
		Driver:        driver,
		Path:          "tenant-a/avatars/" + name,
		Endpoint:      "https://objects.example",
		Bucket:        "avatars",
		Region:        "ap-southeast-1",
		CredentialRef: testStorageRefs[driver],
	}
}

// 测试中 s3 与 minio 分别属于两套存储配置。
var testStorageRefs = map[string]string{"s3": StorageCredentialRef(11), "minio": StorageCredentialRef(12)}
