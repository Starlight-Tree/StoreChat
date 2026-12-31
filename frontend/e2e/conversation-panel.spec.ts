// 会話のパネル（C-01・C-12・C-18。docs/adr/0094-conversation-panel.md）。幅 1280px 以上では、最初の画面で聞いた答えが、右のパネルに出る。
// AI は呼ばず、決まった返事（E2E の偽の AI）か、ボタンの質問の答えか、差し替えた返事を使う。
import { expect, test, type Page } from "@playwright/test";
import { ask, expectNoViolations, guideIcon, loginWithGoogle } from "./helpers";

const REFUSED = "競合店の売上は？";
const refusal = "競合店の売上は、このアプリのデータにありません。推測では答えません。";
const CONVERSATION = /\/c\/[0-9a-f-]{36}$/;
const NOVEMBER = { period: { from: "2026-11-01", to: "2026-11-30" }, compare_period: { from: "2025-11-01", to: "2025-11-30" } };

const panel = (page: Page) => page.getByRole("complementary", { name: "会話", exact: true });
const exchanges = (page: Page) => page.locator(".exchange");
const home = (page: Page) => page.getByRole("heading", { level: 1, name: /^ほしのきマート/ });
const input = (page: Page) => page.getByLabel("質問を入力");
const button = (page: Page, name: string) => page.getByRole("button", { name, exact: true });
/** 最初の画面のまとめの、質問のボタン */
const homeAsk = (page: Page, name: string) => page.getByRole("group", { name: "質問の例" }).getByRole("button", { name, exact: true });

/** API の返事を、決まった答えに差し替える */
const answerWith = (page: Page, message: string, result: unknown) =>
  page.route("**/api/chat", (route) =>
    route.fulfill({ json: { conversation_id: "3f2b8c1a-5d4e-4a7b-9c6d-1e2f3a4b5c6d", answer_id: 1, outcome: "answered", message, result } }),
  );

const FIRST_STEP = "何の数字を見ますか？";
const guideStep = (page: Page, prompt: string) => page.getByRole("group", { name: prompt });
/** ガイドで、今月の売上を店舗別に見る質問を選ぶ（開いたあと） */
async function pickSalesByStore(page: Page) {
  for (const [prompt, choice] of [
    [FIRST_STEP, "売上"],
    ["どう分けて見ますか？", "店舗別"],
    ["もう 1 つ分けますか？", "分けない"],
    ["いつの数字ですか？", "今月"],
    ["ほかの月と比べますか？", "比べない"],
  ] as const) {
    await guideStep(page, prompt).getByRole("button", { name: choice, exact: true }).click();
  }
}

/** パネルの右の端から、はみ出している要素の数 */
const overflowing = (page: Page) =>
  panel(page).evaluate((root) => {
    const edge = root.getBoundingClientRect().right;
    return [...root.querySelectorAll("*")].filter((item) => !item.closest("svg") && item.getClientRects().length > 0 && item.getBoundingClientRect().right > edge + 1).length;
  });

test.use({ viewport: { width: 1440, height: 900 } });

test("T-779: 広い画面で最初の画面から質問を送ると、右のパネルに答えが出て、最初の画面の文と指標が残る", async ({ page }) => {
  await loginWithGoogle(page);
  await expect(panel(page)).toHaveCount(0);
  await homeAsk(page, "どの店舗で？").click();

  await expect(panel(page).locator(".answer")).toBeVisible();
  await expect(panel(page).getByRole("group", { name: "根拠" })).toBeVisible();
  await expect(page).toHaveURL(/\/$/);
  await expect(home(page)).toBeVisible();
  await expect(page.getByText(/^11 月の売上は前年より/)).toBeVisible();
  await expect(page.getByRole("region", { name: "ホームの指標" })).toBeVisible();
  // 入力欄は、パネルの中の 1 つだけ
  await expect(input(page)).toHaveCount(1);
  await expect(panel(page).getByLabel("質問を入力")).toBeVisible();
  await expect(homeAsk(page, "どの店舗で？")).toHaveAttribute("aria-current", "true");
  await expect(homeAsk(page, "どのカテゴリで？")).not.toHaveAttribute("aria-current");
});

test("T-779: 1280px から右のパネルに、1279px では会話のページに出る", async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 900 });
  await loginWithGoogle(page);
  await ask(page, REFUSED);
  await expect(panel(page).getByText(refusal)).toBeVisible();

  await page.setViewportSize({ width: 1279, height: 900 });
  await page.goto("/");
  await ask(page, REFUSED);
  await expect(page.getByText(refusal)).toBeVisible();
  await expect(page).toHaveURL(CONVERSATION);
  await expect(panel(page)).toHaveCount(0);
  await expect(button(page, "パネルに戻す")).toBeHidden();
});

