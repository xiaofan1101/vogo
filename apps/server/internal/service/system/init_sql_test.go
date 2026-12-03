package system

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"

	systemconfig "vogo/internal/service/system/config"
)

func TestSharedInitSQLBusinessTablesKeepSuitableCommonFields(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		tables := map[string][]string{
			"shared.cms_article": {"remark"},
			"shared.cms_block":   {"remark"},
			"shared.cms_page":    {"sort", "remark"},
			"shared.tenant_member": {
				"avatar_attachment_id",
				"user_id",
				"real_name",
				"birthday",
				"register_at",
				"register_ip",
			},
		}

		for table, fields := range tables {
			columns := initSQLTableColumns(t, "../../../manifest/sql/shared.sql", table)
			for _, field := range fields {
				t.Assert(columns[field], true)
			}
		}
	})
}

func TestSharedInitSQLMemberUserIDIsTenantScopedAndNotReusable(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		content, err := os.ReadFile("../../../manifest/sql/shared.sql")
		t.AssertNil(err)
		source := string(content)

		t.Assert(strings.Contains(source, "CREATE UNIQUE INDEX uk_tenant_member_user_id ON shared.tenant_member USING btree (tenant_id, user_id);"), true)
		t.Assert(strings.Contains(source, "CREATE UNIQUE INDEX uk_tenant_member_user_id ON shared.tenant_member USING btree (user_id)"), false)
		t.Assert(strings.Contains(source, "CONSTRAINT chk_tenant_member_user_id_format CHECK"), true)
		t.Assert(strings.Contains(source, "user_id ~ '^[a-z0-9]{10}$'"), true)
		t.Assert(strings.Contains(source, "user_id ~ '[a-z]'"), true)
		t.Assert(strings.Contains(source, "user_id ~ '[0-9]'"), true)
	})
}

func TestSharedInitSQLContainsP0P1SecurityAndInboxSchema(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		roleColumns := initSQLTableColumns(t, "../../../manifest/sql/shared.sql", "shared.admin_role")
		for _, field := range []string{"field_permissions", "is_builtin", "valid_from", "valid_until"} {
			t.Assert(roleColumns[field], true)
		}

		userColumns := initSQLTableColumns(t, "../../../manifest/sql/shared.sql", "shared.admin_user")
		for _, field := range []string{"notification_preferences", "valid_from", "valid_until", "locked_until"} {
			t.Assert(userColumns[field], true)
		}
		content, err := os.ReadFile("../../../manifest/sql/shared.sql")
		t.AssertNil(err)
		t.Assert(strings.Contains(string(content), "CONSTRAINT chk_admin_role_validity CHECK"), true)
		t.Assert(strings.Contains(string(content), "CONSTRAINT chk_admin_role_superadmin CHECK"), true)
		t.Assert(strings.Contains(string(content), "COALESCE(data_scope, 0) = 1"), true)
		t.Assert(strings.Contains(string(content), "CREATE INDEX idx_admin_role_valid_from"), true)
		t.Assert(strings.Contains(string(content), "CREATE INDEX idx_admin_role_valid_until"), true)
		t.Assert(strings.Contains(string(content), "CONSTRAINT chk_admin_user_validity CHECK"), true)

		noticeColumns := initSQLTableColumns(t, "../../../manifest/sql/shared.sql", "shared.admin_notice")
		for _, field := range []string{"target_type", "target_ids", "published_at"} {
			t.Assert(noticeColumns[field], true)
		}

		recipientColumns := initSQLTableColumns(t, "../../../manifest/sql/shared.sql", "shared.admin_notice_recipient")
		for _, field := range []string{"notice_id", "user_id", "is_read", "read_at", "dismissed_at"} {
			t.Assert(recipientColumns[field], true)
		}
	})
}

