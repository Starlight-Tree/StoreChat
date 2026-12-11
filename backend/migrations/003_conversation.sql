-- 「どう計算した？」に答えるために、質問ログに、会話の番号と答えの条件を足す（docs/adr/0013-conversation.md）。

ALTER TABLE question_logs
  ADD COLUMN conversation_id uuid,
  ADD COLUMN basis jsonb;
COMMENT ON COLUMN question_logs.conversation_id IS '会話の番号';
COMMENT ON COLUMN question_logs.basis IS '結果の計算の条件';

CREATE INDEX question_logs_basis_idx ON question_logs (user_id, conversation_id, log_id DESC) WHERE basis IS NOT NULL;
