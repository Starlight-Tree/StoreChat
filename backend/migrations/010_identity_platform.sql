-- ログインを Identity Platform にする（docs/adr/0029-identity-platform-login.md）。パスワードは、アプリでは保存しない。

ALTER TABLE users ADD COLUMN sign_in text NOT NULL DEFAULT 'password' CHECK (sign_in IN ('google', 'password'));
ALTER TABLE users ALTER COLUMN sign_in DROP DEFAULT;
ALTER TABLE users DROP COLUMN password_hash;
COMMENT ON COLUMN users.sign_in IS '入り方（google・password）';
