-- ガイドで会話に出した、質問の文と選んだものの組を残す（docs/adr/0019-guide-mode.md）。ガイドの答えだけに付く。

ALTER TABLE question_logs ADD COLUMN steps jsonb;
COMMENT ON COLUMN question_logs.steps IS 'ガイドで会話に出した、質問の文と選んだものの組（出した順。画面が送った文をそのまま残す。ガイドの答えだけ。なければ NULL）';
