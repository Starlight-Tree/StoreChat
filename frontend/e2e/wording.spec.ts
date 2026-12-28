// 在庫の言葉（C-18・D-20・D-25。docs/adr/0083-stockout-wording.md）。画面と答えの表に、前の言葉が残っていないことを確かめる。
// E2E の DB には在庫がないので、発注点・在庫の推移・チャットの返事を差し替える。
import { expect, test, type Page } from "@playwright/test";
import { ask, login } from "./helpers";

const ROW = {
  store_id: 3, store_name: "池袋店", product_id: 101, product_name: "牛乳 1L", stock: 1, on_order: 0, reorder_point: 7.3, shortfall: 7,
  next_delivery: "2026-12-03", next_orderable_delivery: "2026-12-03", stockout_expected: true, lost_sales: 600,
  stock_history: [9, 5, 1], forecast_daily: [0.5, 4], arrivals_daily: [0, 0], reorder_point_daily: [7.3, 4.6, 0],
  stockout_risk: 0.97, risk_tier: "high", risk_from: "2026-12-01",
};
const REORDER = {
  as_of: "2026-11-30", total: 2, out_of_stock: 1, high_risk: 1, medium_risk: 0, low_risk: 0, rows: [ROW],
  top_risk: [{ ...ROW, order_by: "2026-12-02" }], top_out: [{ ...ROW, stock: 0, stockout_risk: 1, risk_tier: "out", risk_from: null }],
};
const TREND = { ...ROW, as_of: "2026-11-30", below_reorder_point: true, history: [{ day: "2026-11-29", stock: 5, received: 0 }, { day: "2026-11-30", stock: 1, received: 0 }] };
const ITEM = {
  store_id: 3, store_name: "池袋店", product_id: 101, product_name: "牛乳 1L", stock: 1, on_order: 0, expected_units: 4.5, until: "2026-12-02",
  stockout_risk: 0.97, risk_from: "2026-12-01", lost_sales: 600, missed_units: 0, week_units: 4, usual_units: 4,
};
const BASE = { kind: "stockout_risk", as_of: "2026-11-30", total: 1 };
const ANSWERS = [
  { ...BASE, view: "products", items: [ITEM] },
  { ...BASE, view: "stores", stores: [{ store_id: 3, store_name: "池袋店", count: 1, lost_sales: 600 }] },
  { ...BASE, view: "deadlines", deadlines: [{ order_by: "2026-12-01", deliveries: ["2026-12-03"], count: 1, lost_sales: 600, categories: [{ name: "飲料", count: 1 }] }] },
];

/** 見える文字にも、読み上げの名前にも、前の言葉がない */
async function expectNewWords(page: Page) {
  await expect(page.locator("body")).not.toContainText(/切れるおそれ|失う売上/);
  await expect(page.locator('[aria-label*="切れるおそれ"], [aria-label*="失う売上"]')).toHaveCount(0);
}

test("T-704: 最初の画面・発注点の一覧・在庫の推移のページに、「切れるおそれ」「失う売上」が出ない", async ({ page }) => {
  await page.route("**/api/inventory/reorder-points**", (route) => route.fulfill({ json: REORDER }));
  await page.route("**/api/inventory/stock-trend**", (route) => route.fulfill({ json: TREND }));
  await login(page);
  await expect(page.getByRole("region", { name: "追っている指標", exact: true })).toContainText("欠品リスク");
  await expect(page.getByRole("region", { name: "要対応" })).toContainText("機会ロス");
  await expectNewWords(page);

  await page.goto("/reports#stock-reorder");
  await expect(page.getByRole("columnheader", { name: /^機会ロスの見込み/ })).toBeVisible();
  await expectNewWords(page);

  await page.goto("/reports/stock/3/101");
  await expect(page.getByText("欠品リスク 高 97%", { exact: true })).toBeVisible();
  await expect(page.getByText("機会ロスの見込み", { exact: true })).toBeVisible();
  await expectNewWords(page);
});

test("T-704: チャットの答えの表に、「切れるおそれ」「失う売上」が出ない", async ({ page }) => {
  await login(page);
  for (const result of ANSWERS) {
    await page.unroute("**/api/chat");
    await page.route("**/api/chat", (route) =>
      route.fulfill({ json: { conversation_id: "3f2b8c1a-5d4e-4a7b-9c6d-1e2f3a4b5c6d", answer_id: 1, outcome: "answered", message: "答えの文です。", result } }),
    );
    await ask(page, `質問 ${result.view}`);
    await expect(page.getByRole("main").locator(".exchange").last().getByRole("columnheader", { name: "機会ロス" })).toBeVisible();
  }
  await expectNewWords(page);
});
