-- 用意した集計で答えられない質問を、AI が SQL を書いて調べる（docs/adr/0072-bigquery-fallback.md）。
-- 足すだけの変更。前のコードは、この列を知らなくても動く。

ALTER TABLE question_logs
  ADD COLUMN explorable boolean NOT NULL DEFAULT false,
  ADD COLUMN explored_at timestamptz;
COMMENT ON COLUMN question_logs.explorable IS '断ったが、調べられる質問か';
COMMENT ON COLUMN question_logs.explored_at IS '調べ始めた日時。調べていなければ NULL';

CREATE INDEX question_logs_explored_idx ON question_logs (explored_at) WHERE explored_at IS NOT NULL;
