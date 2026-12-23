// 会話の表示（MixSim にそろえる）: 発言の時刻・かかった時間・会話の目印・待ちの輪・区切り線・履歴の見出し。
// 見た目の元は MixSim の frontend/src/legacy（sent-at.ts・guide-view.ts・chat-rail.ts・simulate.ts）。
// 返事の形を決めて確かめるところは、API を差し替える。
import { expect, test, type Page } from "@playwright/test";
import { ask, login, loginWithGoogle } from "./helpers";

const main = (page: Page) => page.getByRole("main");
const panel = (page: Page) => page.getByRole("region", { name: "ガイドモード" });
const rail = (page: Page) => page.getByRole("navigation", { name: "会話の発言" });
const answer = "月別・店舗別の売上です。";
const conversationId = "3f2b8c1a-5d4e-4a7b-9c6d-1e2f3a4b5c6d";

/** 文章の質問の返事を、決めた内容にする */
async function replyWith(page: Page, extra: Record<string, unknown> = {}, message = "返事です。") {
  await page.route("**/api/chat", (route) => route.fulfill({ json: { conversation_id: conversationId, outcome: "refused_out_of_scope", message, ...extra } }));
}

/** 過去の会話の一覧と中身を、決めた内容にする（ログインの前に呼ぶ） */
async function pastConversation(page: Page, exchanges: unknown[]) {
  await page.route("**/api/conversations", (route) =>
    route.fulfill({ json: { conversations: [{ conversation_id: conversationId, title: "前の会話", last_asked_at: "2025-11-14T12:02:00Z" }] } }),
  );
  await page.route(`**/api/conversations/${conversationId}`, (route) => route.fulfill({ json: { conversation_id: conversationId, exchanges } }));
}

/** 会話に出た、時刻と自分の発言を、上から順に */
const sentLines = (page: Page) =>
  main(page).evaluate((root) => [...root.querySelectorAll(".sent-at, .question")].map((line) => `${line.classList.contains("question") ? "発言" : "時刻"}:${line.textContent}`));

/** 右上のアイコンからガイドを始め、売上を店舗別に見るまで選ぶ */
async function guideToResult(page: Page) {
  await page.getByRole("button", { name: "ガイド", exact: true }).click();
  for (const [prompt, choice] of [
    ["何の数字を見ますか？", "売上"],
    ["どう分けて見ますか？", "店舗別"],
    ["もう 1 つ分けますか？", "分けない"],
    ["いつの数字ですか？", "今月"],
    ["ほかの月と比べますか？", "比べない"],
  ] as const) {
    await panel(page).getByRole("group", { name: prompt }).getByRole("button", { name: choice, exact: true }).click();
  }
}

test("T-218: 自分の発言の前に、送った時刻が出る", async ({ page }) => {
  await login(page);
  await ask(page, "月別の店舗売上を見せて");
  await expect(page.getByText(answer)).toBeVisible();
  const lines = await sentLines(page);
  expect(lines).toHaveLength(2);
  expect(lines[0]).toMatch(/^時刻:今日 \d{1,2}:\d{2}$/);
  expect(lines[1]).toBe("発言:月別の店舗売上を見せて");

  // ガイドで選んだものの前にも、1 つずつ出る
  await guideToResult(page);
  await expect(main(page).locator(".question")).toHaveCount(6);
  await expect(main(page).locator(".sent-at")).toHaveCount(6);

  // 過去の会話を開いても出る。ガイドの答えが返る前に読み直すと、保存されないので、答えを待つ
  await expect(main(page).locator(".answer")).toHaveCount(2);
  await page.reload();
  await page.locator(".history-item", { hasText: "月別の店舗売上を見せて" }).first().click();
  await expect(main(page).locator(".sent-at")).toHaveCount(6);
  await expect(main(page).locator(".sent-at").first()).toHaveText(/^今日 \d{1,2}:\d{2}$/);
});

