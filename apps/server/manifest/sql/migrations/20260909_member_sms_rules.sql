-- Apply through member-auth-migrate with an explicitly selected shared/tenant_* schema.
-- Existing configurations retain the original 5-minute / 5-attempt / 60-second rules.
ALTER TABLE __SCHEMA__.tenant_member_sms_config
  ADD COLUMN IF NOT EXISTS code_expire_minutes integer NOT NULL DEFAULT 5 CHECK(code_expire_minutes BETWEEN 1 AND 30),
  ADD COLUMN IF NOT EXISTS max_attempts integer NOT NULL DEFAULT 5 CHECK(max_attempts BETWEEN 1 AND 10),
  ADD COLUMN IF NOT EXISTS resend_interval_seconds integer NOT NULL DEFAULT 60 CHECK(resend_interval_seconds BETWEEN 30 AND 300);

COMMENT ON COLUMN __SCHEMA__.tenant_member_sms_config.code_expire_minutes IS '验证码有效期（分钟）；签发时写入过期时间，修改配置使旧版本验证码失效';
COMMENT ON COLUMN __SCHEMA__.tenant_member_sms_config.max_attempts IS '单条验证码最多错误验证次数；配置版本必须一致';
COMMENT ON COLUMN __SCHEMA__.tenant_member_sms_config.resend_interval_seconds IS '同一租户同一手机号两次发送的最短间隔（秒）';

ALTER TABLE __SCHEMA__.tenant_member_sms_challenge
  DROP CONSTRAINT IF EXISTS tenant_member_sms_challenge_attempts_check;
ALTER TABLE __SCHEMA__.tenant_member_sms_challenge
  ADD CONSTRAINT tenant_member_sms_challenge_attempts_check CHECK(attempts BETWEEN 0 AND 10);
