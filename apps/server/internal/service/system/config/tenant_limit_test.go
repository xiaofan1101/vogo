package config

import "testing"

// 安全类和成本类配置都有平台约束；所有可继承的保留天数都不能超过平台。
func TestSecurityAndCostSettingsAreLimitedByThePlatform(t *testing.T) {
	want := map[string]TenantLimit{
		"security.password.minLength":          LimitAtLeastPlatform,
		"security.password.requireUppercase":   LimitAtLeastPlatform,
		"security.password.requireLowercase":   LimitAtLeastPlatform,
		"security.password.requireNumber":      LimitAtLeastPlatform,
		"security.password.requireSpecial":     LimitAtLeastPlatform,
		"security.password.forceChangeOnReset": LimitAtLeastPlatform,
		"security.login.lockMinutes":           LimitAtLeastPlatform,
		"auth.singleSessionOnly":               LimitAtLeastPlatform,
		"security.login.maxFailedAttempts":     LimitAtMostPlatform,
		"auth.accessTokenExpireMinutes":        LimitAtMostPlatform,
		"auth.refreshTokenExpireDays":          LimitAtMostPlatform,
		"upload.maxSizeMb":                     LimitAtMostPlatform,
		"upload.signUrlExpireSeconds":          LimitAtMostPlatform,
		"export.retentionDays":                 LimitAtMostPlatform,
		"monitor.telemetryRetentionDays":       LimitAtMostPlatform,
		"upload.allowedExt":                    LimitSubsetOfPlatform,
	}
	for _, def := range Definitions() {
		if def.Group == "audit" && def.Inherit {
			want[def.Key] = LimitAtMostPlatform
		}
	}
	for key, limit := range want {
		def, ok := DefinitionFor(key)
		if !ok || def.TenantLimit != limit {
			t.Fatalf("%s must be limited by the platform with %q, got %q", key, limit, def.TenantLimit)
		}
	}
	if def, _ := DefinitionFor("security.login.maxFailedAttempts"); !def.ZeroUnlimited {
		t.Fatal("0 failed attempts means no lock and must count as unlimited")
	}
}

func TestTenantLimitKeepsTheStricterValue(t *testing.T) {
	maxSize, _ := DefinitionFor("upload.maxSizeMb")
	minLength, _ := DefinitionFor("security.password.minLength")
	uppercase, _ := DefinitionFor("security.password.requireUppercase")
	attempts, _ := DefinitionFor("security.login.maxFailedAttempts")
	exts, _ := DefinitionFor("upload.allowedExt")
	for _, tc := range []struct {
		name                   string
		def                    Definition
		tenant, platform, want string
		allowed                bool
	}{
		{"a smaller upload limit is kept", maxSize, "20", "100", "20", true},
		{"a larger upload limit falls back to the platform", maxSize, "500", "100", "100", false},
		{"a longer password is kept", minLength, "12", "10", "12", true},
		{"a shorter password falls back to the platform", minLength, "8", "10", "10", false},
		{"a tenant may require uppercase when the platform does not", uppercase, "true", "false", "true", true},
		{"a tenant cannot drop a platform requirement", uppercase, "false", "true", "true", false},
		{"fewer attempts are kept", attempts, "3", "5", "3", true},
		{"no lock falls back to the platform limit", attempts, "0", "5", "5", false},
		{"any attempts are allowed when the platform does not lock", attempts, "8", "0", "8", true},
		{"allowed extensions narrow the platform list", exts, ".PNG, jpg", ".jpg,.png,.pdf", ".png,.jpg", true},
		{"extensions outside the platform list are dropped", exts, ".png,.exe", ".jpg,.png", ".png", false},
		{"no extension limit falls back to the platform list", exts, "", ".jpg,.png", ".jpg,.png", false},
		{"no overlap falls back to the platform list", exts, ".exe", ".jpg", ".jpg", false},
		{"any extensions are allowed when the platform does not limit", exts, ".exe", "", ".exe", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.def.limitTenantValue(tc.tenant, tc.platform); got != tc.want {
				t.Fatalf("effective value of %q under platform %q = %q, want %q", tc.tenant, tc.platform, got, tc.want)
			}
			if err := tc.def.checkTenantLimit(tc.tenant, tc.platform); (err == nil) != tc.allowed {
				t.Fatalf("saving %q under platform %q: allowed=%v, got %v", tc.tenant, tc.platform, tc.allowed, err)
			}
		})
	}
}

// 有约束的配置必须可继承且不是平台专属；0 表示不限制只用于不高于平台的数字配置。
func TestTenantLimitsOnlyApplyToInheritedSettings(t *testing.T) {
	for _, def := range Definitions() {
		if def.TenantLimit != "" && (!def.Inherit || def.Platform) {
			t.Fatalf("%s has a tenant limit but is not an inherited tenant setting", def.Key)
		}
		if def.ZeroUnlimited && (def.Kind != KindNumber || def.TenantLimit != LimitAtMostPlatform) {
			t.Fatalf("%s: zero can only mean unlimited for numbers limited to the platform maximum", def.Key)
		}
		if def.TenantLimit == LimitSubsetOfPlatform && def.Kind != KindText {
			t.Fatalf("%s: only extension lists can be limited to a subset", def.Key)
		}
	}
}

// 绕过保存校验写入的无效值（例如从备份恢复）按平台的值生效，不能被当成不限制。
func TestInvalidSavedTenantValuesFallBackToThePlatform(t *testing.T) {
	maxSize, _ := DefinitionFor("upload.maxSizeMb")
	minLength, _ := DefinitionFor("security.password.minLength")
	for _, tc := range []struct {
		def              Definition
		tenant, platform string
	}{
		{maxSize, "0", "100"},
		{maxSize, "-5", "100"},
		{maxSize, "abc", "100"},
		{minLength, "200", "10"},
	} {
		if got := tc.def.limitTenantValue(tc.tenant, tc.platform); got != tc.platform {
			t.Fatalf("invalid %s=%q must fall back to the platform %q, got %q", tc.def.Key, tc.tenant, tc.platform, got)
		}
	}
}

// S3、OSS 单次上传最大 5 GB，上传上限不能配得比它大，否则大文件要到写入存储时才失败。
func TestUploadSizeLimitFitsASingleObjectStoragePut(t *testing.T) {
	maxSize, _ := DefinitionFor("upload.maxSizeMb")
	if maxSize.Max > 5120 {
		t.Fatalf("upload.maxSizeMb must not exceed 5120 MB, got %v", maxSize.Max)
	}
}
