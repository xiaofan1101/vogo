package config

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"vogo/internal/library/ipallowlist"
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
		if def.Platform != IsPlatformConfigKey(def.Key) {
			t.Fatalf("%s platform flag disagrees with IsPlatformConfigKey", def.Key)
		}
		if def.Platform && def.Inherit {
			t.Fatalf("%s is platform-wide and cannot be inherited per tenant", def.Key)
		}
		if def.Kind == KindSecret {
			// 密文配置没有默认值：没有设置就是空，恢复默认即清除。
			if def.Default != "" {
				t.Fatalf("%s is a secret and must not have a default value", def.Key)
			}
			continue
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

// 后台登录 IP 白名单在页面上逐条录入：每条一个 IP 或网段，可带备注；最长的名单（200 条带内嵌 IPv4 写法的完整 IPv6 网段，
// 每条 50 字备注）也能保存。
func TestAdminIPAllowlistIsEditedEntryByEntry(t *testing.T) {
	def, ok := DefinitionFor(AdminIPAllowlistKey)
	if !ok || def.Kind != KindIPAllowlist {
		t.Fatalf("%s kind = %q, want %q", AdminIPAllowlistKey, def.Kind, KindIPAllowlist)
	}
	lines := make([]string, 0, ipallowlist.MaxEntries)
	for index := range ipallowlist.MaxEntries {
		lines = append(lines, fmt.Sprintf("0000:0000:0000:0000:0000:ffff:192.0.%d.%d/128 # %s", index/256, index%256, strings.Repeat("备", ipallowlist.MaxNoteLength)))
	}
	if err := def.Validate(strings.Join(lines, "\n")); err != nil {
		t.Fatalf("the longest allowed list must be accepted: %v", err)
	}
	if err := def.Validate(strings.Repeat("\n", maxConfigIPAllowlistLength+1)); err == nil {
		t.Fatal("a value longer than the length limit must be rejected")
	}
}

// 允许文件后缀在页面上按标签录入：每个后缀写成 .pdf 这样，大小写和漏写的点由页面补齐；服务端只接受字母数字组成的后缀。
func TestUploadExtensionsAreEditedAsTags(t *testing.T) {
	def, _ := DefinitionFor("upload.allowedExt")
	if def.Kind != KindExtensions {
		t.Fatalf("upload.allowedExt kind = %q, want %q", def.Kind, KindExtensions)
	}
	for value, ok := range map[string]bool{
		"":                            true,
		".pdf,.docx,.7z":              true,
		"PDF, docx":                   true,
		".tar.gz":                     false,
		".p df":                       false,
		"*":                           false,
		"." + strings.Repeat("a", 17): false,
	} {
		if err := def.Validate(value); (err == nil) != ok {
			t.Errorf("Validate(%q) error = %v, want ok=%v", value, err, ok)
		}
	}
}

// 操作日志模块在页面上勾选：只能从服务端列出的模块里选，默认值也必须都在列表里。
func TestOperationLogModulesAreChosenFromList(t *testing.T) {
	def, _ := DefinitionFor("sys.log.module")
	if def.Kind != KindMultiSelect || len(def.Options) == 0 {
		t.Fatalf("sys.log.module kind = %q with %d options, want a multi-select list", def.Kind, len(def.Options))
	}
	seen := map[string]bool{}
	for _, option := range def.Options {
		if seen[option] {
			t.Fatalf("duplicate module option %q", option)
		}
		seen[option] = true
	}
	for value, ok := range map[string]bool{"": true, "user,role": true, "user,unknown": false} {
		if err := def.Validate(value); (err == nil) != ok {
			t.Errorf("Validate(%q) error = %v, want ok=%v", value, err, ok)
		}
	}
}

// 系统时区在页面上从时区列表里选，不手动输入。
func TestSystemTimezoneIsChosenFromTimezoneList(t *testing.T) {
	def, ok := DefinitionFor("system.timezone")
	if !ok || def.Kind != KindTimezone {
		t.Fatalf("system.timezone kind = %q, want %q", def.Kind, KindTimezone)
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
		{"system.timezone", "UTC", true},
		{"system.timezone", " ", false},
		{AdminIPAllowlistKey, "", true},
		{AdminIPAllowlistKey, "203.0.113.0/24 # 上海办公室\n198.51.100.7", true},
		{AdminIPAllowlistKey, "198.51.100.7\n198.51.100.7", false},
		{AdminIPAllowlistKey, "# 只有备注", false},
		{BrandSystemNameKey, " ", false},
		{"tenant.defaultHomePath", "analytics", false},
		{"member.checkinPoints", "5", true},
		{"export.retentionDays", "0", false},
		{MemberLoginOriginKey, "", true},
		{MemberLoginOriginKey, "https://login.example.com", true},
		{MemberLoginOriginKey, "https://login.example.com/", true},
		{MemberLoginOriginKey, "http://login.example.com", false},
		{MemberLoginOriginKey, "https://login.example.com/path", false},
		{IdentityLDAPAllowedAddrsKey, "", true},
		{IdentityLDAPAllowedAddrsKey, "ldap.corp.example:636\n10.0.0.5:389", true},
		{IdentityLDAPAllowedAddrsKey, "ldap.corp.example", false},
		{IdentityHTTPAllowedOriginsKey, "", true},
		{IdentityHTTPAllowedOriginsKey, "https://sso.corp.example\nhttps://10.0.0.8:8443", true},
		{IdentityHTTPAllowedOriginsKey, "sso.corp.example", false},
		{"audit.operLog.retentionDays", "179", false},
		{"audit.operLog.retentionDays", "180", true},
		{"audit.loginLog.retentionDays", "179", false},
		{"audit.memberLoginLog.retentionDays", "179", false},
		{"audit.cronLog.retentionDays", "179", false},
		{"audit.smsSendLog.retentionDays", "179", false},
		{"audit.smsSendLog.retentionDays", "180", true},
		{"audit.jobLog.retentionDays", "29", false},
		{"audit.jobLog.retentionDays", "30", true},
		{"audit.jobExecution.retentionDays", "89", false},
		{"audit.jobExecution.retentionDays", "90", true},
		{"audit.jobAlert.retentionDays", "89", false},
		{"audit.queue.retentionDays", "29", false},
		{"audit.queue.retentionDays", "30", true},
		{FlowHistoryDaysKey, "179", false},
		{FlowHistoryDaysKey, "180", true},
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
		{LegalUserAgreementKey, "# 用户协议", true},
		{LegalUserAgreementKey, " \n", false},
		{LegalPrivacyPolicyKey, strings.Repeat("政", maxConfigMarkdownLength), true},
		{LegalPrivacyPolicyKey, strings.Repeat("政", maxConfigMarkdownLength+1), false},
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

// 系统配置页有定义的配置项不在初始化 SQL 里预置：没有记录时读取定义里的默认值，页面显示「默认值」；
// 预置一条与默认值相同的记录，页面会把从没改过的配置显示成「已自定义」。
func TestSeedLeavesDefinedConfigUnset(t *testing.T) {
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
	row := regexp.MustCompile(`\(\d+, 'default', '[^']*', '[^']*', '([^']*)', `)
	matches := row.FindAllStringSubmatch(block, -1)
	if len(matches) == 0 {
		t.Fatal("no seeded config rows parsed")
	}
	for _, m := range matches {
		if _, ok := DefinitionFor(m[1]); ok {
			t.Fatalf("config %s has a definition and must not be seeded; its default comes from the definition", m[1])
		}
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

// 定时清理不信任存着的保留天数：低于配置下限的值（例如从备份恢复回来的旧配置）按下限算，日志不会因此提前被删。
func TestRetentionDaysNeverGoBelowTheConfiguredMinimum(t *testing.T) {
	for _, tc := range []struct {
		key          string
		stored, want int
	}{
		{"audit.operLog.retentionDays", 1, 180},
		{"audit.loginLog.retentionDays", 30, 180},
		{"audit.memberLoginLog.retentionDays", 0, 180},
		{"audit.operLog.retentionDays", 400, 400},
		{"audit.cronLog.retentionDays", 1, 180},
		{"audit.smsSendLog.retentionDays", 1, 180},
		{"audit.queue.retentionDays", 1, 30},
		{"audit.telemetry.unknownKey", 1, 1},
	} {
		if got := RetentionDays(tc.key, tc.stored, 180); got != tc.want {
			t.Errorf("RetentionDays(%s, %d) = %d, want %d", tc.key, tc.stored, got, tc.want)
		}
	}
}

// 会员登录地址和身份源允许访问的内网地址是部署级设置，只有平台能改，租户看不到也不能覆盖。
func TestDeploymentSettingsArePlatformOnly(t *testing.T) {
	for _, key := range []string{MemberLoginOriginKey, IdentityLDAPAllowedAddrsKey, IdentityHTTPAllowedOriginsKey} {
		def, ok := DefinitionFor(key)
		if !ok || !def.Platform || def.Inherit {
			t.Errorf("%s must be a platform-only setting, got %+v", key, def)
		}
	}
}
