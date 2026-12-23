-- 気温（docs/adr/0062-weather.md）。気象のシステムの表で、地域 × 日の日平均気温（実績）と平年値（1991〜2020 年）。
-- 値は 0.1℃ 単位の整数（263 は 26.3℃）。気象庁の観測値を加工して作成。日次の集計が、元の DB から月ごとに配る。

CREATE TABLE weather_daily (
  day_date           date     NOT NULL,
  region_id          smallint NOT NULL REFERENCES regions,
  mean_temp_tenths   smallint NOT NULL,
  normal_temp_tenths smallint NOT NULL,
  PRIMARY KEY (day_date, region_id)
);

COMMENT ON TABLE weather_daily IS '気温（地域 × 日。気象庁の観測値を加工して作成）';
COMMENT ON COLUMN weather_daily.day_date IS '日付';
COMMENT ON COLUMN weather_daily.region_id IS '地域';
COMMENT ON COLUMN weather_daily.mean_temp_tenths IS '日平均気温（0.1℃ 単位。263 は 26.3℃）';
COMMENT ON COLUMN weather_daily.normal_temp_tenths IS '日平均気温の平年値（1991〜2020 年。0.1℃ 単位）';