func TestSharedInitSQLContainsP0P2GapCompletionSchema(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		tables := map[string][]string{
			"shared.monitor_request_bucket": {
				"tenant_id", "bucket_at", "method", "route", "status_class",
				"request_count", "error_count", "slow_count", "duration_sum_ms",
				"duration_max_ms", "duration_buckets",
			},
			"shared.monitor_alert_rule": {
				"tenant_id", "name", "metric", "comparator", "threshold", "window_minutes",
				"consecutive_hits", "cooldown_seconds", "channels", "receivers",
				"silenced_until", "status",
			},
			"shared.monitor_alert_incident": {
				"tenant_id", "rule_id", "dedupe_key", "metric", "status", "current_value",
				"threshold_value", "started_at", "last_seen_at", "acknowledged_by",
				"acknowledged_at", "resolved_by", "resolved_at", "occurrence_count",
			},
			"shared.monitor_alert_delivery": {
				"tenant_id", "incident_id", "channel", "receiver_ciphertext", "receiver_masked",
				"status", "retry_count", "scheduled_at", "sent_at", "error",
			},
			"shared.tenant_member_group": {
				"tenant_id", "name", "code", "status", "sort", "remark",
			},
			"shared.tenant_member_menu": {
				"tenant_id", "pid", "name", "path", "icon", "menu_type", "external",
				"status", "sort", "remark",
			},
			"shared.tenant_member_group_menu": {
				"tenant_id", "group_id", "menu_id",
			},
			"shared.tenant_member_balance_log": {
				"tenant_id", "member_id", "change_type", "amount", "before_balance",
				"after_balance", "biz_no", "reason", "created_by",
			},
			"shared.tenant_member_checkin": {
				"tenant_id", "member_id", "checkin_date", "reward_points", "created_at",
			},
			"shared.tenant_member_notice": {
				"tenant_id", "title", "content", "target_type", "target_ids", "status",
				"published_at", "sort", "remark",
			},
			"shared.tenant_member_notice_recipient": {
				"tenant_id", "notice_id", "member_id", "is_read", "read_at",
				"updated_at", "deleted_by", "deleted_at",
			},
			"shared.sms_template": {
				"tenant_id", "code", "name", "content", "provider_template_id", "signature",
				"status", "remark",
			},
			"shared.sms_variable": {
				"tenant_id", "code", "name", "example", "status", "remark",
			},
			"shared.sms_send_log": {
				"tenant_id", "request_id", "template_id", "template_code", "phone_masked", "phone_hash",
				"template_snapshot", "variables", "provider", "provider_message_id", "status",
				"error", "sent_at",
			},
			"shared.sys_export_task": {
				"tenant_id", "export_type", "query", "status", "progress", "row_count",
				"file_name", "attachment_id", "error", "expires_at", "started_at", "finished_at",
				"created_by",
			},
		}

		for table, fields := range tables {
			columns := initSQLTableColumns(t, "../../../manifest/sql/shared.sql", table)
			for _, field := range fields {
				if !columns[field] {
					t.Fatalf("%s missing column %s", table, field)
				}
			}
		}
		hostColumns := initSQLTableColumns(t, "../../../manifest/sql/public.sql", "public.monitor_host_sample")
		for _, field := range []string{
			"instance_id", "sampled_at", "available", "cpu_percent", "memory_total", "memory_used",
			"memory_percent", "disk_total", "disk_used", "disk_percent", "network_received_bytes",
			"network_sent_bytes", "process_cpu_percent", "process_memory_bytes", "goroutine_num",
			"database_available", "redis_available", "message",
		} {
			if !hostColumns[field] {
				t.Fatalf("public.monitor_host_sample missing column %s", field)
			}
		}
		if hostColumns["tenant_id"] {
			t.Fatal("global host samples must not contain tenant_id")
		}

		memberColumns := initSQLTableColumns(t, "../../../manifest/sql/shared.sql", "shared.tenant_member")
		for _, field := range []string{"group_id", "balance"} {
			if !memberColumns[field] {
				t.Fatalf("shared.tenant_member missing column %s", field)
			}
		}

		content, err := os.ReadFile("../../../manifest/sql/shared.sql")
		t.AssertNil(err)
		source := string(content)
		for table := range tables {
			name := strings.TrimPrefix(table, "shared.")
			for _, fragment := range []string{
				"ALTER TABLE shared." + name + " ENABLE ROW LEVEL SECURITY;",
				"ALTER TABLE shared." + name + " FORCE ROW LEVEL SECURITY;",
				"CREATE POLICY tenant_isolation_" + name + " ON shared." + name,
			} {
				if !strings.Contains(source, fragment) {
					t.Fatalf("shared.sql missing tenant isolation contract %q", fragment)
				}
			}
		}

		for _, fragment := range []string{
			"CREATE UNIQUE INDEX uk_monitor_request_bucket",
			"CREATE UNIQUE INDEX uk_monitor_alert_incident_open",
			"CREATE UNIQUE INDEX uk_tenant_member_checkin_day",
			"CREATE UNIQUE INDEX uk_tenant_member_balance_biz_no",
			"CONSTRAINT chk_tenant_member_balance_nonnegative CHECK (balance >= 0)",
			"CONSTRAINT chk_tenant_member_notice_target CHECK (target_type IN ('all', 'groups', 'members'))",
			"CONSTRAINT chk_tenant_member_menu_type CHECK (menu_type IN ('menu', 'link'))",
			"CONSTRAINT chk_sys_export_task_status CHECK",
			"CONSTRAINT chk_sys_export_task_attachment CHECK (attachment_id >= 0)",
			"CREATE UNIQUE INDEX uk_tenant_member_notice_recipient ON shared.tenant_member_notice_recipient USING btree (tenant_id, notice_id, member_id) WHERE (deleted_at IS NULL);",
			"CREATE INDEX idx_tenant_member_notice_recipient_inbox ON shared.tenant_member_notice_recipient USING btree (tenant_id, member_id, is_read, created_at DESC) WHERE (deleted_at IS NULL);",
			"'MonitorOverview', '监控大盘'",
			"'MonitorAlertRule', '告警规则'",
			"'TenantMemberGroup', '会员分组'",
			"'TenantMemberBalanceLog', '资金流水'",
			"'ExportTaskManagement', '导出任务'",
			"'QueueManagement', '业务队列'",
			"'NotificationTemplateCenter','消息模板'",
			"'NotificationDeliveryCenter','投递记录'",
			"'CmsDocument', '文档中心'",
			"'monitor:overview:view'",
			"'monitor:alert:acknowledge'",
			"'member:balance:adjust'",
			"'system:export:create'",
			"'system:queue:retry'",
			"'sms:send'",
			"'cms:doc:publish'",
		} {
			if !strings.Contains(source, fragment) {
				t.Fatalf("shared.sql missing P0-P2 completion contract %q", fragment)
			}
		}
	})
}

