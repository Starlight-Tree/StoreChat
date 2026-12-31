// 会話のページ（C-12・C-18。docs/adr/0086-conversation-page.md）。最初の画面から質問を送ると /c/<会話の番号> へ移り、「戻る」で戻れる。
// AI は呼ばず、決まった返事（E2E の偽の AI）か、差し替えた返事を使う。発注点は、E2E の DB に無いので差し替える。
import { expect, test, type Page } from "@playwright/test";
import { ask, expectNoViolations, loginWithGoogle, waitForScrollToSettle } from "./helpers";

const SALES = "直近 4 週の地域別の売上は？";
const REFUSED = "競合店の売上は？";
const refusal = "競合店の売上は、このアプリのデータにありません。推測では答えません。";
const CONVERSATION = /\/c\/[0-9a-f-]{36}$/;

const exchanges = (page: Page) => page.locator(".exchange");
const home = (page: Page) => page.getByRole("heading", { level: 1, name: /^ほしのきマート/ });
const strip = (page: Page) => page.locator(".home-strip");
const backHome = (page: Page) => page.getByRole("button", { name: "ホーム", exact: true });
const width = async (page: Page, selector: string) => Math.round((await page.locator(selector).first().boundingBox())?.width ?? 0);

async function stubReorder(page: Page) {
  await page.route("**/api/inventory/reorder-points**", (route) =>
    route.fulfill({ json: { as_of: "2026-11-30", total: 20, out_of_stock: 1, high_risk: 2, medium_risk: 5, low_risk: 9, rows: [], top_risk: [], top_out: [] } }),
  );
}

test("T-721: 最初の画面から質問を送ると、会話のページに移る。「戻る」で最初の画面に、「進む」で同じ会話に戻る", async ({ page }) => {
  await loginWithGoogle(page);
  await expect(page).toHaveURL(/\/$/);
  await ask(page, REFUSED);
  await expect(page.getByText(refusal)).toBeVisible();
  await expect(page).toHaveURL(CONVERSATION);
  const url = page.url();

  await page.goBack();
  await expect(page).toHaveURL(/\/$/);
  await expect(home(page)).toBeVisible();
  await expect(exchanges(page)).toHaveCount(0);

  await page.goForward();
  await expect(page).toHaveURL(url);
  await expect(exchanges(page)).toHaveCount(1);
  await expect(page.getByText(refusal)).toBeVisible();

  // 続けて質問しても、同じページのまま
  await ask(page, REFUSED);
  await expect(exchanges(page)).toHaveCount(2);
  await expect(page).toHaveURL(url);
});

test("T-722: 会話のページは、開き直しても、番号だけの前の URL（/?c=）からでも、同じ会話が出る", async ({ page }) => {
  await loginWithGoogle(page);
  await ask(page, REFUSED);
  await expect(page.getByText(refusal)).toBeVisible();
  const url = page.url();

  await page.reload();
  await expect(exchanges(page)).toHaveCount(1);
  await expect(page.getByText(refusal)).toBeVisible();

  await page.goto(`/?c=${url.split("/").pop()}`);
  await expect(page).toHaveURL(url);
  await expect(exchanges(page)).toHaveCount(1);
});

test("T-723: 開けない会話の URL では、知らせを出して最初の画面に戻す。番号の形でない URL は、最初の画面へ送る", async ({ page }) => {
  await loginWithGoogle(page);
  await page.goto("/c/00000000-0000-4000-8000-000000000000");
  await expect(page.getByText("会話を開けませんでした。")).toBeVisible();
  await expect(page).toHaveURL(/\/$/);
  await expect(home(page)).toBeVisible();

  await page.goto("/c/abc");
  await expect(page).toHaveURL(/\/$/);
  await expect(page.getByText("会話を開けませんでした。")).toBeHidden();
});

test("T-724: 答えを待つ間に「戻る」と、最初の画面に戻る。遅れて届いた答えは、最初の画面に出ない", async ({ page }) => {
  await loginWithGoogle(page);
  let release = () => {};
  const held = new Promise<void>((resolve) => {
    release = resolve;
  });
  await page.route("**/api/chat", async (route) => {
    await held;
    await route.continue();
  });
  await ask(page, REFUSED);
  await expect(page).toHaveURL(CONVERSATION);
  await page.goBack();
  await expect(home(page)).toBeVisible();

  const answered = page.waitForResponse((response) => response.url().endsWith("/api/chat"));
  release();
  await answered;
  // 履歴には入る（答えは保存されている）が、最初の画面はそのまま
  await expect(page.getByRole("navigation", { name: "過去の会話" }).getByRole("button", { name: REFUSED }).first()).toBeAttached();
  await expect(exchanges(page)).toHaveCount(0);
  await expect(page).toHaveURL(/\/$/);
  await expect(home(page)).toBeVisible();
  await expect(page.getByLabel("質問を入力")).toBeEnabled();
});

test("T-725: 会話のページの上の帯に、「ホーム」と、追っている指標の数が出る。「ホーム」で最初の画面に戻り、「戻る」で会話に戻れる", async ({ page }) => {
  await stubReorder(page);
  await loginWithGoogle(page);
  await expect(strip(page)).toHaveCount(0);
  await ask(page, REFUSED);
  await expect(page.getByText(refusal)).toBeVisible();

  await expect(strip(page)).toContainText("ほしのきマート 全店舗・11/30 時点");
  const numbers = page.getByRole("list", { name: "ホームの数字" }).getByRole("listitem");
  await expect(numbers).toHaveCount(4);
  // 値まで出すのは、最初の指標だけ。ほかは前年比だけ
  await expect(numbers.nth(0)).toHaveText(/^売上.*万円[+-]\d+\.\d%$/);
  await expect(numbers.nth(1)).toHaveText(/^客数[+-]\d+\.\d%$/);
  await expect(numbers.nth(3)).toHaveText("欠品リスク高 2");

  // 会話のページを開き直しても、帯の数が出る
  await page.reload();
  await expect(numbers).toHaveCount(4);

  await backHome(page).click();
  await expect(page).toHaveURL(/\/$/);
  await expect(home(page)).toBeVisible();
  await expect(strip(page)).toHaveCount(0);
  await page.goBack();
  await expect(page).toHaveURL(CONVERSATION);
  await expect(exchanges(page)).toHaveCount(1);
});

