// 在庫の推移のページ（D-20。docs/adr/0065-stock-trend.md）。E2E の DB には在庫がない（API は 404）ので、
// 表示は API の返事を差し替えて確かめる（計算は go test。出せないときと、店長の断りは、本物の API）。
import { expect, test, type Page } from "@playwright/test";
import { login } from "./helpers";

async function loginAsManager(page: Page) {
  await page.goto("/login");
  await page.getByLabel("メールアドレス").fill(process.env.E2E_MANAGER_EMAIL ?? "");
  await page.getByLabel("パスワード").fill(process.env.E2E_PASSWORD ?? "");
  await page.getByRole("button", { name: "ログイン", exact: true }).click();
  await expect(page.getByLabel("質問を入力")).toBeVisible();
}

// 池袋店の牛乳。12/1 に 0.5 個、12/2 に 4 個売れる見込みで、12/2 に切れる。入荷は 12/3（次回発注の入荷も 12/3。発注済みはない）
const TREND = {
  as_of: "2026-11-30",
  store_id: 3,
  store_name: "池袋店",
  product_id: 101,
  product_name: "牛乳 1L",
  stock: 1,
  on_order: 0,
  next_delivery: "2026-12-03",
  next_orderable_delivery: "2026-12-03",
  reorder_point: 7.3,
  below_reorder_point: true,
  shortfall: 7,
  stockout_expected: true,
  lost_sales: 600,
  history: [
    { day: "2026-11-28", stock: 9, received: 6 },
    { day: "2026-11-29", stock: 5, received: 0 },
    { day: "2026-11-30", stock: 1, received: 0 },
  ],
  forecast_daily: [0.5, 4],
  arrivals_daily: [0, 0],
  reorder_point_daily: [7.3, 4.6, 0],
  stockout_risk: 0.97,
  risk_tier: "high",
  risk_from: "2026-12-01",
};

// 渋谷店の牛乳。次の入荷は 12/1 で、そこに発注済みの 10 個が届く。次回発注の入荷は 12/4。1 日 4 個で、12/3 に切れる（docs/adr/0066-order-lead-time.md）
const ON_ORDER = {
  ...TREND,
  store_id: 2,
  store_name: "渋谷店",
  on_order: 10,
  next_delivery: "2026-12-01",
  next_orderable_delivery: "2026-12-04",
  reorder_point: 15.5,
  shortfall: 5,
  lost_sales: 200,
  forecast_daily: [4, 4, 4],
  arrivals_daily: [10, 0, 0],
  reorder_point_daily: [15.5, 10.8, 6, 0],
};

/** 在庫の推移の API の返事を差し替える。要求の問い合わせ（?store_id=…&product_id=…）を、requests に残す。 */
async function mockTrend(page: Page, body: unknown, requests: string[] = []) {
  await page.route("**/api/inventory/stock-trend**", async (route) => {
    requests.push(new URL(route.request().url()).search);
    await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(body) });
  });
}

async function mockJson(page: Page, pattern: string, body: unknown) {
  await page.route(pattern, (route) => route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(body) }));
}

const heading = (page: Page, name = "池袋店の牛乳 1L") => page.getByRole("heading", { level: 1, name, exact: true });
const kpi = (page: Page, id: string) => page.locator(`[data-kpi="${id}"]`);