test("T-780: 「広げる」で会話のページに移り、「戻る」「進む」「パネルに戻す」「×」で行き来できる", async ({ page }) => {
  await loginWithGoogle(page);
  await ask(page, REFUSED);
  await expect(panel(page).getByText(refusal)).toBeVisible();

  await button(page, "広げる").click();
  await expect(page).toHaveURL(CONVERSATION);
  const url = page.url();
  await expect(panel(page)).toHaveCount(0);
  await expect(exchanges(page)).toHaveCount(1);
  await expect(page.getByRole("list", { name: "ホームの数字" })).toBeVisible();

  await page.goBack();
  await expect(page).toHaveURL(/\/$/);
  await expect(panel(page).getByText(refusal)).toBeVisible();
  await expect(home(page)).toBeVisible();
  await page.goForward();
  await expect(page).toHaveURL(url);
  await expect(panel(page)).toHaveCount(0);
  await expect(page.getByText(refusal)).toBeVisible();

  await button(page, "パネルに戻す").click();
  await expect(page).toHaveURL(/\/$/);
  await expect(panel(page).getByText(refusal)).toBeVisible();

  // 閉じると、入力欄は最初の画面に戻る。会話は、過去の会話から開ける
  await button(page, "パネルを閉じる").click();
  await expect(panel(page)).toHaveCount(0);
  await expect(page).toHaveURL(/\/$/);
  await expect(exchanges(page)).toHaveCount(0);
  await expect(page.locator(".home-card").getByLabel("質問を入力")).toBeVisible();
  await page.getByRole("navigation", { name: "過去の会話" }).getByRole("button", { name: REFUSED }).first().click();
  await expect(page).toHaveURL(url);
  await expect(page.getByText(refusal)).toBeVisible();
});

test("T-780: パネルを開いたまま画面を狭くすると、会話のページに移る", async ({ page }) => {
  await loginWithGoogle(page);
  await ask(page, REFUSED);
  await expect(panel(page).getByText(refusal)).toBeVisible();
  await page.setViewportSize({ width: 1200, height: 900 });
  await expect(page).toHaveURL(CONVERSATION);
  await expect(panel(page)).toHaveCount(0);
  await expect(page.getByText(refusal)).toBeVisible();
});

test("T-781: パネルを開いたまま最初の画面のボタンを押すと、同じ会話の続きになる", async ({ page }) => {
  await loginWithGoogle(page);
  await homeAsk(page, "どの店舗で？").click();
  await expect(panel(page).locator(".answer")).toHaveCount(1);
  await homeAsk(page, "どのカテゴリで？").click();
  await expect(panel(page).locator(".answer")).toHaveCount(2);
  await expect(homeAsk(page, "どのカテゴリで？")).toHaveAttribute("aria-current", "true");
  await expect(homeAsk(page, "どの店舗で？")).not.toHaveAttribute("aria-current");

  await button(page, "広げる").click();
  await expect(page).toHaveURL(CONVERSATION);
  await page.reload();
  await expect(exchanges(page)).toHaveCount(2);
});

test("T-781: 答えを待つ間に「×」を押すと、最初の画面に戻る。遅れて届いた答えは出ない", async ({ page }) => {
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
  // 答えを待たずに、パネルが開く
  await expect(panel(page).getByRole("status")).toHaveText("回答を作っています…");
  await button(page, "パネルを閉じる").click();
  await expect(panel(page)).toHaveCount(0);

  const answered = page.waitForResponse((response) => response.url().endsWith("/api/chat"));
  release();
  await answered;
  await expect(page.getByRole("navigation", { name: "過去の会話" }).getByRole("button", { name: REFUSED }).first()).toBeAttached();
  await expect(panel(page)).toHaveCount(0);
  await expect(exchanges(page)).toHaveCount(0);
  await expect(input(page)).toBeEnabled();
});