func TestSharedInitSQLContainsSmsIdempotencyAndRecoveryContract(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		columns := initSQLTableColumns(t, "../../../manifest/sql/shared.sql", "shared.sms_send_log")
		t.Assert(columns["request_id"], true)

		content, err := os.ReadFile("../../../manifest/sql/shared.sql")
		t.AssertNil(err)
		source := string(content)
		for _, fragment := range []string{
			"CREATE UNIQUE INDEX uk_sms_send_log_request ON shared.sms_send_log USING btree (tenant_id, request_id);",
			"CONSTRAINT chk_sms_send_log_request_id CHECK",
			"status IN ('queued', 'sending', 'sent', 'failed', 'unknown')",
		} {
			if !strings.Contains(source, fragment) {
				t.Fatalf("shared.sql missing SMS idempotency contract %q", fragment)
			}
		}
	})
}

func TestInitSQLContainsCriticalBusinessChecksAndJoinIndexes(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		publicContent, err := os.ReadFile("../../../manifest/sql/public.sql")
		t.AssertNil(err)
		publicSource := string(publicContent)
		for _, fragment := range []string{
			"CONSTRAINT chk_tenant_archive_status CHECK (archive_status IN ('active', 'archived', 'purging', 'purged'))",
			"CONSTRAINT chk_tenant_archive_timestamps CHECK",
			"CONSTRAINT chk_tenant_order_amount CHECK (amount_cents >= 0)",
			"CONSTRAINT chk_tenant_order_months CHECK (months > 0)",
			"CONSTRAINT chk_tenant_order_status CHECK (status IN (1, 2, 3))",
			"CONSTRAINT chk_tenant_payment_amount CHECK (amount_cents >= 0)",
			"CONSTRAINT chk_tenant_payment_status CHECK (status IN ('success'))",
			"CONSTRAINT chk_tenant_refund_amount CHECK (amount_cents > 0)",
			"CONSTRAINT chk_tenant_refund_status CHECK (status IN ('pending', 'processing', 'success', 'closed', 'abnormal'))",
			"CONSTRAINT chk_tenant_payment_reconcile_status CHECK (status IN ('matched', 'mismatch'))",
			"CONSTRAINT chk_tenant_invoice_amount CHECK (amount_cents >= 0)",
			"CONSTRAINT chk_tenant_invoice_status CHECK (status IN ('applied', 'issued', 'rejected', 'voided'))",
			"CONSTRAINT chk_tenant_contract_status CHECK (status IN ('draft', 'reviewing', 'approved', 'rejected', 'signed', 'archived'))",
		} {
			if !strings.Contains(publicSource, fragment) {
				t.Fatalf("public.sql missing critical business check %q", fragment)
			}
		}

		sharedContent, err := os.ReadFile("../../../manifest/sql/shared.sql")
		t.AssertNil(err)
		sharedSource := string(sharedContent)
		for _, fragment := range []string{
			"CONSTRAINT chk_cms_category_status CHECK (status IN (1, 2))",
			"CONSTRAINT chk_cms_article_status CHECK (status IN (0, 1, 2))",
			"CONSTRAINT chk_cms_block_status CHECK (status IN (1, 2))",
			"CONSTRAINT chk_cms_page_status CHECK (status IN (1, 2))",
			"CONSTRAINT chk_tenant_member_gender CHECK (gender IN (0, 1, 2))",
			"CONSTRAINT chk_tenant_member_points_nonnegative CHECK (points >= 0)",
			"CONSTRAINT chk_tenant_member_status CHECK (status IN (1, 2))",
			"CONSTRAINT chk_tenant_member_level_values CHECK (points_min >= 0 AND discount >= 0 AND discount <= 1)",
			"CONSTRAINT chk_tenant_member_level_status CHECK (status IN (1, 2))",
			"CONSTRAINT chk_tenant_member_points_log_balance CHECK (balance >= 0)",
			"CREATE INDEX idx_cms_article_category ON shared.cms_article USING btree (tenant_id, category_id, created_at DESC) WHERE (deleted_at IS NULL);",
			"CREATE INDEX idx_tenant_member_level ON shared.tenant_member USING btree (tenant_id, level_id) WHERE (level_id IS NOT NULL AND deleted_at IS NULL);",
			"CREATE INDEX idx_job_execution_attempt_execution ON shared.job_execution_attempt USING btree (tenant_id, execution_id, shard_id, attempt_no) WHERE (deleted_at IS NULL);",
			"CREATE INDEX idx_job_alert_event_rule ON shared.job_alert_event USING btree (tenant_id, rule_id, created_at DESC) WHERE (deleted_at IS NULL);",
			"CREATE INDEX idx_job_alert_event_job ON shared.job_alert_event USING btree (tenant_id, job_id, created_at DESC) WHERE (deleted_at IS NULL);",
			"CREATE INDEX idx_sms_send_log_phone ON shared.sms_send_log USING btree (tenant_id, phone_hash, created_at DESC);",
			"CREATE INDEX idx_sms_send_log_template ON shared.sms_send_log USING btree (tenant_id, template_code, created_at DESC);",
		} {
			if !strings.Contains(sharedSource, fragment) {
				t.Fatalf("shared.sql missing critical business check/index %q", fragment)
			}
		}
	})
}

