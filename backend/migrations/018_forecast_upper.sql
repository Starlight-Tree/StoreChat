-- 日ごとの 95% 点（docs/adr/0064-reorder-quantile.md）。予測のプログラムが、予測と同じ行に入れる。発注点は、この数を次の入庫の前の日まで足して出す。
-- 列を足すだけで、今の行は変えない。この列より前に作った回の行は空のまま（予測を作り直せば入る）。

ALTER TABLE forecasts ADD COLUMN upper_units numeric(10, 3) CHECK (upper_units >= predicted_units);

COMMENT ON COLUMN forecasts.upper_units IS '日ごとの 95% 点（20 日に 19 日は、販売数がこの数以下）。予測より小さくならない';
