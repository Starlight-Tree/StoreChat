-- 過去の会話を見返すために、返した答えを質問ログに残す（docs/adr/0015-conversation-history.md）。

ALTER TABLE question_logs ADD COLUMN reply jsonb;
COMMENT ON COLUMN question_logs.reply IS '返した答え';

CREATE INDEX question_logs_history_idx ON question_logs (user_id, conversation_id, log_id) WHERE reply IS NOT NULL;
