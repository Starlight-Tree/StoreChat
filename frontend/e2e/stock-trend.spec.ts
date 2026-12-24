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

// 池袋店の牛乳。12/1 に 0.5 個、12/2 に 4 個売れる見込みで、12/2 に切れる。入庫は 12/3
const TREND = {
  as_of: "2026-11-30",
  store_id: 3,
  store_name: "池袋店",
  product_id: 101,
  product_name: "牛乳 1L",
  stock: 1,
  next_delivery: "2026-12-03",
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
  reorder_point_daily: [7.3, 4.6, 0],
};

// 次の入庫が翌日の組（発注点と比べない）
const TOMORROW = {
  ...TREND,
  next_delivery: "2026-12-01",
  reorder_point: 0,
  below_reorder_point: false,
  shortfall: 0,
  stockout_expected: false,
  lost_sales: 0,
  forecast_daily: [],
  reorder_point_daily: [0],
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

const heading = (page: Page, product = "牛乳 1L") => page.getByRole("heading", { level: 1, name: `${product} の在庫の推移` });
const kpi = (page: Page, id: string) => page.locator(`[data-kpi="${id}"]`);

test("T-475: 在庫の推移のページに、題・店舗・状態・数・印の説明・名前の付いたグラフが出る。左の欄は「在庫」が選ばれている", async ({ page }) => {
  const requests: string[] = [];
  await mockTrend(page, TREND, requests);
  await login(page);
  await page.goto("/reports/stock/3/101");

  await expect(heading(page)).toBeVisible();
  expect(requests.at(-1)).toBe("?store_id=3&product_id=101");
  await expect(page.getByText("池袋店・11/30 の在庫と、その先の予測から")).toBeVisible();
  await expect(page.getByText("入庫までに切れる", { exact: true })).toBeVisible();
  await expect(page.getByText("12/2 に切れる・入庫は 12/3", { exact: true })).toBeVisible();
  await expect(page.getByText("発注点以下", { exact: true })).toBeVisible();

  await expect(kpi(page, "stock")).toContainText(/今の在庫\s*1\s*個/);
  await expect(kpi(page, "reorder-point")).toContainText(/発注点\s*7\.3\s*個/);
  await expect(kpi(page, "shortfall")).toContainText(/不足の目安\s*7\s*個/);
  await expect(kpi(page, "delivery")).toContainText(/次の入庫\s*12\/3\s*3 日後/);
  await expect(kpi(page, "lost")).toContainText(/失う売上の見込み\s*600\s*円/);

  for (const legend of ["在庫（直近 28 日）", "予測で引いた在庫", "発注点（日ごと）", "次の入庫まで", "切れる日"]) {
    await expect(page.getByText(legend, { exact: true })).toBeVisible();
  }
  const chart = page.getByRole("img", { name: "池袋店の牛乳 1L の在庫の推移。今 1 個、発注点 7.3、12/3 に入庫" });
  await expect(chart).toBeVisible();
  // 実線と点線の 2 本、日ごとの発注点の線と帯、次の入庫までの背景、次の入庫の縦の線。点は、今の在庫と、切れる日（12/2）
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
  };
  await mockJson(page, "**/api/inventory/reorder-points**", { as_of: "2026-11-30", total: 1, out_of_stock: 0, runs_out: 1, rows: [reorderRow] });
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

test("T-477: 次の入庫が翌日の組は、発注点と不足の目安を「—」にし、発注点の線を描かない", async ({ page }) => {
  await mockTrend(page, TOMORROW);
  await login(page);
  await page.goto("/reports/stock/3/101");

  await expect(heading(page)).toBeVisible();
  await expect(kpi(page, "reorder-point")).toContainText(/発注点\s*—\s*次の入庫が明日なので出しません/);
  await expect(kpi(page, "shortfall")).toContainText(/不足の目安\s*—/);
  await expect(page.getByText("発注点以下", { exact: true })).toHaveCount(0);
  const chart = page.getByRole("img", { name: "池袋店の牛乳 1L の在庫の推移。今 1 個、12/1 に入庫" });
  await expect(chart).toBeVisible();
  await expect(chart.locator(".recharts-area")).toHaveCount(0);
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