test("T-726: 広い画面では、答えの列と入力欄が 1280px まで広がり、グラフと、7 行までの表が並ぶ。狭い画面では 736px で、グラフと表を切り替える。途中の幅でも、列と入力欄の端がそろう", async ({ page }) => {
  await page.setViewportSize({ width: 1920, height: 1080 });
  await loginWithGoogle(page);
  await ask(page, SALES);
  // 広い画面では、最初の画面の右のパネルに出るので、会話のページへ移る（docs/adr/0094-conversation-panel.md）
  await page.getByRole("button", { name: "広げる", exact: true }).click();
  const card = exchanges(page).first();
  await expect(card.getByRole("group", { name: "根拠" })).toBeVisible();
  expect(await width(page, ".exchange")).toBe(1280);
  expect(await width(page, "form.composer")).toBe(1280);
  await expect(card.locator(".result-pair").getByRole("table")).toBeVisible();
  await expect(card.locator(".result-pair .recharts-surface").first()).toBeVisible();
  await expect(card.getByRole("button", { name: "表", exact: true })).toHaveCount(0);
  await waitForScrollToSettle(page);
  await expectNoViolations(page, "会話のページ（広い画面）");

  // 8 行以上の表は、広い画面でも、グラフと切り替える
  const reply = (await (await page.request.get(`/api/conversations/${page.url().split("/").pop()}`)).json()) as { exchanges: { reply: { result: { rows: object[] } } }[] };
  const [first] = reply.exchanges[0]!.reply.result.rows;
  await page.route("**/api/conversations/*", async (route) => {
    reply.exchanges[0]!.reply.result.rows = Array.from({ length: 8 }, () => first!);
    await route.fulfill({ json: reply });
  });
  await page.reload();
  await expect(card.getByRole("button", { name: "表", exact: true })).toBeVisible();
  await expect(page.locator(".result-pair")).toHaveCount(0);
  await page.unroute("**/api/conversations/*");
  await page.reload();
  await expect(page.locator(".result-pair")).toBeVisible();

  // 1280px まで広げられない幅でも、列と入力欄の左右の端がそろう
  await page.setViewportSize({ width: 1440, height: 900 });
  const [column, form] = [await page.locator(".exchange").first().boundingBox(), await page.locator("form.composer").boundingBox()];
  expect(column!.width).toBeLessThan(1280);
  expect([form!.x, form!.width]).toEqual([column!.x, column!.width]);

  await page.setViewportSize({ width: 1100, height: 800 });
  await expect(card.getByRole("button", { name: "表", exact: true })).toBeVisible();
  await expect(card.getByRole("table")).toHaveCount(0);
  expect(await width(page, ".exchange")).toBe(736);
});

test("T-727: レポートの左の欄から過去の会話を開くと、会話のページに移る。開いている会話を削除すると、最初の画面に戻り、「戻る」でも消した会話を開かない", async ({ page }) => {
  await loginWithGoogle(page);
  await ask(page, REFUSED);
  await expect(page.getByText(refusal)).toBeVisible();
  const url = page.url();

  await page.goto("/reports");
  await page.getByRole("navigation", { name: "過去の会話" }).getByRole("button", { name: REFUSED }).first().click();
  await expect(page).toHaveURL(url);
  await expect(exchanges(page)).toHaveCount(1);

  await page.locator(".history-item", { hasText: REFUSED }).hover();
  await page.getByRole("button", { name: `「${REFUSED}」の操作` }).click();
  await page.getByRole("button", { name: "削除", exact: true }).click();
  await page.getByRole("alertdialog").getByRole("button", { name: "削除する" }).click();
  await expect(page).toHaveURL(/\/$/);
  await expect(exchanges(page)).toHaveCount(0);
  await page.goBack();
  await expect(page).toHaveURL(/\/reports/);
});

test("T-728: 答えが出たあとに、Next.js が URL を一瞬書き戻しても、会話を読み直さず、答えは消えない", async ({ page }) => {
  await loginWithGoogle(page);
  await ask(page, REFUSED);
  await expect(page.getByText(refusal)).toBeVisible();
  const read: string[] = [];
  page.on("request", (request) => {
    if (/\/api\/conversations\/./.test(request.url())) read.push(request.url());
  });
  // URL を続けて替えたときに、Next.js がする書き戻しと同じ順: 前の URL になり、画面に反映されたあと、今の URL に戻る
  await page.evaluate(async () => {
    const here = window.location.pathname;
    window.history.replaceState(null, "", "/c/11111111-2222-4333-8444-555555555555");
    await new Promise((resolve) => setTimeout(resolve, 500));
    window.history.replaceState(null, "", here);
    await new Promise((resolve) => setTimeout(resolve, 500));
  });
  await expect(page).toHaveURL(CONVERSATION);
  await expect(page.getByText(refusal)).toBeVisible();
  await expect(exchanges(page)).toHaveCount(1);
  expect(read).toEqual([]);
});
