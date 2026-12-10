-- このアプリ専用のデータベースと、その持ち主のユーザーを作る。何度流しても、同じ結果になる。
-- 管理者（postgres）で実行する。変数 password は、流す側が \set で渡す。
SELECT format('CREATE ROLE storechat_app LOGIN PASSWORD %L', :'password')
 WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'storechat_app') \gexec
ALTER ROLE storechat_app PASSWORD :'password';
-- 管理者が、持ち主を指定してデータベースを作るのに要る
GRANT storechat_app TO CURRENT_USER;
SELECT 'CREATE DATABASE storechat OWNER storechat_app'
 WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = 'storechat') \gexec
-- 同じインスタンスにいる、ほかのアプリのユーザーは、つなげない
REVOKE CONNECT, TEMPORARY ON DATABASE storechat FROM PUBLIC;
