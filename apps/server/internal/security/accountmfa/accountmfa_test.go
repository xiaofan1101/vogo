package accountmfa

import (
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"hash"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
)

// RFC 6238 附录 B 的测试向量：8 位，SHA1/SHA256/SHA512 各用自己的种子，时间步 30 秒。
func TestTOTPMatchesRFC6238Vectors(t *testing.T) {
	seeds := map[string][]byte{
		"SHA1":   []byte("12345678901234567890"),
		"SHA256": []byte("12345678901234567890123456789012"),
		"SHA512": []byte("1234567890123456789012345678901234567890123456789012345678901234"),
	}
	hashes := map[string]func() hash.Hash{"SHA1": sha1.New, "SHA256": sha256.New, "SHA512": sha512.New}
	vectors := []struct {
		unix int64
		mode string
		want string
	}{
		{59, "SHA1", "94287082"}, {59, "SHA256", "46119246"}, {59, "SHA512", "90693936"},
		{1111111109, "SHA1", "07081804"}, {1111111109, "SHA256", "68084774"}, {1111111109, "SHA512", "25091201"},
		{1111111111, "SHA1", "14050471"}, {1111111111, "SHA256", "67062674"}, {1111111111, "SHA512", "99943326"},
		{1234567890, "SHA1", "89005924"}, {1234567890, "SHA256", "91819424"}, {1234567890, "SHA512", "93441116"},
		{2000000000, "SHA1", "69279037"}, {2000000000, "SHA256", "90698825"}, {2000000000, "SHA512", "38618901"},
		{20000000000, "SHA1", "65353130"}, {20000000000, "SHA256", "77737706"}, {20000000000, "SHA512", "47863826"},
	}
	for _, vector := range vectors {
		step := StepAt(time.Unix(vector.unix, 0))
		if got := hotp(hashes[vector.mode], seeds[vector.mode], uint64(step), 8); got != vector.want {
			t.Errorf("%s at %d = %s, want %s", vector.mode, vector.unix, got, vector.want)
		}
		if vector.mode == "SHA1" {
			// 系统使用的 6 位码是同一截断值对 10^6 取模，即 8 位码的后 6 位。
			if got := CodeAt(seeds["SHA1"], step); got != vector.want[2:] {
				t.Errorf("6-digit code at %d = %s, want %s", vector.unix, got, vector.want[2:])
			}
		}
	}
}

// RFC 4226 附录 D 的 HOTP 测试向量。
func TestHOTPMatchesRFC4226Vectors(t *testing.T) {
	secret := []byte("12345678901234567890")
	want := []string{"755224", "287082", "359152", "969429", "338314", "254676", "287922", "162583", "399871", "520489"}
	for counter, expected := range want {
		if got := hotp(sha1.New, secret, uint64(counter), 6); got != expected {
			t.Errorf("HOTP(%d) = %s, want %s", counter, got, expected)
		}
	}
}

func TestVerifyAcceptsOnlyAdjacentStepsAfterLastUsed(t *testing.T) {
	secret := []byte("12345678901234567890")
	now := time.Unix(1_700_000_015, 0)
	current := StepAt(now)
	for offset, accepted := range map[int64]bool{-2: false, -1: true, 0: true, 1: true, 2: false} {
		step, ok := Verify(secret, CodeAt(secret, current+offset), now, 0)
		if ok != accepted {
			t.Fatalf("offset %d accepted=%v, want %v", offset, ok, accepted)
		}
		if ok && step != current+offset {
			t.Fatalf("offset %d matched step %d, want %d", offset, step, current+offset)
		}
	}
	// 防重放：用过的时间步及更早的码都不能再用。
	if _, ok := Verify(secret, CodeAt(secret, current), now, current); ok {
		t.Fatal("a code from the last used step must not be accepted again")
	}
	if _, ok := Verify(secret, CodeAt(secret, current-1), now, current); ok {
		t.Fatal("a code older than the last used step must be rejected")
	}
	if step, ok := Verify(secret, CodeAt(secret, current+1), now, current); !ok || step != current+1 {
		t.Fatalf("the next step must still be accepted, got %d %v", step, ok)
	}
	for _, bad := range []string{"", "12345", "1234567", "abcdef", " 12 34"} {
		if _, ok := Verify(secret, bad, now, 0); ok {
			t.Fatalf("malformed code %q accepted", bad)
		}
	}
}

func TestKeyURIForAuthenticatorApps(t *testing.T) {
	secret := []byte("12345678901234567890")
	uri := KeyURI("Vogo 平台", "admin@default", secret)
	parsed, err := url.Parse(uri)
	if err != nil || parsed.Scheme != "otpauth" || parsed.Host != "totp" {
		t.Fatalf("unexpected URI %s: %v", uri, err)
	}
	query := parsed.Query()
	if query.Get("secret") != "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ" || query.Get("issuer") != "Vogo 平台" ||
		query.Get("digits") != "6" || query.Get("period") != "30" || query.Get("algorithm") != "SHA1" {
		t.Fatalf("unexpected URI parameters %s", uri)
	}
	if !strings.HasPrefix(parsed.Path, "/Vogo 平台:admin@default") {
		t.Fatalf("label must be issuer:account, got %s", parsed.Path)
	}
	if EncodeSecret(secret) != "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ" {
		t.Fatal("secret must be base32 without padding")
	}
}

func TestGenerateSecretLength(t *testing.T) {
	secret, err := GenerateSecret()
	if err != nil || len(secret) != SecretBytes {
		t.Fatalf("secret length %d err %v", len(secret), err)
	}
}

