SELECT set_config('app.tenant_id', 'default', false);

DELETE FROM shared.admin_role_menu
WHERE tenant_id = 'default'
  AND role_id = 1
  AND menu_id IN (
    1011,
    2010, 2020, 2030, 2040, 2050, 2060, 2069, 2070, 2080, 2090, 2100,
    3010, 3021, 3030, 3040,
    4010, 4014, 4020, 4025, 4026,
    5010, 5015, 5016
  );

DELETE FROM shared.admin_menu
WHERE tenant_id = 'default'
  AND id IN (
    1011,
    2010, 2020, 2030, 2040, 2050, 2060, 2069, 2070, 2080, 2090, 2100,
    3010, 3021, 3030, 3040,
    4010, 4014, 4020, 4025, 4026,
    5010, 5015, 5016
  );
