DELETE FROM shared.admin_role_menu
 WHERE id BETWEEN 13000 AND 13042
   AND tenant_id = 'default'
   AND role_id = 1;

DELETE FROM shared.admin_menu
 WHERE id IN (
    600, 601, 602, 603, 604,
    700, 701, 702, 703,
    800, 801, 802, 803, 804,
    6010, 6011, 6012, 6013, 6014, 6015, 6016,
    6020, 6021, 6022, 6023,
    6030, 6040,
    7010, 7011, 7012, 7013,
    7020, 7021, 7022, 7023,
    7030, 7031, 7032, 7033,
    8010, 8020, 8030, 8040
 );

DROP POLICY IF EXISTS tenant_isolation_cms_block ON shared.cms_block;
DROP TABLE IF EXISTS shared.cms_block;

DROP POLICY IF EXISTS tenant_isolation_cms_page ON shared.cms_page;
DROP TABLE IF EXISTS shared.cms_page;

DROP POLICY IF EXISTS tenant_isolation_cms_article ON shared.cms_article;
DROP TABLE IF EXISTS shared.cms_article;

DROP POLICY IF EXISTS tenant_isolation_cms_category ON shared.cms_category;
DROP TABLE IF EXISTS shared.cms_category;

DROP POLICY IF EXISTS tenant_isolation_tenant_member_login_log ON shared.tenant_member_login_log;
DROP TABLE IF EXISTS shared.tenant_member_login_log;

DROP POLICY IF EXISTS tenant_isolation_tenant_member_points_log ON shared.tenant_member_points_log;
DROP TABLE IF EXISTS shared.tenant_member_points_log;

DROP POLICY IF EXISTS tenant_isolation_tenant_member ON shared.tenant_member;
DROP TABLE IF EXISTS shared.tenant_member;

DROP POLICY IF EXISTS tenant_isolation_tenant_member_level ON shared.tenant_member_level;
DROP TABLE IF EXISTS shared.tenant_member_level;
