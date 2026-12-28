-- 元の DB の変更を写すための publication とスロットを作る（docs/adr/0047-source-databases-cdc.md）。
-- 表ができてから（sources -database の後）、管理者で、DB storechat_source に流す。何度流しても、同じ結果になる。
-- インスタンスのフラグ alloydb.logical_decoding（手元の PostgreSQL では wal_level=logical）が要る。
-- スロットは、作った時から、読まれるまで変更の記録（WAL）をためる。ストリームを作る直前に流す。

-- publication は、表の持ち主が作る。写す表は、backend/internal/warehouse/tables.go の 16 個
SET ROLE storechat_source_writer;
SELECT 'CREATE PUBLICATION storechat_source FOR TABLE pos.sales_daily, pos.hourly_sales, pos.store_daily, pos.stores, pos.products, pos.categories, pos.regions, inventory.inventory_daily, inventory.delivery_schedules, inventory.purchase_orders, inventory.lead_times, inventory.event_dates, inventory.event_products, members.member_visits, members.members, weather.weather_daily'
 WHERE NOT EXISTS (SELECT FROM pg_publication WHERE pubname = 'storechat_source') \gexec

-- すでにある publication には、あとから足した表を足す（入庫の予定。ストリームの対象にも足し、全件を写し直す。ops/README.md）
SELECT 'ALTER PUBLICATION storechat_source ADD TABLE inventory.delivery_schedules'
 WHERE EXISTS (SELECT FROM pg_publication WHERE pubname = 'storechat_source')
   AND to_regclass('inventory.delivery_schedules') IS NOT NULL
   AND NOT EXISTS (SELECT FROM pg_publication_tables WHERE pubname = 'storechat_source' AND schemaname = 'inventory' AND tablename = 'delivery_schedules') \gexec
-- 気温（docs/adr/0062-weather.md）
SELECT 'ALTER PUBLICATION storechat_source ADD TABLE weather.weather_daily'
 WHERE EXISTS (SELECT FROM pg_publication WHERE pubname = 'storechat_source')
   AND to_regclass('weather.weather_daily') IS NOT NULL
   AND NOT EXISTS (SELECT FROM pg_publication_tables WHERE pubname = 'storechat_source' AND schemaname = 'weather' AND tablename = 'weather_daily') \gexec
-- 発注と入荷までの日数（docs/adr/0066-order-lead-time.md）、行事の日と行事の商品（docs/adr/0079-event-order-deadline.md）
SELECT 'ALTER PUBLICATION storechat_source ADD TABLE inventory.' || name
  FROM unnest(ARRAY['purchase_orders', 'lead_times', 'event_dates', 'event_products']) AS name
 WHERE EXISTS (SELECT FROM pg_publication WHERE pubname = 'storechat_source')
   AND to_regclass('inventory.' || name) IS NOT NULL
   AND NOT EXISTS (SELECT FROM pg_publication_tables WHERE pubname = 'storechat_source' AND schemaname = 'inventory' AND tablename = name) \gexec

-- スロットは、REPLICATION の属性がある利用者が作る
SET ROLE storechat_source_cdc;
-- 読まれないまま期限（idle_replication_slot_timeout）を過ぎたスロットは、無効になって残る。使えないので、消して作り直す
SELECT count(*) > 0 AS invalid FROM pg_replication_slots
 WHERE slot_name = 'storechat_source' AND invalidation_reason IS NOT NULL \gset
\if :invalid
\warn '無効になったスロットを作り直します。ストリームは全件を写し直してください（ops/README.md）。'
SELECT pg_drop_replication_slot('storechat_source');
\endif
SELECT pg_create_logical_replication_slot('storechat_source', 'pgoutput')
 WHERE NOT EXISTS (SELECT FROM pg_replication_slots WHERE slot_name = 'storechat_source');
RESET ROLE;
