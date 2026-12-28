// 覚えている設定（C-20。docs/adr/0077-remembered-answers.md）。AI は backend/e2e/fakeai の決まった返事、データは backend/e2e/fixture.sql。
// ほかのテストの聞き返しを変えないように、毎回、初めての Google アカウントで入る。
import { expect, test, type Page } from "@playwright/test";
import type { GuideRequest } from "../lib/api";
import { ask, expectNoViolations, login, loginWithGoogle } from "./helpers";

const QUESTION = "先月の売上は？";
const ANSWER = "先月の店舗別で";
const ASKED = "何ごとに見ますか？ 例えば「先月の店舗別の売上」のように聞いてください。";
const FORGOTTEN = "消しました。次は、また聞き返します。";
const UNCHANGED = "変えられませんでした。通信を確かめて、もう一度お試しください。";

const exchange = (page: Page, index: number) => page.locator(".exchange").nth(index);
const note = (page: Page, index: number, name: "覚えました" | "覚えている設定") => exchange(page, index).getByRole("group", { name, exact: true });
const row = (page: Page, asked: string) => page.getByRole("row").filter({ has: page.getByRole("rowheader", { name: asked, exact: true }) });
const comparison = (page: Page, name: string) => page.getByRole("radiogroup", { name: "比べ方" }).getByRole("radio", { name: new RegExp(`^${name}`) });

/** 聞き返しに答えて、「店舗別」を覚えさせる */
async function answerTheQuestion(page: Page) {
  await ask(page, QUESTION);
  await expect(exchange(page, 0).locator(".answer")).toHaveText(ASKED);
  await ask(page, ANSWER);
  await expect(exchange(page, 1).locator(".answer")).toHaveText("店舗別の売上です。");
}

/** 商品の候補を選んだのと同じ条件を送って、商品の答えを覚えさせる */
async function rememberProduct(page: Page, word: string) {
  const request: GuideRequest = { topic: "sales", group_by: ["month"], period: "last_3_months", product_ids: [101], product_word: word, remember: true };
  expect((await page.request.post("/api/guide", { data: request })).status()).toBe(200);
}

async function openPreferences(page: Page) {
  await page.goto("/preferences");
  await expect(page.getByRole("heading", { name: "覚えている設定", level: 1 })).toBeVisible();
}

test("T-616: 聞き返しに答えると「覚えました」、次に同じことを聞くと「覚えている設定」が出て、消すと、また聞き返す", async ({ page }) => {
  await loginWithGoogle(page);
  await answerTheQuestion(page);
  await expect(exchange(page, 0).getByRole("button", { name: "消す" })).toHaveCount(0);
  await expect(note(page, 1, "覚えました")).toContainText("売上は、店舗別");
  // 答えの文の下で、グラフより上
  const order = await exchange(page, 1).evaluate((root) =>
    [...root.querySelectorAll('.answer, [aria-label="覚えました"], [aria-label="根拠"]')].map((node) => node.getAttribute("aria-label") ?? "答え"),
  );
  expect(order).toEqual(["答え", "覚えました", "根拠"]);

  await ask(page, QUESTION);
  await expect(exchange(page, 2).locator(".answer")).toHaveText("店舗別の売上です。");
  await expect(note(page, 2, "覚えている設定")).toContainText("売上は、店舗別");

  // 同じ設定の行は、前の答えの分も替わる
  await note(page, 2, "覚えている設定").getByRole("button", { name: "消す" }).click();
  await expect(exchange(page, 2).getByText(FORGOTTEN)).toBeVisible();
  await expect(exchange(page, 1).getByText(FORGOTTEN)).toBeVisible();
  await expect(page.locator(".exchange").getByRole("button", { name: "消す" })).toHaveCount(0);

  await ask(page, QUESTION);
  await expect(exchange(page, 3).locator(".answer")).toHaveText(ASKED);
});

