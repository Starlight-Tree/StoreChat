-- ガイドモードの答えを、質問ログで見分ける（docs/adr/0019-guide-mode.md）。利用上限に数えるのは、chat の行だけ。

ALTER TABLE question_logs ADD COLUMN via text NOT NULL DEFAULT 'chat' CHECK (via IN ('chat', 'guide'));
COMMENT ON COLUMN question_logs.via IS '質問の入口（chat は文章の質問、guide はガイド）';
