-- 最後のログインの時刻（docs/adr/0030-open-google-login.md）。Google で入った本部の行は、ここから 90 日で消す。今ある行は、足した時刻にする。

ALTER TABLE users ADD COLUMN last_login_at timestamptz NOT NULL DEFAULT now();
COMMENT ON COLUMN users.last_login_at IS '最後のログイン';
