-- 表重命名
ALTER TABLE shared.sys_oper_log RENAME TO sys_log;

-- 字段重命名
ALTER TABLE shared.sys_log RENAME COLUMN req_body TO request_body;
ALTER TABLE shared.sys_log RENAME COLUMN resp_body TO response_body;
