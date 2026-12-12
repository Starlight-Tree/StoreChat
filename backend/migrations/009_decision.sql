-- 続きの質問（「先月は？」など）に、直前の質問で AI が選んだ集計を渡すために、質問ログに残す（docs/adr/0027-follow-up-context.md）。
-- 足すだけの変更。前のコードは、この列を知らなくても動く。

ALTER TABLE question_logs ADD COLUMN decision jsonb;
COMMENT ON COLUMN question_logs.decision IS 'AI が選んだ集計（道具の名前と引数）。答えと聞き返しだけに入る';
