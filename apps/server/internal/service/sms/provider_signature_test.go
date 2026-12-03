package sms

import (
	"encoding/hex"
	"testing"
)

// 阿里云 V3 签名对照官方文档「固定参数示例」：
// https://help.aliyun.com/zh/sdk/product-overview/v3-request-structure-and-signature
func TestACS3SignatureMatchesAliyunOfficialExample(t *testing.T) {
	request := acs3Request{
		Method: "POST",
		Host:   "ecs.cn-shanghai.aliyuncs.com",
		Path:   "/",
		Query: map[string]string{
			"ImageId":  "win2019_1809_x64_dtc_zh-cn_40G_alibase_20230811.vhd",
			"RegionId": "cn-shanghai",
		},
		Headers: map[string]string{
			"x-acs-action":          "RunInstances",
			"x-acs-version":         "2014-05-26",
			"x-acs-date":            "2023-10-26T10:22:32Z",
			"x-acs-signature-nonce": "3156853299f313e23d1673dc12e1703d",
		},
	}.withContentHash()

	canonical, signedHeaders := acs3CanonicalRequest(request)
	wantCanonical := "POST\n" +
		"/\n" +
		"ImageId=win2019_1809_x64_dtc_zh-cn_40G_alibase_20230811.vhd&RegionId=cn-shanghai\n" +
		"host:ecs.cn-shanghai.aliyuncs.com\n" +
		"x-acs-action:RunInstances\n" +
		"x-acs-content-sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855\n" +
		"x-acs-date:2023-10-26T10:22:32Z\n" +
		"x-acs-signature-nonce:3156853299f313e23d1673dc12e1703d\n" +
		"x-acs-version:2014-05-26\n" +
		"\n" +
		"host;x-acs-action;x-acs-content-sha256;x-acs-date;x-acs-signature-nonce;x-acs-version\n" +
		"e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	if canonical != wantCanonical {
		t.Fatalf("canonical request = %q, want %q", canonical, wantCanonical)
	}
	if signedHeaders != "host;x-acs-action;x-acs-content-sha256;x-acs-date;x-acs-signature-nonce;x-acs-version" {
		t.Fatalf("signed headers = %q", signedHeaders)
	}
	if hashed := sha256Hex([]byte(canonical)); hashed != "7ea06492da5221eba5297e897ce16e55f964061054b7695beedaac1145b1e259" {
		t.Fatalf("hashed canonical request = %s", hashed)
	}
	want := "ACS3-HMAC-SHA256 Credential=YourAccessKeyId," +
		"SignedHeaders=host;x-acs-action;x-acs-content-sha256;x-acs-date;x-acs-signature-nonce;x-acs-version," +
		"Signature=06563a9e1b43f5dfe96b81484da74bceab24a1d853912eee15083a6f0f3283c0"
	if got := acs3Authorization("YourAccessKeyId", "YourAccessKeySecret", request); got != want {
		t.Fatalf("authorization = %q, want %q", got, want)
	}
}

// 规范查询串按 RFC 3986 编码：空格为 %20、星号为 %2A、波浪号不编码，中文按 UTF-8 字节编码；参数按名称升序。
func TestACS3CanonicalQueryEncodingAndOrder(t *testing.T) {
	got := acs3CanonicalQuery(map[string]string{"b": "a b*c~d", "A": "中/+", "a": ""})
	want := "A=%E4%B8%AD%2F%2B&a=&b=a%20b%2Ac~d"
	if got != want {
		t.Fatalf("canonical query = %q, want %q", got, want)
	}
}

// 腾讯云签名方法 v3 对照官方文档示例（文档把 SecretKey 写成 32 个星号，示例结果就是用它算出的）：
// https://cloud.tencent.com/document/api/382/52072
func TestTC3SignatureMatchesTencentOfficialExample(t *testing.T) {
	const secretID = "AKID********************************"
	const secretKey = "********************************"
	request := tc3Request{
		Service:     "cvm",
		Host:        "cvm.tencentcloudapi.com",
		Action:      "DescribeInstances",
		ContentType: "application/json; charset=utf-8",
		// 请求体与文档逐字节一致：中文以 JSON 转义形式出现，反引号字符串不解释转义。
		Payload:   []byte(`{"Limit": 1, "Filters": [{"Values": ["\u672a\u547d\u540d"], "Name": "instance-name"}]}`),
		Timestamp: 1551113065,
	}

	canonical := tc3CanonicalRequest(request)
	wantCanonical := "POST\n" +
		"/\n" +
		"\n" +
		"content-type:application/json; charset=utf-8\n" +
		"host:cvm.tencentcloudapi.com\n" +
		"x-tc-action:describeinstances\n" +
		"\n" +
		"content-type;host;x-tc-action\n" +
		"35e9c5b0e3ae67532d3c9f17ead6c90222632e5b1ff7f6e89887f1398934f064"
	if canonical != wantCanonical {
		t.Fatalf("canonical request = %q, want %q", canonical, wantCanonical)
	}
	if hashed := sha256Hex([]byte(canonical)); hashed != "7019a55be8395899b900fb5564e4200d984910f34794a27cb3fb7d10ff6a1e84" {
		t.Fatalf("hashed canonical request = %s", hashed)
	}
	want := "TC3-HMAC-SHA256 Credential=" + secretID + "/2019-02-25/cvm/tc3_request, " +
		"SignedHeaders=content-type;host;x-tc-action, " +
		"Signature=10b1a37a7301a02ca19a647ad722d5e43b4b3cff309d421d85b46093f6ab6c4f"
	if got := tc3Authorization(secretID, secretKey, request); got != want {
		t.Fatalf("authorization = %q, want %q", got, want)
	}
}

// 派生密钥对照官方文档给出的 SecretDate、SecretService、SecretSigning；日期按 UTC 计算。
func TestTC3DerivedKeysMatchTencentOfficialExample(t *testing.T) {
	secretDate := hmacSHA256([]byte("TC3********************************"), "2019-02-25")
	secretService := hmacSHA256(secretDate, "cvm")
	secretSigning := hmacSHA256(secretService, "tc3_request")
	for name, pair := range map[string][2]string{
		"SecretDate":    {hex.EncodeToString(secretDate), "da98fb70dcf6b112dc21038d1eeeb3a95c74b4dcb12c1131f864f6066bd02be0"},
		"SecretService": {hex.EncodeToString(secretService), "8d70cbefb03939f929db64d32dc2ba89b1095620119fe3e050e2b18c5bd2752f"},
		"SecretSigning": {hex.EncodeToString(secretSigning), "b596b923aad85185e2d1f6659d2a062e0a86731226e021e61bfe06f7ed05f5af"},
	} {
		if pair[0] != pair[1] {
			t.Fatalf("%s = %s, want %s", name, pair[0], pair[1])
		}
	}
}