test("T-218: 前の日より古い発言は日付も出し、時刻のない古い記録には出さない", async ({ page }) => {
  const reply = { conversation_id: conversationId, outcome: "refused_out_of_scope", message: "返事です。" };
  await pastConversation(page, [
    { question: "前の質問", asked_at: "2025-11-14T12:02:00Z", reply },
    { question: "ガイドの質問", asked_at: "2025-11-14T12:05:00Z", reply, steps: [{ prompt: "何の数字を見ますか？", answer: "売上" }] },
  ]);
  await login(page);
  await page.locator(".history-item", { hasText: "前の会話" }).click();
  await expect(main(page).locator(".question")).toHaveCount(2);
  expect(await sentLines(page)).toEqual(["時刻:2025年11月14日 21:02", "発言:前の質問", "発言:売上"]);
});

test("T-219: 答えの前に、かかった時間が出る", async ({ page }) => {
  await login(page);
  for (const [elapsed, shown] of [
    [200, "完了 1s"],
    [2300, "完了 2s"],
    [65000, "完了 1m 5s"],
  ] as const) {
    await page.unroute("**/api/chat");
    await replyWith(page, { elapsed_ms: elapsed }, `${elapsed} の返事`);
    await ask(page, `${elapsed} の質問`);
    const exchange = main(page).locator(".exchange").last();
    await expect(exchange.locator(".elapsed")).toHaveText(shown);
    // 時間は、答えの前
    // 2 つの位置は、同じ瞬間に測る（別々に測ると、間に会話の送りが動いてずれる）
    const [elapsedTop, answerTop] = await exchange.evaluate((el) => [".elapsed", ".answer"].map((s) => el.querySelector(s)!.getBoundingClientRect().top));
    expect(elapsedTop).toBeLessThan(answerTop!);
  }

  // 時間がない返事と、失敗した質問には出ない
  await page.unroute("**/api/chat");
  await replyWith(page);
  await ask(page, "時間のない質問");
  await expect(main(page).locator(".exchange").last().locator(".answer")).toBeVisible();
  await expect(main(page).locator(".exchange").last().locator(".elapsed")).toHaveCount(0);
  await page.unroute("**/api/chat");
  await page.route("**/api/chat", (route) => route.fulfill({ status: 502, json: { code: "ai_unavailable", message: "失敗しました。" } }));
  await ask(page, "失敗する質問");
  await expect(page.getByText("失敗しました。")).toBeVisible();
  await expect(main(page).locator(".exchange").last().locator(".elapsed")).toHaveCount(0);
});

test("T-219: 過去の会話を開いても、かかった時間が出る", async ({ page }) => {
  await login(page);
  await ask(page, "競合店の売上は？");
  const shown = main(page).locator(".elapsed");
  await expect(shown).toHaveText(/^完了 \d+s$/);
  const first = await shown.textContent();
  await page.reload();
  await page.locator(".history-item", { hasText: "競合店の売上は？" }).first().click();
  await expect(shown).toHaveText(first!);
});

test("T-221: 発言が 3 つ以上になると、左端の目印が出て、押すとその発言へ移動する", async ({ page }) => {
  await login(page);
  await replyWith(page, {}, "長い返事の行です。\n".repeat(60));
  for (const n of [1, 2]) {
    await ask(page, `${n} 番の質問`);
    await expect(main(page).locator(".exchange")).toHaveCount(n);
  }
  await expect(rail(page)).toBeHidden();
  await ask(page, "3 番の質問");
  await expect(rail(page).getByRole("button")).toHaveCount(3);

  const first = main(page).locator(".question").first();
  await expect(first).not.toBeInViewport();
  await rail(page).getByRole("button", { name: "1 番目の発言へ移動: 1 番の質問" }).click();
  await expect(first).toBeInViewport();
  await expect(rail(page).getByRole("button").first()).toHaveAttribute("aria-current", "location");

  // 会話の列の左に置けない幅では出さない
  await page.setViewportSize({ width: 900, height: 700 });
  await expect(rail(page)).toBeHidden();
  await page.setViewportSize({ width: 1280, height: 720 });
  await expect(rail(page)).toBeVisible();

  await page.getByRole("button", { name: "新しいセッション" }).click();
  await expect(rail(page)).toBeHidden();
});

