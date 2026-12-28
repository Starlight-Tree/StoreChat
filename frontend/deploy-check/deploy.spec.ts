// 配備のあと、本番の画面にテストアカウントでログインし、本物の AI に 3 問だけ聞く（docs/adr/0078-check-after-deploy.md）。
import { readFileSync } from "node:fs";
import { expect, test, type Page } from "@playwright/test";

const EMAIL = "admin@example.com";

/** README で公開している、テストアカウントのパスワード。メールアドレスの次のコードブロックにある。 */
function password(): string {
  if (process.env.DEPLOY_CHECK_PASSWORD) return process.env.DEPLOY_CHECK_PASSWORD;
  const readme = readFileSync(new URL("../../README.ja.md", import.meta.url), "utf8");
  const blocks = [...readme.matchAll(/^```[^\n]*\n(.*)\n```/gm)].map((block) => block[1]?.trim() ?? "");
  const found = blocks[blocks.indexOf(EMAIL) + 1];
  if (!blocks.includes(EMAIL) || !found) throw new Error("README に、テストアカウントのパスワードがありません");
  return found;
}

type Answer = { outcome: string; conversation_id: string; can_explore?: boolean; store_scope?: { store_name: string }; result?: { rows?: unknown[] } };

/** 画面から質問を送り、API の返事を返す。答えが画面に出るまで待つ。 */
async function ask(page: Page, question: string): Promise<Answer> {
  await page.getByLabel("質問を入力").fill(question);
  const [response] = await Promise.all([
    page.waitForResponse((r) => new URL(r.url()).pathname === "/api/chat" && r.request().method() === "POST", { timeout: 60_000 }),
    page.getByRole("button", { name: "送信", exact: true }).click(),
  ]);
  expect(response.status(), `「${question}」の状態コード`).toBe(200);
  const answer = (await response.json()) as Answer;
  await expect(page.locator(".exchange").last().locator(".answer")).toBeVisible();
  return answer;
}

/** 渋谷店だけに絞った答えか（docs/adr/0084-verified-questions.md）、渋谷店の行がある答えか */
const mentionsShibuya = (answer: Answer) => answer.outcome === "answered" && (answer.store_scope ? answer.store_scope.store_name === "渋谷店" : JSON.stringify(answer.result).includes("渋谷店"));

test("T-630 本番の画面で、ログインして質問でき、続きの質問でも名指しした店舗を忘れない", async ({ page }) => {
  const conversations = new Set<string>();
  await page.goto("/login");
  await page.getByLabel("メールアドレス").fill(EMAIL);
  await page.getByLabel("パスワード").fill(password());
  await page.getByRole("button", { name: "ログイン", exact: true }).click();
  await expect(page.getByLabel("質問を入力")).toBeVisible();

  try {
    const sales = await ask(page, "月別の店舗売上を見せて");
    conversations.add(sales.conversation_id);
    test.skip(sales.outcome === "refused_limit", "今日の質問の上限に届いているので、確かめられない");
    expect(sales.outcome).toBe("answered");
    expect(sales.result?.rows?.length ?? 0).toBeGreaterThan(0);

    await page.goto("/"); // 新しい会話
    const shibuya = await ask(page, "渋谷店の先月の売上を、店舗別で見せて");
    conversations.add(shibuya.conversation_id);
    expect(mentionsShibuya(shibuya)).toBe(true);

    // 全店舗の数字を、渋谷店の数字に見せない。断るか、渋谷店だけに絞るか、渋谷店の行がある答えにする（docs/adr/0021-named-filter.md）
    const next = await ask(page, "カテゴリ別にして");
    expect(next.outcome === "refused_out_of_scope" || mentionsShibuya(next), `答え: ${next.outcome}`).toBe(true);
  } finally {
    // だれでも使うアカウントなので、確認の会話を履歴に残さない
    for (const id of conversations) await page.request.delete(`/api/conversations/${id}`);
  }
});
