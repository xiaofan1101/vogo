// Package identityaccess provides the single effective-role relation for authorization consumers.
package identityaccess

// Roles is a fixed SQL relation, never interpolated from request values. Consumers
// must still bind tenant_id and user_id. Manual and directory grants retain separate ownership.
const Roles = `(SELECT tenant_id,user_id,role_id FROM admin_user_role WHERE deleted_at IS NULL
 UNION SELECT gr.tenant_id,gr.user_id,gr.role_id FROM admin_identity_role_grant gr
 JOIN admin_external_identity ei ON ei.tenant_id=gr.tenant_id AND ei.id=gr.identity_id AND ei.user_id=gr.user_id AND ei.source_id=gr.source_id
 JOIN admin_identity_source es ON es.tenant_id=ei.tenant_id AND es.id=ei.source_id
 JOIN admin_identity_mapping im ON im.tenant_id=gr.tenant_id AND im.id=gr.mapping_id AND im.source_id=gr.source_id AND im.role_id=gr.role_id
 JOIN admin_user au ON au.tenant_id=gr.tenant_id AND au.id=gr.user_id AND au.identity_source_id=es.id AND au.deleted_at IS NULL
 JOIN admin_role ar ON ar.tenant_id=gr.tenant_id AND ar.id=gr.role_id AND ar.deleted_at IS NULL AND ar.is_builtin=false
 WHERE ei.status='active' AND ei.source_version=es.version AND ei.valid_until>NOW() AND es.status=1)`