test("T-782: パネルでは、店舗別の売上が、名前・棒・前年比の行で全部出る", async ({ page }) => {
  const names = ["新宿店", "渋谷店", "横浜港北店", "梅田店", "難波店", "堺店", "名古屋栄店", "豊田店", "博多店", "熊本店"];
  const rows = names.map((store_name, i) => ({ store_name, sales_amount: 16_000_000 - i * 600_000, compare_amount: 15_000_000, ratio: (16_000_000 - i * 600_000) / 15_000_000 }));
  await answerWith(page, "店舗別の売上と、前年同月比です。", { kind: "sales", ...NOVEMBER, group_by: ["store"], compare: "previous_year", rows });
  await loginWithGoogle(page);
  await ask(page, "店舗別の売上を、前年の同じ月と比べて");

  const chart = panel(page).getByRole("img", { name: "店舗別の売上の棒グラフ" });
  for (const name of names) await expect(chart.getByText(name, { exact: true })).toBeVisible();
  await expect(chart.getByText(/^[+-]\d+\.\d%$/)).toHaveText(["+6.7%", "+2.7%", "-1.3%", "-5.3%", "-9.3%", "-13.3%", "-17.3%", "-21.3%", "-25.3%", "-29.3%"]);
  expect(await overflowing(page)).toBe(0);
});

test("T-782: パネルでは、比べない売上の金額を、円まで出す（小さい売上も「0 万円」にならない）", async ({ page }) => {
  const rows = [14_900, 5_100, 4_000].map((sales_amount, i) => ({ store_name: ["新宿店", "渋谷店", "横浜港北店"][i], sales_amount }));
  await answerWith(page, "牛乳の、店舗別の売上です。", { kind: "sales", period: NOVEMBER.period, group_by: ["store"], rows });
  await loginWithGoogle(page);
  await ask(page, "牛乳の店舗別の売上は？");

  const chart = panel(page).getByRole("img", { name: "店舗別の売上の棒グラフ" });
  for (const text of ["14,900円", "5,100円", "4,000円"]) await expect(chart.getByText(text, { exact: true })).toBeVisible();
  await expect(chart.getByText(/^[\d,]+ 万円$/)).toHaveCount(0);
  expect(await overflowing(page)).toBe(0);
});

test("T-782: パネルでは、売れ筋の名前と金額が、全部見える", async ({ page }) => {
  const top = ["トイレットペーパー 12ロール（お徳用）", "有塩バター（プレミアム）", "いちご"].map((product_name, i) => ({ product_name, sales_amount: 5_741_613 - i * 500_000, units: 100 }));
  await answerWith(page, "売れ筋と死に筋の商品です。", { kind: "ranking", period: NOVEMBER.period, top, bottom: [{ product_name: "炭酸水 500ml", sales_amount: 9690, units: 10 }] });
  await loginWithGoogle(page);
  await ask(page, "売れ筋と死に筋は？");

  const chart = panel(page).getByRole("img", { name: "売れ筋の商品の棒グラフ" });
  for (const text of ["トイレットペーパー 12ロール（お徳用）", "5,741,613円", "有塩バター（プレミアム）", "5,241,613円", "いちご", "4,741,613円"]) await expect(chart.getByText(text, { exact: true })).toBeVisible();
  await expect(panel(page).getByText("9,690円", { exact: true })).toBeVisible();
  expect(await overflowing(page)).toBe(0);
});

test("T-782: パネルでは、売上が動いた理由の、暦・変わっていないもの・根拠を畳む。押すと出る", async ({ page }) => {
  await answerWith(page, "主に客数が減ったためです。", {
    kind: "sales_change",
    ...NOVEMBER,
    compare: "previous_year",
    sales: { now: 128618601, before: 132994421 },
    customers: { now: 92577, before: 95880, effect: -4581566 },
    spend: { now: 1389.31, before: 1387.09, effect: 205746 },
    stores: [{ name: "渋谷店", now: 13610000, before: 14494096 }],
    stores_share: 0.2,
    categories: [{ name: "乳製品", now: 27053416, before: 32045483 }],
    calendar: { effect: -658220, days: [{ kind: "weekend", now: 9, before: 10 }] },
    stockout_rate: { now: 0.0271, before: 0.0272, moved: false },
  });
  await loginWithGoogle(page);
  await ask(page, "売上が減ったのはなぜ？");

  for (const name of ["客数と客単価", "店舗", "カテゴリ"]) await expect(panel(page).getByRole("region", { name, exact: true })).toBeVisible();
  const calendar = panel(page).getByText("土日が 10 日 → 9 日");
  await expect(calendar).toBeHidden();
  await panel(page).getByText("暦・変わっていないもの・根拠", { exact: true }).click();
  await expect(calendar).toBeVisible();
  await expect(panel(page).getByText("欠品率 2.72% → 2.71%")).toBeVisible();
  await expect(panel(page).getByRole("group", { name: "根拠" })).toContainText("原因の証明ではありません");
  expect(await overflowing(page)).toBe(0);

  // 会話のページでは、畳まずに全部出る
  await button(page, "広げる").click();
  await expect(panel(page)).toHaveCount(0);
  await expect(page.getByText("土日が 10 日 → 9 日")).toBeVisible();
  await expect(page.locator("details")).toHaveCount(0);
});

