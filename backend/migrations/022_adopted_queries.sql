-- 調べた質問の採用（docs/adr/0075-adopted-queries.md）。
-- 足すだけの変更。前のコードは、この表と列を知らなくても動く。

-- 質問の記録（question_logs）が 90 日で消えても、採用した質問は残す。だから、外部キーを付けない
CREATE TABLE adopted_queries (
  answer_id   bigint      PRIMARY KEY,
  question    text        NOT NULL CHECK (question <> ''),
  sql         text        NOT NULL CHECK (sql <> ''),
  result      jsonb       NOT NULL,
  explored_at timestamptz NOT NULL,
  adopted_by  integer     REFERENCES users ON DELETE SET NULL,
  adopted_at  timestamptz NOT NULL DEFAULT now()
);
COMMENT ON TABLE adopted_queries IS '人が確かめて採用した、質問と SQL の組';
COMMENT ON COLUMN adopted_queries.answer_id IS '採用した質問の番号（question_logs の log_id だったもの）';
COMMENT ON COLUMN adopted_queries.question IS '質問の文';
COMMENT ON COLUMN adopted_queries.sql IS '期間の日付を、入れ替えられる欄（@period_start・@period_end）に替えた SQL';
COMMENT ON COLUMN adopted_queries.result IS '採用したときの答え（API の返事の result）';
COMMENT ON COLUMN adopted_queries.explored_at IS '調べた日時';
COMMENT ON COLUMN adopted_queries.adopted_by IS '採用した人。その人の行が消えたら NULL';
COMMENT ON COLUMN adopted_queries.adopted_at IS '採用した日時';

ALTER TABLE question_logs ADD COLUMN rejected_at timestamptz;
COMMENT ON COLUMN question_logs.rejected_at IS '調べた答えを「使わない」にした日時。していなければ NULL';