func TestSharedInitSQLSeedsDatabaseMaintenanceCronJobs(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		content, err := os.ReadFile("../../../manifest/sql/shared.sql")
		t.AssertNil(err)
		source := string(content)
		// 保留天数配置不在初始化 SQL 里预置，没有保存过时读取配置定义里的默认值。
		for _, configKey := range []string{
			"audit.memberLoginLog.retentionDays",
			"audit.smsSendLog.retentionDays",
			"audit.queue.retentionDays",
			"audit.configInstance.retentionDays",
			"audit.packageSync.retentionDays",
		} {
			if def, ok := systemconfig.DefinitionFor(configKey); !ok || def.Default == "" {
				t.Fatalf("maintenance config %s must have a definition with a default", configKey)
			}
		}
		for _, invokeTarget := range []string{
			"cleanExpiredLogs",
			"sms_send_recovery",
			"tenant_archive_purge",
			"orphan_integrity_scan",
		} {
			if !strings.Contains(source, "'"+invokeTarget+"'") {
				t.Fatalf("shared.sql missing maintenance cron seed %s", invokeTarget)
			}
		}
	})
}

func TestInitSQLContainsMaintenanceQueryIndexes(t *testing.T) {
	publicContent, err := os.ReadFile("../../../manifest/sql/public.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, fragment := range []string{
		"CREATE INDEX idx_tenant_archive_purge ON public.tenant USING btree (purge_after, id) WHERE (deleted_at IS NOT NULL AND archive_status IN ('archived', 'purging') AND purge_after IS NOT NULL);",
		"CREATE INDEX idx_tenant_backup_tenant_created ON public.tenant_backup_record USING btree (tenant_id, created_at DESC);",
		"CREATE INDEX idx_tenant_backup_archive_success ON public.tenant_backup_record USING btree (tenant_id) WHERE (type = 'archive' AND status = 'success');",
		"CREATE INDEX idx_tenant_package_sync_created ON public.tenant_package_sync_record USING btree (created_at);",
	} {
		if !strings.Contains(string(publicContent), fragment) {
			t.Fatalf("public.sql missing maintenance index %q", fragment)
		}
	}

	sharedContent, err := os.ReadFile("../../../manifest/sql/shared.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, fragment := range []string{
		"CREATE INDEX idx_sys_cron_log_tenant_created ON shared.sys_cron_log USING btree (tenant_id, created_at);",
		"CREATE INDEX idx_sys_log_tenant_created ON shared.sys_log USING btree (tenant_id, created_at);",
		"CREATE INDEX idx_sys_log_tenant_user_created ON shared.sys_log USING btree (tenant_id, user_id, created_at DESC);",
		"CREATE INDEX idx_sys_login_log_tenant_login_time ON shared.sys_login_log USING btree (tenant_id, login_time);",
		"CREATE INDEX idx_sys_login_log_failure_window ON shared.sys_login_log USING btree (tenant_id, username, login_time DESC) WHERE (status = 2);",
		"CREATE INDEX idx_sys_login_log_tenant_user_time ON shared.sys_login_log USING btree (tenant_id, user_id, login_time DESC);",
		"CREATE INDEX idx_sys_attachment_delete_queue_retention ON shared.sys_attachment_delete_queue USING btree (tenant_id, processed_at, id) WHERE (status IN ('done', 'cancelled') AND processed_at IS NOT NULL);",
		"CREATE INDEX idx_monitor_alert_delivery_retention ON shared.monitor_alert_delivery USING btree (tenant_id, updated_at, id) WHERE (status IN ('sent', 'cancelled') OR (status = 'failed' AND retry_count >= 5));",
		"CREATE INDEX idx_tenant_member_login_log_retention ON shared.tenant_member_login_log USING btree (tenant_id, created_at, id);",
	} {
		if !strings.Contains(string(sharedContent), fragment) {
			t.Fatalf("shared.sql missing maintenance index %q", fragment)
		}
	}
}

