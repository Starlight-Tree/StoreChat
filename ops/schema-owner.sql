-- public スキーマの持ち主を、アプリのユーザーにする。何度流しても、同じ結果になる。
-- 管理者（postgres）で、データベース storechat につないで実行する（create-db.sql のあと）。
-- AlloyDB では、public の持ち主がデータベースの持ち主にならないので、そのままだと表を作れない。
ALTER SCHEMA public OWNER TO storechat_app;
