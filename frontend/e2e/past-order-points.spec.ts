// 在庫の推移のページの、過去の発注の日（D-20。docs/adr/0091-past-order-points.md）と、商品の写真。
// E2E の DB には在庫がないので、API の返事を差し替えて確かめる（計算は go test）。過去の発注の日が無いときの表示は stock-trend.spec.ts。
import { expect, test, type Page } from "@playwright/test";
import { login } from "./helpers";

const dayOf = (offset: number) => new Date(Date.parse("2026-11-30T00:00:00Z") + offset * 86_400_000).toISOString().slice(0, 10);

// 名古屋栄店の歯ブラシ。入庫は月・木なので、発注の日は日・水。グラフの 28 日は 11/3 から。11/14 と 11/15 は在庫が 0
const order = (day: string, next_order_day: string, reorder_point: number, safety_stock: number, stock_with_on_order: number) =>
  ({ day, next_order_day, reorder_point, safety_stock, stock_with_on_order });
const ORDER_DAYS = [
  order("2026-11-01", "2026-11-04", 121.6, 27.7, 130), // 28 日の前の、最後の発注の日
  order("2026-11-04", "2026-11-08", 182.1, 34.2, 127), // 届いていない
  order("2026-11-08", "2026-11-11", 121.6, 27.7, 125),
  order("2026-11-11", "2026-11-15", 192.1, 35.8, 127), // 届いていない
  order("2026-11-15", "2026-11-18", 128.2, 29.5, 130),
  order("2026-11-18", "2026-11-22", 188.4, 35, 190),
  order("2026-11-22", "2026-11-25", 122.8, 29.5, 124),
  order("2026-11-25", "2026-11-29", 186.6, 43.8, 187),
  order("2026-11-29", "2026-12-02", 122.2, 29.5, 96), // 届いていない
];
const TREND = {
  as_of: "2026-11-30",
  store_id: 7,
  store_name: "名古屋栄店",
  product_id: 176,
  product_name: "歯ブラシ",
  stock: 8,
  on_order: 0,
  next_delivery: "2026-12-03",
  next_orderable_delivery: "2026-12-03",
  reorder_point: 81.9,
  below_reorder_point: true,
  shortfall: 74,
  stockout_expected: true,
  lost_sales: 9360,
  history: Array.from({ length: 28 }, (_, i) => dayOf(i - 27)).map((day) => ({ day, stock: day === "2026-11-14" || day === "2026-11-15" ? 0 : day === "2026-11-30" ? 8 : 40, received: 0 })),
  forecast_daily: [30.2, 29.5],
  arrivals_daily: [0, 0],
  reorder_point_daily: [81.9, 45.4, 0],
  stockout_risk: 0.99,
  risk_tier: "high",
  risk_from: "2026-12-01",
  order_days: ORDER_DAYS,
};

/** API の返事を差し替えて、在庫の推移のページを開く */
async function open(page: Page, body: typeof TREND) {
  await page.unrouteAll({ behavior: "ignoreErrors" });
  await page.route("**/api/inventory/stock-trend**", (route) => route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(body) }));
  await page.goto(`/reports/stock/${body.store_id}/${body.product_id}`);
  await expect(page.getByRole("heading", { level: 1, name: `${body.product_name} の在庫の推移` })).toBeVisible();
}

const chartOf = (page: Page) => page.getByRole("img", { name: "名古屋栄店の歯ブラシ の在庫の推移。今 8 個、発注点 81.9、12/3 の入庫まで" });

