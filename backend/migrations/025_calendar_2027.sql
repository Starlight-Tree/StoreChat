-- 暦（calendar_days）を 2027-12-31 まで足す（docs/adr/0090-daily-synthetic-data.md）。毎日足すデータが、この表を指すため。
-- 前からある DB の分だけ。新しい DB には、まだ行が無いので何もせず、seed が同じ日までを入れる（internal/seed の Calendar）。
-- 祝日は、内閣府の一覧（internal/seed/catalog.go と同じ）。連休は、年末年始・ゴールデンウィーク・お盆
INSERT INTO calendar_days (day_date, day_of_week, is_holiday, is_long_holiday)
SELECT day::date, extract(isodow FROM day),
       day::date = ANY (ARRAY[
         '2027-01-01', '2027-01-11', '2027-02-11', '2027-02-23', '2027-03-21', '2027-03-22', '2027-04-29', '2027-05-03', '2027-05-04',
         '2027-05-05', '2027-07-19', '2027-08-11', '2027-09-20', '2027-09-23', '2027-10-11', '2027-11-03', '2027-11-23']::date[]),
       to_char(day, 'MMDD') >= '1229' OR to_char(day, 'MMDD') <= '0103'
         OR to_char(day, 'MMDD') BETWEEN '0429' AND '0506' OR to_char(day, 'MMDD') BETWEEN '0813' AND '0816'
FROM generate_series(timestamp '2026-12-01', timestamp '2027-12-31', interval '1 day') AS day
WHERE EXISTS (SELECT 1 FROM calendar_days WHERE day_date = '2026-11-30')
ON CONFLICT (day_date) DO NOTHING;
