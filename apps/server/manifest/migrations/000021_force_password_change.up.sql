ALTER TABLE shared.admin_user
  ADD COLUMN IF NOT EXISTS must_change_password BOOLEAN NOT NULL DEFAULT FALSE;

COMMENT ON COLUMN shared.admin_user.must_change_password IS '是否要求用户下次登录后先修改密码';