func TestSharedInitSQLRoleMenuSeedsReferenceExistingMenus(t *testing.T) {
	content, err := os.ReadFile("../../../manifest/sql/shared.sql")
	if err != nil {
		t.Fatal(err)
	}
	source := string(content)
	menuStart := strings.Index(source, "-- seed: shared.admin_menu")
	roleMenuStart := strings.Index(source, "-- seed: shared.admin_role_menu")
	if menuStart < 0 || roleMenuStart < 0 {
		t.Fatal("admin menu seed sections are incomplete")
	}
	menuEnd := strings.Index(source[menuStart:], "-- seed: shared.admin_post")
	roleMenuEnd := strings.Index(source[roleMenuStart:], "-- seed: shared.admin_user")
	if menuEnd < 0 || roleMenuEnd < 0 {
		t.Fatal("admin menu seed sections are incomplete")
	}
	menuBlock := source[menuStart : menuStart+menuEnd]
	roleMenuBlock := source[roleMenuStart : roleMenuStart+roleMenuEnd]
	menuPattern := regexp.MustCompile(`(?m)^\s*\((\d+), 'default',`)
	menuIDs := make(map[string]struct{})
	for _, match := range menuPattern.FindAllStringSubmatch(menuBlock, -1) {
		menuIDs[match[1]] = struct{}{}
	}
	roleMenuPattern := regexp.MustCompile(`(?m)^\s*\(\d+, 'default', \d+, (\d+), NOW\(\)\)`)
	for _, match := range roleMenuPattern.FindAllStringSubmatch(roleMenuBlock, -1) {
		if _, ok := menuIDs[match[1]]; !ok {
			t.Fatalf("admin_role_menu seed references missing admin_menu id %s", match[1])
		}
	}
}