test("T-616: 比べ方の行は、消すと「比べません」に替わる。消せなかったときは、そのことが出て、行は残る", async ({ page }) => {
  await loginWithGoogle(page);
  expect((await page.request.put("/api/preferences/compare", { data: { compare: "previous_month" } })).status()).toBe(204);
  await ask(page, ANSWER);
  await expect(exchange(page, 0).locator(".answer")).toHaveText("いちばん減ったのは、新宿店（-1,200 円、-46.2%）です。店舗別の売上と、前月比です。");
  const used = note(page, 0, "覚えている設定");
  await expect(used).toContainText("ひと月の売上は、前の月と比べる");

  await page.route("**/api/preferences/*", (route) => route.fulfill({ status: 500, json: { code: "internal", message: "失敗" } }), { times: 1 });
  await used.getByRole("button", { name: "消す" }).click();
  await expect(exchange(page, 0).getByRole("alert")).toHaveText("消せませんでした。通信を確かめて、もう一度お試しください。");
  await used.getByRole("button", { name: "消す" }).click();
  await expect(exchange(page, 0).getByText("消しました。次からは、比べません。")).toBeVisible();
  await expect(exchange(page, 0).getByRole("alert")).toHaveCount(0);

  await ask(page, ANSWER);
  await expect(exchange(page, 1).locator(".answer")).toHaveText("店舗別の売上です。");
});

test("T-617: 過去の会話を開くと、覚えた設定の行は出るが、「消す」は出ない", async ({ page }) => {
  await loginWithGoogle(page);
  await answerTheQuestion(page);
  await expect(note(page, 1, "覚えました")).toBeVisible();

  await page.reload();
  await page.locator(".history-item", { hasText: QUESTION }).first().click();
  await expect(note(page, 1, "覚えました")).toContainText("売上は、店舗別");
  await expect(page.locator(".exchange").getByRole("button", { name: "消す" })).toHaveCount(0);
});

test("T-618: 「覚えている設定」のページで、1 件ずつも全部も消せる。比べ方は、開き直しても残る", async ({ page }) => {
  await loginWithGoogle(page);
  await openPreferences(page);
  await expect(page.getByText("覚えている答えは、まだありません。")).toBeVisible();
  await expect(page.getByRole("button", { name: "全部消す" })).toHaveCount(0);
  await expect(comparison(page, "比べない")).toBeChecked();

  for (const word of ["牛", "牛乳", "1L"]) await rememberProduct(page, word);
  await openPreferences(page);
  // 新しい順
  await expect(page.getByRole("rowheader")).toHaveText(["「1L」は、どの商品か", "「牛乳」は、どの商品か", "「牛」は、どの商品か"]);
  await expect(row(page, "「牛乳」は、どの商品か")).toContainText("牛乳 1L");

  await page.getByRole("button", { name: "「牛乳」は、どの商品かを消す" }).click();
  await expect(page.getByRole("rowheader")).toHaveText(["「1L」は、どの商品か", "「牛」は、どの商品か"]);
  await expect(page.getByRole("status")).toHaveText(FORGOTTEN);
  await comparison(page, "前年の同じ月").check();
  await expect(page.getByRole("status")).toHaveText("比べ方を変えました。");
  await openPreferences(page);
  await expect(page.getByRole("rowheader")).toHaveCount(2);
  await expect(comparison(page, "前年の同じ月")).toBeChecked();

  await page.getByRole("button", { name: "全部消す" }).click();
  await expect(page.getByText("覚えている答えは、まだありません。")).toBeVisible();
  await openPreferences(page);
  await expect(page.getByRole("rowheader")).toHaveCount(0);
  await expect(comparison(page, "前年の同じ月")).toBeChecked();
});

