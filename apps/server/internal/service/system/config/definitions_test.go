package config

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestConfigDefinitionsAreConsistent(t *testing.T) {
	seen := map[string]bool{}
	for _, def := range Definitions() {
		if seen[def.Key] {
			t.Fatalf("duplicate definition %s", def.Key)
		}
		seen[def.Key] = true
		if !slices.Contains(ConfigGroups, def.Group) {
			t.Fatalf("%s uses unknown group %s", def.Key, def.Group)
		}
		if def.Name == "" {
			t.Fatalf("%s must have a server-defined name", def.Key)
		}
		if def.Platform != IsPlatformConfigKey(def.Key) {
			t.Fatalf("%s platform flag disagrees with IsPlatformConfigKey", def.Key)
		}
		if def.Platform && def.Inherit {
			t.Fatalf("%s is platform-wide and cannot be inherited per tenant", def.Key)
		}
		if err := def.Validate(def.Default); err != nil {
			t.Fatalf("%s default %q is invalid: %v", def.Key, def.Default, err)
		}
	}
	// 存储位置与凭据由平台存储配置维护；官网模板由官网设置维护，官网品牌色已并入品牌主色。
	for _, removed := range []string{"monitor.telemetryEnabled", SiteTemplateKey, "site.brandColor", "upload.driver", "upload.localPath", "upload.s3.endpoint", "upload.oss.bucket"} {
		if _, ok := DefinitionFor(removed); ok {
			t.Fatalf("%s must not be maintained on the system config page", removed)
		}
	}
}

func TestConfigDefinitionValidation(t *testing.T) {
	for _, tc := range []struct {
		key, value string
		ok         bool
	}{
		{"auth.accessTokenExpireMinutes", "0", false},
		{"auth.accessTokenExpireMinutes", "abc", false},
		{"auth.accessTokenExpireMinutes", "120", true},
		{"security.login.maxFailedAttempts", "0", true},
		{"security.password.minLength", "7", false},
		{"auth.singleSessionOnly", "yes", false},
		{"auth.singleSessionOnly", "true", true},
		{"system.timezone", "Mars/Base", false},
		{"system.timezone", "Asia/Shanghai", true},
		{BrandSystemNameKey, " ", false},
		{"tenant.defaultHomePath", "analytics", false},
		{"member.checkinPoints", "5", true},
		{"export.retentionDays", "0", false},
		{"brand.logo", "https://cdn.example.com/logo.png", true},
		{LockScreenBackgroundModeKey, "gallery", true},
		{LockScreenBackgroundModeKey, "video", false},
		{LockScreenBackgroundColorKey, "#1d4ed8", true},
		{LockScreenBackgroundColorKey, "blue", false},
		{LockScreenPlayModeKey, "random", true},
		{LockScreenPlayModeKey, "shuffle", false},
		{LockScreenImageIDKey, "", true},
		{LockScreenImageIDKey, "823912401680960", true},
		{LockScreenImageIDKey, "0", false},
		{LockScreenImageIDKey, "abc", false},
		{LockScreenIntervalSecondsKey, "30", true},
		{LockScreenIntervalSecondsKey, "15", false},
		{LockScreenAllowUserOverrideKey, "true", true},
		{LockScreenAutoLockMinutesKey, "0", true},
		{LockScreenAutoLockMinutesKey, "15", true},
		{LockScreenAutoLockMinutesKey, "480", true},
		{LockScreenAutoLockMinutesKey, "7", false},
		{"brand.logo", "/static/logo.png", true},
		{"brand.logo", "", true},
		{"brand.logo", "http://cdn.example.com/logo.png", false},
		{"brand.logo", "//cdn.example.com/logo.png", false},
		{"brand.logo", "javascript:alert(1)", false},
		{"brand.primaryColor", "#1677ff", true},
		{"brand.primaryColor", "", true},
		{"brand.primaryColor", "red", false},
		{"brand.defaultAppearance", "dark", true},
		{"brand.defaultAppearance", "night", false},
		{"footer.icp", "京ICP备12345678号", true},
		{"footer.serviceEmail", "help@nova.example.com", true},
		{"footer.serviceEmail", "", true},
		{"footer.serviceEmail", "not-an-email", false},
		{"footer.serviceEmail", "a b@nova.example.com", false},
		{"footer.serviceEmail", "help@nova.example.com?subject=hi", false},
		{"upload.signUrlExpireSeconds", "3600", true},
		{"upload.signUrlExpireSeconds", "86400", false},
	} {
		def, ok := DefinitionFor(tc.key)
		if !ok {
			t.Fatalf("%s is not defined", tc.key)
		}
		if err := def.Validate(tc.value); (err == nil) != tc.ok {
			t.Fatalf("%s=%q: want ok=%v, got %v", tc.key, tc.value, tc.ok, err)
		}
	}
}