func testKeyring() Keyring {
	return Keyring{PrimaryID: "v2", Primary: []byte("abcdefghijklmnopqrstuvwxyz012345"), Previous: map[string][]byte{"v1": []byte("0123456789abcdef")}}
}

func TestSecretEncryptionBindsTenantAndUser(t *testing.T) {
	keyring := testKeyring()
	stored, err := EncryptSecret(keyring, "default", 42, []byte("totp-secret"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stored, "totp-secret") {
		t.Fatal("ciphertext must not contain the plain secret")
	}
	plain, rotate, err := DecryptSecret(keyring, "default", 42, stored)
	if err != nil || string(plain) != "totp-secret" || rotate {
		t.Fatalf("round trip = %q rotate=%v err=%v", plain, rotate, err)
	}
	if _, _, err = DecryptSecret(keyring, "default", 43, stored); err == nil {
		t.Fatal("a ciphertext copied to another account must not decrypt")
	}
	if _, _, err = DecryptSecret(keyring, "other", 42, stored); err == nil {
		t.Fatal("a ciphertext copied to another tenant must not decrypt")
	}
	// 用旧密钥加密的密文在轮换期间仍能解密，并提示需要改用主密钥。
	old := Keyring{PrimaryID: "v1", Primary: keyring.Previous["v1"]}
	legacy, err := EncryptSecret(old, "default", 42, []byte("totp-secret"))
	if err != nil {
		t.Fatal(err)
	}
	if plain, rotate, err = DecryptSecret(keyring, "default", 42, legacy); err != nil || !rotate || string(plain) != "totp-secret" {
		t.Fatalf("previous key decrypt = %q rotate=%v err=%v", plain, rotate, err)
	}
	if _, _, err = DecryptSecret(Keyring{PrimaryID: "v3", Primary: []byte("zyxwvutsrqponmlk")}, "default", 42, stored); err == nil {
		t.Fatal("an unknown key ID must not decrypt")
	}
}

func TestRecoveryCodesFormatAndHashing(t *testing.T) {
	codes, err := GenerateRecoveryCodes()
	if err != nil || len(codes) != RecoveryCodeCount {
		t.Fatalf("codes=%v err=%v", codes, err)
	}
	pattern := regexp.MustCompile(`^[23456789ABCDEFGHJKMNPQRSTUVWXYZ]{4}-[23456789ABCDEFGHJKMNPQRSTUVWXYZ]{4}$`)
	seen := map[string]bool{}
	for _, code := range codes {
		if !pattern.MatchString(code) || seen[code] {
			t.Fatalf("invalid or duplicated recovery code %q", code)
		}
		seen[code] = true
	}
	keyring := testKeyring()
	hashes := make([]string, 0, len(codes))
	for _, code := range codes {
		stored, err := HashRecoveryCode(keyring, "default", 7, code)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(strings.ToUpper(stored), strings.ReplaceAll(code, "-", "")) || !strings.HasPrefix(stored, "v2:") {
			t.Fatalf("recovery code must be stored only as a keyed hash, got %s", stored)
		}
		hashes = append(hashes, stored)
	}
	input := strings.ToLower(strings.ReplaceAll(codes[3], "-", " "))
	if index, ok := MatchRecoveryCode(keyring, "default", 7, hashes, input); !ok || index != 3 {
		t.Fatalf("case and separator must be ignored, got %d %v", index, ok)
	}
	if _, ok := MatchRecoveryCode(keyring, "default", 8, hashes, codes[3]); ok {
		t.Fatal("a recovery code must only match its own account")
	}
	if _, ok := MatchRecoveryCode(keyring, "default", 7, hashes, "AAAA-AAA0"); ok {
		t.Fatal("characters outside the alphabet must be rejected")
	}
	// 旧密钥算出的哈希在轮换后仍能核对。
	old := Keyring{PrimaryID: "v1", Primary: keyring.Previous["v1"]}
	legacy, _ := HashRecoveryCode(old, "default", 7, codes[0])
	if _, ok := MatchRecoveryCode(keyring, "default", 7, []string{legacy}, codes[0]); !ok {
		t.Fatal("hashes from a previous key must still match")
	}
}

func TestKeyringRejectsRepositoryDefaultInProduction(t *testing.T) {
	ctx := context.Background()
	t.Setenv(EnvKey, repositoryDefaultAESKey)
	t.Setenv(EnvKeyID, "v1")
	t.Setenv(EnvPreviousKeys, "")
	if err := ValidateStartup(ctx, "product"); err == nil || !strings.Contains(err.Error(), "二次验证 AES Key") {
		t.Fatalf("production must reject the repository default key, got %v", err)
	}
	if err := ValidateStartup(ctx, "develop"); err != nil {
		t.Fatalf("development may use the repository default key: %v", err)
	}
	t.Setenv(EnvKey, "too-short")
	if err := ValidateStartup(ctx, "develop"); err == nil {
		t.Fatal("a key with the wrong length must be rejected")
	}
	t.Setenv(EnvKey, "abcdefghijklmnopqrstuvwxyz012345")
	t.Setenv(EnvPreviousKeys, `{"v1":"0123456789abcdef"}`)
	if err := ValidateStartup(ctx, "product"); err == nil {
		t.Fatal("a previous key reusing the current key ID must be rejected")
	}
	t.Setenv(EnvKeyID, "v2")
	if err := ValidateStartup(ctx, "product"); err != nil {
		t.Fatalf("a replaced key with a valid previous key must pass: %v", err)
	}
	t.Setenv(EnvPreviousKeys, `{"v1":"`+repositoryDefaultAESKey+`"}`)
	if err := ValidateStartup(ctx, "product"); err == nil {
		t.Fatal("production previous keys must not contain the repository default")
	}
}
