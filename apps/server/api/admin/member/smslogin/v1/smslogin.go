package v1

type Config struct {
	Enabled               bool     `json:"enabled"`
	AllowRegistration     bool     `json:"allowRegistration"`
	TemplateID            int64    `json:"templateId,string"`
	Version               int64    `json:"version"`
	AllowedPrefixes       []string `json:"allowedPrefixes" v:"max-length:50|foreach|length:0,5#member.sms_prefixes_too_many||member.sms_prefix_invalid"`
	HourLimit             int      `json:"hourLimit"`
	DayLimit              int      `json:"dayLimit"`
	TenantDayLimit        int      `json:"tenantDayLimit"`
	CodeExpireMinutes     int      `json:"codeExpireMinutes" v:"required|min:1|max:30#member.sms_code_expire_required|member.sms_code_expire_invalid|member.sms_code_expire_invalid" dc:"验证码有效期（分钟），1–30，默认5"`
	MaxAttempts           int      `json:"maxAttempts" v:"required|min:1|max:10#member.sms_max_attempts_required|member.sms_max_attempts_invalid|member.sms_max_attempts_invalid" dc:"每条验证码最多验证次数，1–10，默认5"`
	ResendIntervalSeconds int      `json:"resendIntervalSeconds" v:"required|min:30|max:300#member.sms_resend_interval_required|member.sms_resend_interval_invalid|member.sms_resend_interval_invalid" dc:"同一手机号重发间隔（秒），30–300，默认60"`
}
