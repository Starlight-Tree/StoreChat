// 会話のページの URL（docs/adr/0086-conversation-page.md）。最初の画面は /、会話は /c/<会話の番号>

const ID = /^[0-9a-f-]{36}$/;

/** 会話の番号の形か（UUID） */
export const isConversationId = (value: string) => ID.test(value);

/** 会話のページのパス。番号がなければ、最初の画面 */
export const conversationPath = (id?: string) => (id ? `/c/${id}` : "/");

/** パスが会話のページなら、その会話の番号 */
export function conversationIn(pathname: string): string | undefined {
  const found = /^\/c\/([^/]+)\/?$/.exec(pathname)?.[1];
  return found && isConversationId(found) ? found : undefined;
}