test("T-618: 変えられなかったときは、そのことが出て、表示は変わらない", async ({ page }) => {
  await loginWithGoogle(page);
  await rememberProduct(page, "牛乳");
  await openPreferences(page);
  await page.route("**/api/preferences**", (route) => route.fulfill({ status: 500, json: { code: "internal", message: "失敗" } }));
  await page.route("**/api/preferences/*", (route) => route.fulfill({ status: 500, json: { code: "internal", message: "失敗" } }));

  await page.getByRole("button", { name: "「牛乳」は、どの商品かを消す" }).click();
  await expect(page.getByRole("main").getByRole("alert")).toHaveText(UNCHANGED);
  await page.getByRole("button", { name: "全部消す" }).click();
  await expect(page.getByRole("main").getByRole("alert")).toHaveText(UNCHANGED);
  await expect(page.getByRole("rowheader")).toHaveCount(1);
  await comparison(page, "前の月").click();
  await expect(page.getByRole("main").getByRole("alert")).toHaveText(UNCHANGED);
  await expect(comparison(page, "比べない")).toBeChecked();
});

test("T-619: メニューの「覚えている設定」は、店長にも出る。追っている指標の名前と、最初の画面へのリンクが出る", async ({ page }) => {
  await page.goto("/login");
  await page.getByLabel("メールアドレス").fill(process.env.E2E_MANAGER_EMAIL ?? "");
  await page.getByLabel("パスワード").fill(process.env.E2E_PASSWORD ?? "");
  await page.getByRole("button", { name: "ログイン", exact: true }).click();
  await page.getByRole("button", { name: "manager", exact: true }).click();
  await page.getByRole("link", { name: "覚えている設定" }).click();
  await expect(page.getByRole("heading", { name: "覚えている設定", level: 1 })).toBeVisible();

  const tracked = page.getByRole("region", { name: "追っている指標" });
  await expect(tracked).toContainText("売上・客数・客単価・欠品リスク");
  await tracked.getByRole("link", { name: "最初の画面で変える" }).click();
  await expect(page.getByLabel("質問を入力")).toBeVisible();
});

test("T-619: ログインしていなければ、ログインの画面へ移る", async ({ page }) => {
  await page.goto("/preferences");
  await expect(page).toHaveURL(/\/login$/);
  // 本部のアカウントでも、同じメニューから開ける
  await login(page);
  await page.getByRole("button", { name: process.env.E2E_NAME ?? "", exact: true }).click();
  await expect(page.getByRole("link", { name: "覚えている設定" })).toBeVisible();
});

for (const scheme of ["light", "dark"] as const) {
  const name = scheme === "light" ? "ライト" : "ダーク";
  test.describe(name, () => {
    test.use({ colorScheme: scheme });
    test(`T-620: 覚えた設定の行と「覚えている設定」のページは、自動検査の違反がない（${name}）`, async ({ page }) => {
      await loginWithGoogle(page);
      await openPreferences(page);
      await expectNoViolations(page, "何も覚えていないページ");
      await page.goto("/");
      await answerTheQuestion(page);
      const remembered = note(page, 1, "覚えました");
      await expect(remembered).toBeVisible();
      await expectNoViolations(page, "覚えた行");
      await remembered.getByRole("button", { name: "消す" }).click();
      await expect(exchange(page, 1).getByText(FORGOTTEN)).toBeVisible();
      await expectNoViolations(page, "消した行");
      await rememberProduct(page, "牛乳");
      await openPreferences(page);
      await expect(page.getByRole("rowheader")).toHaveCount(1);
      await expectNoViolations(page, "覚えている設定のページ");
    });
  });
}

test("T-618: 比べ方を続けて選び、1 つ目だけ失敗しても、表示は、覚えた 2 つ目のまま", async ({ page }) => {
  await loginWithGoogle(page);
  await openPreferences(page);
  await page.route("**/api/preferences/compare", async (route) => {
    await new Promise((resolve) => setTimeout(resolve, 500)); // 返事の前に、2 つ目を選ぶ
    await route.fulfill({ status: 500, json: { code: "internal", message: "失敗" } });
  }, { times: 1 });
  await comparison(page, "前の月").click();
  await comparison(page, "前年の同じ月").click();
  await expect(page.getByRole("status")).toHaveText("比べ方を変えました。");
  await expect(comparison(page, "前年の同じ月")).toBeChecked();
  await openPreferences(page);
  await expect(comparison(page, "前年の同じ月")).toBeChecked();
});