// 初始化 SQL 里的平台配置必须与后端定义一致：名称、分组、默认值都以定义为准。
func TestSeededConfigMatchesDefinitions(t *testing.T) {
	sql, err := os.ReadFile("../../../../manifest/sql/shared.sql")
	if err != nil {
		t.Fatal(err)
	}
	start := strings.Index(string(sql), "-- seed: shared.sys_config")
	if start < 0 {
		t.Fatal("sys_config seed not found")
	}
	block := string(sql[start:])
	block = block[:strings.Index(block, ";\n")]
	row := regexp.MustCompile(`\(\d+, 'default', '([^']*)', '([^']*)', '([^']*)', '((?:[^']|'')*)', '([^']*)'`)
	matches := row.FindAllStringSubmatch(block, -1)
	if len(matches) == 0 {
		t.Fatal("no seeded config rows parsed")
	}
	seeded := map[string]bool{}
	for _, m := range matches {
		group, name, key, value, kind := m[1], m[2], m[3], strings.ReplaceAll(m[4], "''", "'"), m[5]
		seeded[key] = true
		if key == SiteTemplateKey {
			continue
		}
		def, ok := DefinitionFor(key)
		if !ok {
			t.Fatalf("seeded key %s has no definition", key)
		}
		if def.Group != group || def.Name != name || def.Default != value || string(def.Kind) != kind {
			t.Fatalf("seed for %s differs from its definition: group=%s name=%s value=%s kind=%s", key, group, name, value, kind)
		}
	}
	for _, def := range Definitions() {
		if !seeded[def.Key] {
			t.Fatalf("definition %s is not seeded for the platform", def.Key)
		}
	}
}

// 套餐同步记录只在平台清理，租户填写的值不会生效。
func TestPackageSyncRetentionIsPlatformWide(t *testing.T) {
	def, ok := DefinitionFor("audit.packageSync.retentionDays")
	if !ok || !def.Platform || def.Inherit {
		t.Fatalf("package sync retention must be a platform setting, got %+v", def)
	}
}

// 会员头像允许 webp，默认的上传后缀也要包含，否则默认配置下上传 webp 头像会失败。
func TestDefaultUploadExtensionsAllowWebp(t *testing.T) {
	def, _ := DefinitionFor("upload.allowedExt")
	if !strings.Contains(def.Default, ".webp") {
		t.Fatalf("default allowed extensions %q must include .webp", def.Default)
	}
}

// 图片地址按字符数限长，和设置页的输入框一致；超长时提示长度，而不是提示地址格式不对。
func TestImageAddressLengthCountsCharacters(t *testing.T) {
	logo, _ := DefinitionFor(BrandLogoKey)
	chinesePath := "/" + strings.Repeat("图", 300) + ".png"
	if err := logo.Validate(chinesePath); err != nil {
		t.Fatalf("a site path within 512 characters must be accepted, got %v", err)
	}
	err := logo.Validate("/" + strings.Repeat("a", 512) + ".png")
	if err == nil || !strings.Contains(err.Error(), "512") {
		t.Fatalf("an address beyond 512 characters must say so, got %v", err)
	}
}

// 修复前默认首页路径只要求以 / 开头，//evil.example、/\evil.example 这类协议相对或反斜杠路径也能保存；
// 现在与品牌图片的站内路径用同一条规则。
func TestHomePathMustBeASameSitePath(t *testing.T) {
	for _, value := range []string{"//evil.example", "//evil.example/analytics", `/\evil.example`, "/analytics\\x", "/ana lytics", "/analytics\n", "analytics"} {
		if err := checkHomePath(value); err == nil {
			t.Errorf("home path %q must be rejected", value)
		}
	}
	for _, value := range []string{"/analytics", "/system/user", "/dashboard?tab=1"} {
		if err := checkHomePath(value); err != nil {
			t.Errorf("home path %q must be accepted: %v", value, err)
		}
	}
}
