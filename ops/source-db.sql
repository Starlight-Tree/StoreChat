-- レジ・在庫・会員のシステムの DB（storechat_source）と、利用者を作る（docs/adr/0047-source-databases-cdc.md）。
-- 管理者（postgres）で、DB postgres に流す。何度流しても、同じ結果になる。
-- 変数 writer_password・reader_password・cdc_password は、流す側が \set で渡す（渡した利用者だけ、パスワードを変える）。
-- REPLICATION の付いた利用者を作るには、作る側にも属性が要る。無ければ自分に付ける（AlloyDB の管理者は付けられる）
SELECT 'ALTER ROLE CURRENT_USER WITH REPLICATION'
 WHERE NOT (SELECT rolreplication OR rolsuper FROM pg_roles WHERE rolname = current_user) \gexec
SELECT 'CREATE ROLE storechat_source_writer LOGIN'
 WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'storechat_source_writer') \gexec
SELECT 'CREATE ROLE storechat_source_reader LOGIN'
 WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'storechat_source_reader') \gexec
SELECT 'CREATE ROLE storechat_source_cdc LOGIN REPLICATION'
 WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'storechat_source_cdc') \gexec
\if :{?writer_password}
ALTER ROLE storechat_source_writer PASSWORD :'writer_password';
\endif
\if :{?reader_password}
ALTER ROLE storechat_source_reader PASSWORD :'reader_password';
\endif
\if :{?cdc_password}
ALTER ROLE storechat_source_cdc PASSWORD :'cdc_password';
\endif

-- 管理者が、持ち主を指定してデータベースを作るのと、後で publication・スロットをその利用者として作るのに要る
GRANT storechat_source_writer, storechat_source_cdc TO CURRENT_USER;
SELECT 'CREATE DATABASE storechat_source OWNER storechat_source_writer'
 WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = 'storechat_source') \gexec
-- 同じインスタンスにいる、ほかのアプリのユーザーは、つなげない
REVOKE CONNECT, TEMPORARY ON DATABASE storechat_source FROM PUBLIC;
GRANT CONNECT ON DATABASE storechat_source TO storechat_source_reader, storechat_source_cdc;

-- 表は、ファイルを出すジョブ（sources -database）が writer で作る。作った物を、読む 2 人が読めるようにする
\connect storechat_source
ALTER DEFAULT PRIVILEGES FOR ROLE storechat_source_writer
  GRANT USAGE ON SCHEMAS TO storechat_source_reader, storechat_source_cdc;
ALTER DEFAULT PRIVILEGES FOR ROLE storechat_source_writer
  GRANT SELECT ON TABLES TO storechat_source_reader, storechat_source_cdc;
