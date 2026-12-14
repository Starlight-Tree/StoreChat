-- あいさつ・お礼・使い方の案内を、断りと分けて記録する（docs/adr/0037-guided-replies.md）。制約に値を足すだけで、今の行は変えない。

ALTER TABLE question_logs DROP CONSTRAINT question_logs_outcome_check;
ALTER TABLE question_logs ADD CONSTRAINT question_logs_outcome_check CHECK (outcome IN (
  'answered', 'clarify', 'guided', 'error',
  'refused_no_data', 'refused_out_of_scope', 'refused_invalid', 'refused_limit'));