func TestSharedInitSQLContainsTenantScopedSessionVersionAuthority(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		columns := initSQLTableColumns(t, "../../../manifest/sql/shared.sql", "shared.auth_session_version")
		for _, column := range []string{"tenant_id", "principal_type", "principal_id", "version", "updated_at"} {
			if !columns[column] {
				t.Fatalf("auth_session_version missing column %s", column)
			}
		}
		content, err := os.ReadFile("../../../manifest/sql/shared.sql")
		t.AssertNil(err)
		sql := string(content)
		for _, fragment := range []string{
			"CONSTRAINT auth_session_version_pkey PRIMARY KEY (tenant_id, principal_type, principal_id)",
			"CONSTRAINT chk_auth_session_version_principal_type CHECK (principal_type IN ('admin', 'member'))",
			"CONSTRAINT chk_auth_session_version_positive CHECK (version > 0)",
			"ALTER TABLE shared.auth_session_version ENABLE ROW LEVEL SECURITY;",
			"CREATE POLICY tenant_isolation_auth_session_version ON shared.auth_session_version",
		} {
			if !strings.Contains(sql, fragment) {
				t.Fatalf("shared.sql missing session authority contract %q", fragment)
			}
		}
	})
}

func TestSharedInitSQLSeedsExplicitPlatformAndTenantRoleIdentities(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		content, err := os.ReadFile("../../../manifest/sql/shared.sql")
		t.AssertNil(err)
		source := string(content)

		for _, expected := range []string{
			"(1, 'default', '超级管理员', 'superadmin', TRUE",
			"(2, 'default', '管理员', 'admin', TRUE",
			"(1, 'default', 'admin'",
			"SELECT id + 1000000, tenant_id, 2, menu_id, created_at",
		} {
			t.Assert(strings.Contains(source, expected), true)
		}
		t.Assert(strings.Contains(source, "(2, 'default', 'it'"), false)
		t.Assert(strings.Contains(source, "'超级管理员', 'super'"), false)
		t.Assert(strings.Contains(source, "'operator'"), false)

		tenantSource, err := os.ReadFile("../tenant/tenant.go")
		t.AssertNil(err)
		t.Assert(strings.Contains(string(tenantSource), "consts.RoleCodeTenantAdmin"), true)
		t.Assert(strings.Contains(string(tenantSource), "IsBuiltin: true"), true)
	})
}