test("T-475: 在庫の推移のページに、題・店舗・状態・数・印の説明・名前の付いたグラフが出る。左の欄は「在庫」が選ばれている", async ({ page }) => {
  const requests: string[] = [];
  await mockTrend(page, TREND, requests);
  await login(page);
  await page.goto("/reports/stock/3/101");

  await expect(heading(page)).toBeVisible();
  expect(requests.at(-1)).toBe("?store_id=3&product_id=101");
  await expect(page.getByText(/在庫の推移・|（今日）/)).toHaveCount(0);
  await expect(page.getByRole("img", { name: /の在庫の推移。/ }).getByText("11/30 時点", { exact: true })).toBeVisible();
  // 状態の言葉は T-515
  await expect(page.getByText("発注点以下", { exact: true })).toBeVisible();

  await expect(kpi(page, "stock")).toContainText(/現在庫\s*1\s*個/);
  await expect(kpi(page, "on-order")).toContainText(/発注済み\s*0\s*個\s*届く予定なし/);
  await expect(kpi(page, "reorder-point")).toContainText(/発注点\s*7\.3\s*個/);
  await expect(kpi(page, "shortfall")).toContainText(/不足数\s*7\s*個/);
  await expect(kpi(page, "delivery")).toContainText(/次回発注の入荷\s*12\/3\s*3 日後$/);
  await expect(kpi(page, "lost")).toContainText(/機会ロス見込み\s*600\s*円/);

  for (const legend of ["在庫（直近 28 日）", "予測で引いた在庫", "発注点（日ごと）", "次回発注の入荷まで", "切れる日"]) {
    await expect(page.getByText(legend, { exact: true })).toBeVisible();
  }
  const chart = page.getByRole("img", { name: "池袋店の牛乳 1L の在庫の推移。今 1 個、発注点 7.3、12/3 の入荷まで" });
  await expect(chart).toBeVisible();
  // 実線と点線の 2 本、日ごとの発注点の線と帯、次回発注の入荷までの背景、その日の縦の線。点は、現在庫と、切れる日（12/2）
  await expect(chart.locator(".recharts-line")).toHaveCount(2);
  await expect(chart.locator(".recharts-area")).toHaveCount(1);
  await expect(chart.locator(".recharts-reference-area")).toHaveCount(1);
  await expect(chart.locator(".recharts-reference-line")).toHaveCount(1);
  await expect(chart.locator(".recharts-reference-dot")).toHaveCount(2);

  // 左の欄の「レポート」の一覧（畳んだときのボタンにも aria-current が付くので、一覧のリンクを指す）
  const reportLinks = page.getByRole("navigation", { name: "レポート", exact: true });
  await expect(reportLinks.getByRole("link", { name: "在庫", exact: true })).toHaveAttribute("aria-current", "page");
});

test("T-476: 要対応の各行と、発注点の表・欠品の見込みの表の商品の名前を押すと、その組の在庫の推移のページが開く", async ({ page }) => {
  const reorderRow = {
    store_id: 3, store_name: "池袋店", product_id: 101, product_name: "牛乳 1L", stock: 1, reorder_point: 7.3, shortfall: 7,
    next_delivery: "2026-12-03", stockout_expected: true, lost_sales: 600, stock_history: [1], forecast_daily: [0.5, 4], reorder_point_daily: [7.3, 4.6, 0],
    on_order: 0, next_orderable_delivery: "2026-12-03", arrivals_daily: [0, 0], stockout_risk: 0.97, risk_tier: "high", risk_from: "2026-12-01",
  };
  await mockJson(page, "**/api/inventory/reorder-points**", {
    as_of: "2026-11-30", total: 2, out_of_stock: 1, high_risk: 1, medium_risk: 0, low_risk: 0, rows: [reorderRow],
    top_risk: [{ ...reorderRow, order_by: "2026-12-02" }], top_out: [{ ...reorderRow, stock: 0, stockout_risk: 1, risk_tier: "out", risk_from: null }],
  });
  await mockJson(page, "**/api/inventory/outlook**", {
    as_of: "2026-11-30", total: 1,
    rows: [{ store_id: 3, store_name: "池袋店", product_id: 101, product_name: "牛乳 1L", stock: 1, next_delivery: "2026-12-03", expected_units: 4.5, shortage: 4, runs_out_on: "2026-12-02" }],
  });
  await mockTrend(page, TREND);
  await login(page);

  // 要対応の行
  await page.getByRole("region", { name: "要対応" }).getByRole("listitem").first().getByRole("link").click();
  await expect(page).toHaveURL(/\/reports\/stock\/3\/101$/);
  await expect(heading(page)).toBeVisible();

  // 発注点の表
  await page.goto("/reports#stock-reorder");
  await page.getByRole("table", { name: "発注点" }).getByRole("link", { name: "牛乳 1L", exact: true }).click();
  await expect(page).toHaveURL(/\/reports\/stock\/3\/101$/);
  await expect(heading(page)).toBeVisible();

  // 欠品の見込みの表
  await page.goto("/reports#stock-outlook");
  await page.getByRole("table", { name: "欠品の見込み" }).getByRole("link", { name: "牛乳 1L", exact: true }).click();
  await expect(page).toHaveURL(/\/reports\/stock\/3\/101$/);
  await expect(heading(page)).toBeVisible();
});

test("T-495: 発注済みの数がある組は、「発注済み」に届く日が、「次回発注の入荷」に次の入荷の日が添えて出る。切れる日は、届く数を足して数える", async ({ page }) => {
  await mockTrend(page, ON_ORDER);
  await login(page);
  await page.goto("/reports/stock/2/101");

  await expect(heading(page, "渋谷店の牛乳 1L")).toBeVisible();
  await expect(kpi(page, "on-order")).toContainText(/発注済み\s*10\s*個\s*12\/1 に届く/);
  await expect(kpi(page, "delivery")).toContainText(/次回発注の入荷\s*12\/4\s*4 日後・次の入荷は 12\/1/);
  const chart = page.getByRole("img", { name: "渋谷店の牛乳 1L の在庫の推移。今 1 個・発注済み 10 個、発注点 15.5、12/4 の入荷まで" });
  await expect(chart).toBeVisible();
  await expect(chart.locator(".recharts-reference-dot")).toHaveCount(2); // 現在庫と、切れる日（12/3）
});

