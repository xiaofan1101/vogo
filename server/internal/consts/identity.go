package consts

// EffectiveUserRolesSQL 是账号「实际生效角色」的固定 SQL 关系：手动分配的角色，加上企业目录按映射授予、且身份源和外部身份
// 仍然有效的角色。授权相关的查询都用这一份；它不拼接任何请求参数，调用方仍要自己绑定 tenant_id 和 user_id。
const EffectiveUserRolesSQL = `(SELECT tenant_id,user_id,role_id FROM admin_user_role WHERE deleted_at IS NULL
 UNION SELECT gr.tenant_id,gr.user_id,gr.role_id FROM admin_identity_role_grant gr
 JOIN admin_external_identity ei ON ei.tenant_id=gr.tenant_id AND ei.id=gr.identity_id AND ei.user_id=gr.user_id AND ei.source_id=gr.source_id
 JOIN admin_identity_source es ON es.tenant_id=ei.tenant_id AND es.id=ei.source_id
 JOIN admin_identity_mapping im ON im.tenant_id=gr.tenant_id AND im.id=gr.mapping_id AND im.source_id=gr.source_id AND im.role_id=gr.role_id
 JOIN admin_user au ON au.tenant_id=gr.tenant_id AND au.id=gr.user_id AND au.identity_source_id=es.id AND au.deleted_at IS NULL
 JOIN admin_role ar ON ar.tenant_id=gr.tenant_id AND ar.id=gr.role_id AND ar.deleted_at IS NULL AND ar.is_builtin=false
 WHERE ei.status='active' AND ei.source_version=es.version AND ei.valid_until>NOW() AND es.status=1)`
