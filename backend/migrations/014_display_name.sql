-- 表示名（docs/adr/0049-display-name.md）。初めの値は、メールアドレスの @ より前（50 文字まで）。今ある行にも入れる。
-- 行を足すとき、表示名を渡さなければ、同じ値を入れる（足す側が、初めの値を知らなくてよい）。

ALTER TABLE users ADD COLUMN display_name text;
UPDATE users SET display_name = left(split_part(email, '@', 1), 50);
ALTER TABLE users ALTER COLUMN display_name SET NOT NULL;
ALTER TABLE users ADD CONSTRAINT users_display_name_check
  CHECK (char_length(display_name) BETWEEN 1 AND 50 AND display_name = btrim(display_name));

CREATE FUNCTION users_default_display_name() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  NEW.display_name := left(split_part(NEW.email, '@', 1), 50);
  RETURN NEW;
END
$$;

CREATE TRIGGER users_default_display_name BEFORE INSERT ON users
  FOR EACH ROW WHEN (NEW.display_name IS NULL) EXECUTE FUNCTION users_default_display_name();

COMMENT ON COLUMN users.display_name IS '表示名';
