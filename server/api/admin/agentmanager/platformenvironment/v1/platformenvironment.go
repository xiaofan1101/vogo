package v1

type Fields struct {
	TenantId string `json:"tenantId" v:"required|max-length:32#agent.tenant_required|common.tenant_id_too_long"`

	Code        string `json:"code" v:"required|max-length:64|regex:^[a-z0-9][a-z0-9_-]{0,63}$#agent.environment_code_required|agent.environment_code_too_long|agent.environment_code_format"`
	Name        string `json:"name" v:"required|length:1,128#agent.environment_name_required|agent.environment_name_too_long"`
	Description string `json:"description" v:"length:0,2000#agent.environment_description_too_long"`
	Enabled     bool   `json:"enabled"`
}
