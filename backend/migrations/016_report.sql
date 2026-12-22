-- A3 のレポート（docs/adr/0059-a3-report.md）を、質問ログで見分ける。紙を作るたびに 1 行残し、ガイドの回数（ADR-0028）に数える。
-- 制約に値を足すだけで、今の行は変えない。

ALTER TABLE question_logs DROP CONSTRAINT question_logs_via_check;
ALTER TABLE question_logs ADD CONSTRAINT question_logs_via_check CHECK (via IN ('chat', 'guide', 'report'));
COMMENT ON COLUMN question_logs.via IS '質問の入口（chat は文章の質問、guide はガイド、report は A3 のレポート）';