test("T-764: 過去の発注の日があると、グラフに、発注点と安全在庫の平均の線・在庫が切れた日の点・発注の日ごとの不足の段と、その説明が出る", async ({ page }) => {
  await login(page);
  await open(page, TREND);

  const chart = chartOf(page);
  await expect(chart).toBeVisible();
  // 線は、28 日の中の 8 回の平均。28 日の前の 1 回は、入れない。名前と数は、縦軸の所に書く
  await expect(chart.locator(".rop-line")).toHaveCount(1);
  await expect(chart.getByText("発注点（平均）156", { exact: true })).toBeVisible();
  await expect(chart.locator(".safety-line")).toHaveCount(1);
  await expect(chart.getByText("安全在庫（平均）33", { exact: true })).toBeVisible();
  await expect(chart.locator(".past-stockout")).toHaveCount(2); // 11/14・11/15
  // 下の段。不足は、その回の発注点 − 在庫 − 発注済みの切り上げ。足りていた回は 0
  await expect(chart.getByText("発注の日の不足", { exact: true })).toBeVisible();
  await expect(chart.locator(".order-short")).toHaveText(["56", "0", "66", "0", "0", "0", "0", "27"]);
  // 線の平均と区別する
  await expect(page.getByText("今日の発注点", { exact: true })).toBeVisible();

  // 線のそばに名前があるものは、凡例に入れない
  await expect(page.locator("[data-trend-legend] > span")).toHaveText(["在庫（直近 28 日）", "予測で引いた在庫", "次に発注できる入庫まで", "在庫が切れた日・切れる日"]);
  // 言葉の説明
  for (const term of ["発注点", "安全在庫", "欠品リスク"]) {
    await expect(page.getByRole("term").filter({ hasText: new RegExp(`^${term}$`) })).toBeVisible();
  }
});

test("T-764: 発注の日の在庫 ＋ 発注済みが、発注点に届いた回数を、上に 1 文で出す", async ({ page }) => {
  await login(page);
  await open(page, TREND);
  await expect(page.getByText("直近 28 日の発注 8 回のうち 3 回は、在庫 ＋ 発注済みが発注点に届いていません。")).toBeVisible();

  await open(page, { ...TREND, order_days: ORDER_DAYS.map((day) => ({ ...day, stock_with_on_order: 10 })) });
  await expect(page.getByText("直近 28 日の発注 8 回とも、在庫 ＋ 発注済みが発注点に届いていません。")).toBeVisible();

  await open(page, { ...TREND, order_days: ORDER_DAYS.map((day) => ({ ...day, stock_with_on_order: 300 })) });
  await expect(page.getByText("直近 28 日の発注 8 回とも、在庫 ＋ 発注済みが発注点に届いています。")).toBeVisible();

  // ちょうど同じ数は、届いている。下の段の 0 と、数え方をそろえる
  await open(page, { ...TREND, order_days: ORDER_DAYS.map((day) => ({ ...day, reorder_point: 120, stock_with_on_order: 120 })) });
  await expect(page.getByText("直近 28 日の発注 8 回とも、在庫 ＋ 発注済みが発注点に届いています。")).toBeVisible();
  await expect(chartOf(page).locator(".order-short")).toHaveText(Array(8).fill("0"));
});

test("T-764: 予測の残っていない発注の日は、不足の段にも線の平均にも入らず、文は、残っている回だけを数えたと分かる書き方になる", async ({ page }) => {
  await login(page);
  await open(page, { ...TREND, order_days: ORDER_DAYS.filter((day) => day.day !== "2026-11-11") });
  const chart = chartOf(page);
  await expect(chart.locator(".order-short")).toHaveText(["56", "0", "0", "0", "0", "0", "27"]);
  await expect(chart.getByText("発注点（平均）150", { exact: true })).toBeVisible();
  await expect(page.getByText("発注点の記録がある 7 回の発注のうち 2 回は、在庫 ＋ 発注済みが発注点に届いていません。")).toBeVisible();
});

test("T-765: 写真のある商品は、題の横に写真が出る。無い商品は、枠も出ない", async ({ page }) => {
  await login(page);
  await open(page, TREND);
  await expect(page.getByRole("img", { name: "歯ブラシの写真" })).toHaveAttribute("src", /\/images\/products\/176\.jpg$/);

  await open(page, { ...TREND, product_id: 101, product_name: "牛乳 1L" });
  await expect(page.getByRole("img", { name: /の写真$/ })).toHaveCount(0);
  await expect(page.locator("[data-product-photo]")).toHaveCount(0);
});