test("T-222: 回答を待つ間は、回る輪と待ちの文を出す", async ({ page }) => {
  await login(page);
  let release = () => {};
  const held = new Promise<void>((resolve) => (release = resolve));
  await page.route("**/api/chat", async (route) => {
    await held;
    await route.fulfill({ json: { conversation_id: conversationId, outcome: "refused_out_of_scope", message: "返事です。" } });
  });
  await ask(page, "待たせる質問");
  await expect(page.getByRole("status")).toHaveText("回答を作っています…");
  const spinner = main(page).locator(".spinner");
  await expect(spinner).toBeVisible();
  await expect(spinner).toHaveAttribute("aria-hidden", "true");
  release();
  await expect(page.getByText("返事です。")).toBeVisible();
  await expect(spinner).toHaveCount(0);
});

test("T-223: ガイドで結果を出すと、区切り線が出る", async ({ page }) => {
  await login(page);
  const divider = main(page).locator(".divider");
  await guideToResult(page);
  await expect(divider).toHaveText("結果が出ました。ガイドを終了します。");

  // 文章の質問には出ない
  await ask(page, "競合店の売上は？");
  await expect(main(page).locator(".exchange")).toHaveCount(2);
  await expect(main(page).locator(".exchange").last().locator(".answer")).toBeVisible();
  await expect(divider).toHaveCount(1);
});

test("T-224: 左の欄の過去の会話の上に見出しが出て、会話がないときは案内が出る", async ({ page }) => {
  // 初めての Google アカウントは、過去の会話がない
  await loginWithGoogle(page);
  const heading = page.getByRole("heading", { name: "セッション" });
  const note = page.getByText("会話をすると、ここに並びます。");
  await expect(heading).toBeVisible();
  await expect(note).toBeVisible();
  await ask(page, "競合店の売上は？");
  await expect(page.locator(".history-item")).toHaveCount(1);
  await expect(note).toBeHidden();

  // 見出しを押すと畳める。読み直しても畳んだまま
  const item = page.locator(".history-item");
  await heading.getByRole("button").click();
  await expect(item).toBeHidden();
  await page.reload();
  await expect(heading.getByRole("button")).toHaveAttribute("aria-expanded", "false");
  await heading.getByRole("button").click();
  await expect(item).toBeVisible();

  await page.getByRole("button", { name: "サイドパネルを閉じる" }).click();
  await expect(heading).toBeHidden();
});

test("T-228: 読み上げ用に、話した側の見出しがある（画面には出ない）", async ({ page }) => {
  await login(page);
  await ask(page, "月別の店舗売上を見せて");
  await expect(main(page).locator(".answer")).toBeVisible();
  const headings = main(page).getByRole("heading", { level: 2 });
  await expect(headings).toHaveText(["あなたの発言", "StoreChat の回答"]);
  // 画面には出ない（1px に畳む）
  expect((await headings.first().boundingBox())!.width).toBeLessThanOrEqual(1);

  // ガイドの質問と、選んだものにも付く
  await guideToResult(page);
  await expect(main(page).locator(".answer")).toHaveCount(2);
  const guided = Array.from({ length: 5 }, () => ["StoreChat の質問", "あなたの発言"]).flat();
  // 結果の後の「レポートにまとめますか？」も、StoreChat の質問（ADR-0059）
  await expect(headings).toHaveText(["あなたの発言", "StoreChat の回答", ...guided, "StoreChat の回答", "StoreChat の質問"]);
});
