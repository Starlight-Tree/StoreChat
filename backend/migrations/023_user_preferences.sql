-- 覚えている設定（docs/adr/0077-remembered-answers.md）。聞き返しへの答えと、本人が選んだ比べ方を、その人ごとに覚える。
-- 同じ聞き返しへの答えは、最後の 1 つだけ（商品は、言葉ごとに 1 つ）。中身の検査は API がする。

CREATE TABLE user_preferences (
  preference_id bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  user_id       integer     NOT NULL REFERENCES users ON DELETE CASCADE,
  kind          text        NOT NULL CHECK (kind IN ('product', 'dimension', 'period_and_dimension', 'forecast_product', 'compare')),
  word          text        NOT NULL DEFAULT '',
  value         jsonb       NOT NULL,
  remembered_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (user_id, kind, word)
);

COMMENT ON TABLE user_preferences IS '覚えている設定（聞き返しへの答えと、比べ方）';
COMMENT ON COLUMN user_preferences.preference_id IS '設定 ID';
COMMENT ON COLUMN user_preferences.user_id IS 'ユーザー ID';
COMMENT ON COLUMN user_preferences.kind IS '種類（product・dimension・period_and_dimension・forecast_product・compare）';
COMMENT ON COLUMN user_preferences.word IS '商品の言葉（product だけ。ほかは空文字）';
COMMENT ON COLUMN user_preferences.value IS '中身（商品の番号・切り口・期間の呼び方・比べ方）';
COMMENT ON COLUMN user_preferences.remembered_at IS '覚えた日時';