// 每个部署的默认超管口令都相同、写在仓库里，首次登录必须先改密码才能使用其他功能。
func TestSharedInitSQLForcesTheSeededAdminToChangeItsPassword(t *testing.T) {
	content, err := os.ReadFile("../../../manifest/sql/shared.sql")
	if err != nil {
		t.Fatal(err)
	}
	source := string(content)
	start := strings.Index(source, "-- seed: shared.admin_user\n")
	if start < 0 {
		t.Fatal("admin_user seed not found")
	}
	block := source[start:]
	block = block[:strings.Index(block, ";\n")+1]
	if !strings.Contains(block, "must_change_password)") {
		t.Fatalf("admin_user seed must list must_change_password as its last column:\n%s", block)
	}
	if !strings.HasSuffix(block, ", TRUE);") {
		t.Fatalf("the seeded admin must be forced to change its password on first login:\n%s", block)
	}
}

func TestSharedInitSQLRemovesRetiredMenusAndKeepsRequiredManagementEntries(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		content, err := os.ReadFile("../../../manifest/sql/shared.sql")
		t.AssertNil(err)
		source := string(content)

		t.Assert(strings.Contains(source, "'Workspace', '工作台'"), false)
		t.Assert(strings.Contains(source, "'About', '关于'"), false)
		t.Assert(strings.Contains(source, "'AppManagement', '应用管理'"), false)
		t.Assert(strings.Contains(source, "'TenantPaymentConfig', '支付配置'"), true)
		t.Assert(strings.Contains(source, "'AccountLockManagement', '账号锁定'"), false)
		t.Assert(strings.Contains(source, "CREATE TABLE shared.sys_security_account_lock"), false)
		t.Assert(strings.Contains(source, "system:account-lock:"), false)
		for _, permission := range []string{
			"system:user:import", "system:user:export", "system:user:lock", "system:user:unlock",
			"member:tenant-member:import", "member:tenant-member:export",
		} {
			t.Assert(strings.Contains(source, permission), true)
		}
	})
}

func TestInitSQLRemovesApplicationManagementSchemaAndQuota(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		sharedContent, err := os.ReadFile("../../../manifest/sql/shared.sql")
		t.AssertNil(err)
		publicContent, err := os.ReadFile("../../../manifest/sql/public.sql")
		t.AssertNil(err)

		sharedSource := string(sharedContent)
		for _, forbidden := range []string{
			"CREATE TABLE shared.sys_app",
			"tenant_isolation_sys_app",
			"'system:app:list'",
			"'system:app:add'",
			"'system:app:edit'",
			"'system:app:delete'",
			"'system:app:status'",
		} {
			t.Assert(strings.Contains(sharedSource, forbidden), false)
		}
		t.Assert(strings.Contains(string(publicContent), "max_apps"), false)
	})
}

func TestSharedInitSQLDefaultHomePathMatchesAnalyticsRoute(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		content, err := os.ReadFile("../../../manifest/sql/shared.sql")
		t.AssertNil(err)
		source := string(content)

		def, ok := systemconfig.DefinitionFor("tenant.defaultHomePath")
		t.Assert(ok && def.Default == "/analytics", true)
		t.Assert(strings.Contains(source, "'tenant.defaultHomePath', '/dashboard/analytics'"), false)
	})
}

func initSQLTableColumns(t *gtest.T, path string, table string) map[string]bool {
	content, err := os.ReadFile(path)
	t.AssertNil(err)

	pattern := regexp.MustCompile(`(?s)CREATE TABLE ` + regexp.QuoteMeta(table) + ` \((.*?)\n\);`)
	matches := pattern.FindStringSubmatch(string(content))
	t.Assert(len(matches), 2)

	columns := map[string]bool{}
	for _, line := range strings.Split(matches[1], "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "CONSTRAINT ") {
			continue
		}
		name := strings.Trim(strings.Fields(line)[0], `"`)
		columns[name] = true
	}
	return columns
}
