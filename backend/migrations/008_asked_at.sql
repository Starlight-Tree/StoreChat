-- 1 日の範囲で、回数と費用を数えるためのインデックス（docs/adr/0009-usage-limits.md）。

CREATE INDEX question_logs_asked_at ON question_logs (asked_at);