test("T-783: 広い画面の最初の画面でガイドを開くと、右のパネルに最初の質問と入力欄が出る。選び終わると、同じパネルに答えが出る", async ({ page }) => {
  await loginWithGoogle(page);
  await guideIcon(page).click();
  await expect(panel(page).getByRole("heading", { name: FIRST_STEP })).toBeVisible();
  await expect(guideStep(page, FIRST_STEP).getByRole("button")).toHaveCount(8);
  // 「スタート」のような、始めるためのボタンは無い。最初の画面は残り、入力欄は、パネルの中の 1 つだけ
  await expect(home(page)).toBeVisible();
  await expect(input(page)).toHaveCount(1);
  await expect(panel(page).getByLabel("質問を入力")).toBeVisible();
  // 選んでいる間は、閉じるのは × だけ。アイコンは、答えが出たら戻る
  await expect(guideIcon(page)).toHaveCount(0);
  await expect(button(page, "広げる")).toHaveCount(0);

  await pickSalesByStore(page);
  await expect(panel(page).locator(".answer")).toBeVisible();
  await expect(guideIcon(page)).toHaveCount(1);
  await expect(page).toHaveURL(/\/$/);
  await expect(home(page)).toBeVisible();
  // 選んだ条件は、1 つの文にまとまる。会話のページでは、選んだ行が全部出る
  await expect(panel(page).locator(".question")).toHaveText(["売上を、店舗別に見る（今月）"]);
  await expect(panel(page).locator(".guide-said")).toHaveCount(0);
  await button(page, "広げる").click();
  await expect(page).toHaveURL(CONVERSATION);
  await expect(page.locator(".question")).toHaveText(["売上", "店舗別", "分けない", "今月", "比べない"]);
});

test("T-783: パネルを開いたままガイドで質問を選ぶと、同じ会話の続きになる", async ({ page }) => {
  await loginWithGoogle(page);
  await ask(page, REFUSED);
  await expect(panel(page).getByText(refusal)).toBeVisible();
  await guideIcon(page).click();
  await pickSalesByStore(page);
  await expect(exchanges(page)).toHaveCount(2);
  await expect(panel(page).locator(".answer")).toHaveCount(2);
  await expect(page).toHaveURL(/\/$/);
});

test("T-783: パネルの答えのあとにガイドを開くと、アイコンは消え、Escape でガイドだけを閉じられる。会話は残る", async ({ page }) => {
  await loginWithGoogle(page);
  await homeAsk(page, "どの店舗で？").click();
  await expect(panel(page).locator(".answer")).toBeVisible();
  await guideIcon(page).click();
  await expect(guideStep(page, FIRST_STEP)).toBeVisible();
  await expect(guideIcon(page)).toHaveCount(0);
  await page.keyboard.press("Escape");
  await expect(guideStep(page, FIRST_STEP)).toHaveCount(0);
  await expect(panel(page).locator(".answer")).toHaveCount(1);
  await expect(guideIcon(page)).toHaveAttribute("data-tip", "選んで質問する");
});

test("T-783: パネルでガイドの最初の質問が出ているときに、文章で聞くか、最初の画面のボタンを押すと、ガイドは終わる", async ({ page }) => {
  await loginWithGoogle(page);
  const guide = page.getByRole("region", { name: "選んで質問する" });
  for (const send of [() => ask(page, REFUSED), () => homeAsk(page, "どの店舗で？").click()]) {
    await guideIcon(page).click();
    await expect(guide).toBeVisible();
    await send();
    await expect(panel(page).locator(".answer")).toHaveCount(1);
    await expect(guide).toHaveCount(0);
    await button(page, "パネルを閉じる").click();
  }
});

test("T-783: 答えが無いままガイドを閉じると、パネルも閉じて、最初の画面に戻る", async ({ page }) => {
  await loginWithGoogle(page);
  for (const close of [() => button(page, "パネルを閉じる").click(), () => page.keyboard.press("Escape")]) {
    await guideIcon(page).click();
    await guideStep(page, FIRST_STEP).getByRole("button", { name: "売上", exact: true }).click();
    await expect(guideStep(page, "どう分けて見ますか？")).toBeVisible();
    await close();
    await expect(panel(page)).toHaveCount(0);
    await expect(page).toHaveURL(/\/$/);
    await expect(page.locator(".home-card").getByLabel("質問を入力")).toBeVisible();
  }
});

