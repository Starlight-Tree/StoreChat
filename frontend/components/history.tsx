import type { ConversationSummary } from "@/lib/api";

type Props = {
  conversations: ConversationSummary[];
  /** 開いている会話の番号 */
  current?: string;
  error?: string;
  disabled: boolean;
  onNew: () => void;
  onOpen: (id: string) => void;
};

/** 左の欄。新しい会話を始めるボタンと、過去の会話の一覧。 */
export function History({ conversations, current, error, disabled, onNew, onOpen }: Props) {
  return (
    <div className="history">
      <div className="history-inner">
        <button type="button" className="secondary" disabled={disabled} onClick={onNew}>
          新しい会話
        </button>
        {error && (
          <p className="error" role="alert">
            {error}
          </p>
        )}
        <nav aria-label="過去の会話">
          <ul>
            {conversations.map((item) => (
              <li key={item.conversation_id}>
                <button
                  type="button"
                  title={item.title}
                  aria-current={item.conversation_id === current}
                  disabled={disabled}
                  onClick={() => onOpen(item.conversation_id)}
                >
                  {item.title}
                </button>
              </li>
            ))}
          </ul>
        </nav>
      </div>
    </div>
  );
}
