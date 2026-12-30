// 在庫のデータだけが新しく、予測がまだできていない間（D-20・D-23・C-18。docs/adr/0089-forecast-after-batch.md）。API は、予測を作った日の時点の数と、
// 在庫の最後の日（stock_through）を返す。画面は、日がずれているときだけ、知らせの 1 行を出す。E2E の DB には在庫がないので、返事を差し替える。
import { expect, test, type Page } from "@playwright/test";
import { ask, login } from "./helpers";

const NOTICE = "在庫のデータは 12/12 まであります。予測ができるまで、12/11 時点で出しています。";

const row = {
  store_id: 1, store_name: "新宿店", product_id: 101, product_name: "牛乳 1L", stock: 4, reorder_point: 9.5, shortfall: 6,
  next_delivery: "2026-12-14", next_orderable_delivery: "2026-12-14", on_order: 0, arrivals_daily: [0, 0],
  stock_history: [8, 4], forecast_daily: [3, 3], reorder_point_daily: [9.5, 5, 0],
  stockout_expected: true, lost_sales: 400, stockout_risk: 0.9, risk_tier: "high", risk_from: "2026-12-12",
};
const event = {
  event_name: "冬至", event_date: "2026-12-22", store_id: 1, store_name: "新宿店", product_id: 204, product_name: "冬至かぼちゃ",
  order_by: "2026-12-14", days_left: 3, overdue: false, delivery: "2026-12-21", needed: 24, stock: 0, on_order: 0, shortfall: 24,
};

/** 在庫と予測を使う 4 つの返事。through は、在庫のデータの最後の日 */
async function stubStock(page: Page, through: string) {
  const days = { as_of: "2026-12-11", stock_through: through };
  const { stock_history: _, ...pair } = row;
  const answers = {
    "reorder-points": { ...days, total: 1, out_of_stock: 0, high_risk: 1, medium_risk: 0, low_risk: 0, rows: [row], top_risk: [{ ...row, order_by: "2026-12-13" }], top_out: [] },
    outlook: { ...days, total: 1, rows: [{ store_id: 1, store_name: "新宿店", product_id: 101, product_name: "牛乳 1L", stock: 4, next_delivery: "2026-12-14", expected_units: 6, shortage: 2, runs_out_on: "2026-12-13" }] },
    "event-deadlines": { ...days, kind: "event_deadlines", rows: [event] },
    "stock-trend": { ...days, ...pair, below_reorder_point: true, history: [{ day: "2026-12-10", stock: 8, received: 0 }, { day: "2026-12-11", stock: 4, received: 0 }] },
  };
  for (const [name, json] of Object.entries(answers)) await page.route(`**/api/inventory/${name}**`, (route) => route.fulfill({ json }));
}

const PLACES = [
  { name: "発注点の一覧", path: "/reports#stock-reorder", ready: (page: Page) => page.getByRole("table", { name: "発注点" }) },
  { name: "欠品の見込み", path: "/reports#stock-outlook", ready: (page: Page) => page.getByRole("table", { name: "欠品の見込み" }) },
  { name: "行事の期限", path: "/reports#stock-event", ready: (page: Page) => page.getByRole("table", { name: "行事の発注の期限" }) },
  { name: "在庫の推移", path: "/reports/stock/1/101", ready: (page: Page) => page.getByRole("heading", { level: 1, name: "新宿店の牛乳 1L", exact: true }) },
];

test("T-742: 在庫が予測より新しいとき、最初の画面に知らせの 1 行と、いつの在庫かが出る", async ({ page }) => {
  await stubStock(page, "2026-12-12");
  await login(page);
  const alerts = page.getByRole("region", { name: "要対応", exact: true });
  await expect(alerts.getByText(NOTICE)).toBeVisible();
  await expect(page.getByText(NOTICE)).toHaveCount(1);
  // まとめの 3 件は、時点が題の日と違うので、行にも日を書く
  await expect(page.getByRole("region", { name: /^まとめ/ })).toContainText("欠品リスクが高い商品のすべて（12/11 の在庫から）");
});

test("T-742: 日がそろっていれば、最初の画面に知らせは出ない", async ({ page }) => {
  await stubStock(page, "2026-12-11");
  await login(page);
  await expect(page.getByRole("region", { name: "要対応", exact: true })).toBeVisible();
  await expect(page.getByText("予測ができるまで")).toHaveCount(0);
  await expect(page.getByRole("region", { name: /^まとめ/ })).not.toContainText("の在庫から");
});

for (const { name, path, ready } of PLACES) {
  test(`T-742: 在庫が予測より新しいとき、${name}に知らせの 1 行が出る。日がそろっていれば、出ない`, async ({ page }) => {
    await stubStock(page, "2026-12-12");
    await login(page);
    await page.goto(path);
    await expect(ready(page)).toBeVisible();
    await expect(page.getByText(NOTICE)).toHaveCount(1);

    await page.unrouteAll();
    await stubStock(page, "2026-12-11");
    await page.reload();
    await expect(ready(page)).toBeVisible();
    await expect(page.getByText("予測ができるまで")).toHaveCount(0);
  });
}

test("T-742: 出す商品が無いときも、いつの時点かの知らせは出る", async ({ page }) => {
  await stubStock(page, "2026-12-12");
  await page.route("**/api/inventory/reorder-points**", (route) =>
    route.fulfill({ json: { as_of: "2026-12-11", stock_through: "2026-12-12", total: 0, out_of_stock: 0, high_risk: 0, medium_risk: 0, low_risk: 0, rows: [], top_risk: [], top_out: [] } }),
  );
  await login(page);
  await page.goto("/reports#stock-reorder");
  await expect(page.getByText("発注点を下回る商品は、ありません。")).toBeVisible();
  await expect(page.getByText(NOTICE)).toBeVisible();
});

test("T-742: 会話のページの上の帯の欠品リスクに、いつの在庫かが付く。日がそろっていれば、付かない", async ({ page }) => {
  await stubStock(page, "2026-12-12");
  await login(page);
  await ask(page, "競合店の売上は？");
  const risk = page.getByRole("list", { name: "ホームの数字" }).getByRole("listitem").filter({ hasText: "欠品リスク" });
  await expect(risk).toHaveText("欠品リスク高 1（12/11 の在庫から）");

  await page.unrouteAll();
  await stubStock(page, "2026-12-11");
  await page.reload();
  await expect(risk).toHaveText("欠品リスク高 1");
});