test("T-783: パネルの答えを A3 のレポートにすると、会話のページに移って、紙が出る", async ({ page }) => {
  await loginWithGoogle(page);
  await homeAsk(page, "どの店舗で？").click();
  await panel(page).getByRole("button", { name: "A3 レポートにする" }).click();
  await expect(page).toHaveURL(CONVERSATION);
  await expect(panel(page)).toHaveCount(0);
  await expect(page.getByRole("figure", { name: /^A3 のレポート/ })).toBeVisible();
});

for (const colorScheme of ["light", "dark"] as const) {
  test(`T-784: パネルを開くと入力欄に移り、キーボードで広げ・閉じられる。自動検査の違反がない（${colorScheme}）`, async ({ page }) => {
    await page.emulateMedia({ colorScheme });
    await loginWithGoogle(page);
    await homeAsk(page, "どの店舗で？").focus();
    await page.keyboard.press("Enter");
    await expect(panel(page).locator(".answer")).toBeVisible();
    await expect(input(page)).toBeFocused();
    await expectNoViolations(page, "会話のパネル");

    await button(page, "広げる").focus();
    await page.keyboard.press("Enter");
    await expect(page).toHaveURL(CONVERSATION);
    await expect(input(page)).toBeFocused();
    await button(page, "パネルに戻す").focus();
    await page.keyboard.press("Enter");
    await expect(panel(page)).toBeVisible();
    await button(page, "パネルを閉じる").focus();
    await page.keyboard.press("Enter");
    await expect(panel(page)).toHaveCount(0);
    await expect(input(page)).toBeFocused();
  });

  test(`T-784: ガイドでパネルを開くと、最初の選択肢に移り、キーボードで選べる。自動検査の違反がない（${colorScheme}）`, async ({ page }) => {
    await page.emulateMedia({ colorScheme });
    await loginWithGoogle(page);
    // 選択肢を読み終わるまで、アイコンは押せず、フォーカスも移らない
    await expect(guideIcon(page)).toBeEnabled();
    await guideIcon(page).focus();
    await page.keyboard.press("Enter");
    await expect(panel(page)).toBeVisible();
    await expect(guideStep(page, FIRST_STEP).getByRole("button", { name: "売上", exact: true })).toBeFocused();
    await expectNoViolations(page, "ガイドの最初の質問のパネル");
    expect(await overflowing(page)).toBe(0);
    await page.keyboard.press("Enter");
    await expect(guideStep(page, "どう分けて見ますか？").getByRole("button").first()).toBeFocused();
    await expectNoViolations(page, "ガイドの 2 問目のパネル");
    await page.keyboard.press("Escape");
    await expect(input(page)).toBeFocused();
  });
}

test("T-786: A3 の紙を出したあと、パネルと会話のページを行き来しても、書いた対策が残り、紙を作り直さない", async ({ page }) => {
  let made = 0;
  page.on("request", (request) => {
    if (request.url().endsWith("/api/reports/a3")) made += 1;
  });
  const action = page.getByRole("figure", { name: /^A3 のレポート/ }).getByRole("textbox", { name: "対策", exact: true });
  await loginWithGoogle(page);
  await ask(page, "月別の店舗売上を見せて");
  await panel(page).getByRole("button", { name: "A3 レポートにする" }).click();
  await expect(page).toHaveURL(CONVERSATION);
  await action.fill("渋谷店の夕方の品出しを増やす");

  await button(page, "パネルに戻す").click();
  await expect(panel(page)).toBeVisible();
  await expect(action).toHaveValue("渋谷店の夕方の品出しを増やす");
  await page.goBack();
  await expect(page).toHaveURL(CONVERSATION);
  await expect(panel(page)).toHaveCount(0);
  await expect(action).toHaveValue("渋谷店の夕方の品出しを増やす");
  expect(made).toBe(1);
});

test("T-787: パネルを閉じると、最初の画面の数を読み直す", async ({ page }) => {
  await loginWithGoogle(page);
  await ask(page, REFUSED);
  await expect(panel(page).getByText(refusal)).toBeVisible();
  // 開いている間に、次の日のデータが足された
  await page.route("**/api/reports/monthly", async (route) => {
    const response = await route.fetch();
    const body = await response.json();
    await route.fulfill({ response, json: { ...body, total: { ...body.total, sales: 987_650_000 } } });
  });
  await button(page, "パネルを閉じる").click();
  await expect(page.getByRole("region", { name: "ホームの指標" })).toContainText("98,765");
});