test("T-515: 題の下の状態は、発注点の表と同じ 1 つの状態。段階には「欠品リスク」を前に付け、5% 未満は「欠品リスク 5% 未満」。数に欠品のリスクは出さない", async ({ page }) => {
  await mockTrend(page, TREND);
  await login(page);
  await page.goto("/reports/stock/3/101");
  await expect(heading(page)).toBeVisible();
  await expect(page.getByText("欠品リスク 高 97%", { exact: true })).toBeVisible();
  await expect(page.getByText("12/1 から", { exact: true })).toBeVisible();
  await expect(kpi(page, "risk")).toHaveCount(0);

  // 欠品中（現在庫が 0。docs/adr/0069-stockout-terms.md）
  await page.unrouteAll({ behavior: "ignoreErrors" });
  await mockTrend(page, { ...TREND, stock: 0, stockout_risk: 1, risk_tier: "out", risk_from: null });
  await page.reload();
  await expect(heading(page)).toBeVisible();
  await expect(page.getByText("欠品中", { exact: true })).toBeVisible();
  await expect(page.getByText("12/3 の入荷まで", { exact: true })).toBeVisible();

  // 5% 未満
  await page.unrouteAll({ behavior: "ignoreErrors" });
  await mockTrend(page, { ...TREND, stock: 9, stockout_expected: false, below_reorder_point: false, stockout_risk: 0.049, risk_tier: "none", risk_from: null });
  await page.reload();
  await expect(heading(page)).toBeVisible();
  await expect(page.getByText("欠品リスク 5% 未満", { exact: true })).toBeVisible();
});

test("T-771: 状態は、題の横の札に出る。段階と確率と始まる日が 1 つの札に入り、地の色は、欠品中と高・中・低と 5% 未満の 3 つに分かれる", async ({ page }) => {
  const badge = page.locator("[data-stock-status]");
  const states = {
    out: { stock: 0, stockout_risk: 1, risk_tier: "out", risk_from: null, text: "欠品中12/3 の入荷まで" },
    high: { stockout_risk: 0.97, risk_tier: "high", text: "欠品リスク 高 97%12/1 から" },
    medium: { stockout_risk: 0.25, risk_tier: "medium", text: "欠品リスク 中 25%12/1 から" },
    low: { stockout_risk: 0.08, risk_tier: "low", text: "欠品リスク 低 8%12/1 から" },
    none: { stockout_risk: 0.049, risk_tier: "none", risk_from: null, text: "欠品リスク 5% 未満" },
  };
  await login(page);
  const colors: Record<string, string> = {};
  for (const [name, { text, ...state }] of Object.entries(states)) {
    await page.unrouteAll({ behavior: "ignoreErrors" });
    await mockTrend(page, { ...TREND, ...state });
    await page.goto("/reports/stock/3/101");
    await page.reload();
    await expect(badge).toHaveText(text);
    colors[name] = await badge.evaluate((element) => getComputedStyle(element).backgroundColor);

    // 題と同じ行の、すぐ右
    const [title, tag] = [await heading(page).boundingBox(), await badge.boundingBox()];
    if (!title || !tag) throw new Error("題か札がない");
    expect(tag.x).toBeGreaterThanOrEqual(title.x + title.width);
    expect(Math.abs(tag.y + tag.height / 2 - (title.y + title.height / 2))).toBeLessThanOrEqual(2);
  }
  expect(colors.high).toBe(colors.out);
  expect(colors.none).toBe(colors.low);
  expect(new Set(Object.values(colors)).size).toBe(3);
});

test("T-477: 出せないとき（API の 404）と、店長がほかの店舗のページを開いたとき（403）は、その理由が出る", async ({ page, browser }) => {
  await login(page);
  await page.goto("/reports/stock/1/101"); // E2E の DB には在庫がないので、本物の API が 404 を返す
  await expect(page.getByText("在庫の推移を出せません。在庫と予測が、まだそろっていません。")).toBeVisible();

  const context = await browser.newContext();
  const managerPage = await context.newPage();
  await loginAsManager(managerPage); // 担当は新宿店（1）
  await managerPage.goto("/reports/stock/3/101");
  await expect(managerPage.getByText("見られるのは、担当の店舗のデータだけです。")).toBeVisible();
  await context.close();
});
