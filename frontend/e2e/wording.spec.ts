// 在庫の言葉（C-18・D-20・D-25。docs/adr/0083-stockout-wording.md）と、比べる相手の言葉（C-03・C-08。docs/adr/0084-verified-questions.md）。
// 画面と答えの表に、前の言葉が残っていないことを確かめる。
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
  await expect(page.getByRole("columnheader", { name: /^機会ロス見込み/ })).toBeVisible();
  await expectNewWords(page);

  await page.goto("/reports/stock/3/101");
  await expect(page.getByText("欠品リスク 高 97%", { exact: true })).toBeVisible();
  await expect(page.getByText("機会ロス見込み", { exact: true })).toBeVisible();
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

/** 在庫の数の名前は、短い形（docs/adr/0083-stockout-wording.md の「2026-12-30 に直したこと」）。見える文字にも、読み上げの名前にも、前の名前と「入庫」がない */
async function expectShortNames(page: Page) {
  await expect(page.locator("body")).not.toContainText(/今の在庫|不足の目安|次に発注できる|機会ロスの見込み|入庫/);
  for (const word of ["今の在庫", "不足の目安", "次に発注できる", "機会ロスの見込み", "入庫"]) await expect(page.locator(`[aria-label*="${word}"]`)).toHaveCount(0);
}

test("T-776: 発注点の一覧・在庫の推移のページに、現在庫・不足数・次回発注の入荷・機会ロス見込みと出て、前の名前と「入庫」が出ない", async ({ page }) => {
  await page.route("**/api/inventory/reorder-points**", (route) => route.fulfill({ json: REORDER }));
  await page.route("**/api/inventory/stock-trend**", (route) => route.fulfill({ json: TREND }));
  await login(page);
  await page.goto("/reports#stock-reorder");
  for (const name of [/^現在庫/, /^不足数/, /^機会ロス見込み/]) await expect(page.getByRole("columnheader", { name })).toBeVisible();
  await expectShortNames(page);

  await page.goto("/reports/stock/3/101");
  for (const name of ["現在庫", "不足数", "次回発注の入荷", "機会ロス見込み"]) await expect(page.getByText(name, { exact: true })).toBeVisible();
  await expectShortNames(page);
});

test("T-776: チャットの答えの表に、前の名前と「入庫」が出ない", async ({ page }) => {
  await login(page);
  for (const result of ANSWERS) {
    await page.unroute("**/api/chat");
    await page.route("**/api/chat", (route) =>
      route.fulfill({ json: { conversation_id: "3f2b8c1a-5d4e-4a7b-9c6d-1e2f3a4b5c6d", answer_id: 1, outcome: "answered", message: "答えの文です。", result } }),
    );
    await ask(page, `質問 ${result.view}`);
    await expect(page.getByRole("main").locator(".exchange").last().getByRole("columnheader", { name: "機会ロス" })).toBeVisible();
  }
  await expect(page.getByRole("columnheader", { name: "現在庫" })).toBeVisible();
  await expectShortNames(page);
});

/** 比べる相手は「前年の同じ月」。見える文字にも、読み上げの名前にも、前の言い方がない */
async function expectLastYear(page: Page) {
  await expect(page.locator("body")).not.toContainText("前の年の同じ月");
  await expect(page.locator('[aria-label*="前の年の同じ月"]')).toHaveCount(0);
}

test("T-720: 最初の画面・レポート・覚えている設定・ガイド・売上の答えに、「前の年の同じ月」が出ない", async ({ page }) => {
  await login(page);
  await expect(page.getByRole("region", { name: "売上の推移", exact: true })).toContainText("前年の同じ月");
  await expectLastYear(page);

  await page.goto("/reports#sales");
  await expect(page.getByRole("img", { name: "月別の売上の折れ線グラフ" })).toContainText("前年の同じ月");
  await expect(page.getByText("前年比 = 前年の同じ月との比。")).toBeVisible();
  await expectLastYear(page);

  await page.goto("/preferences");
  await expect(page.getByRole("radio", { name: /^前年の同じ月/ })).toBeVisible();
  await expectLastYear(page);

  // ガイドの選択肢: 売上 → 店舗別 → 分けない → 今月
  await page.goto("/");
  await page.getByRole("button", { name: "ガイド", exact: true }).click();
  const pick = (prompt: string, choice: string | RegExp) => page.getByRole("group", { name: prompt }).getByRole("button", { name: choice }).first().click();
  await pick("何の数字を見ますか？", /^売上$/);
  await pick("どう分けて見ますか？", "店舗別");
  await pick("もう 1 つ分けますか？", /./);
  await pick("いつの数字ですか？", /^今月/);
  await expect(page.getByRole("button", { name: "前年の同じ月と比べる" })).toBeVisible();
  await expectLastYear(page);

  // 比べた売上の答え（グラフと表）
  await page.goto("/");
  const result = {
    kind: "sales", period: { from: "2026-11-01", to: "2026-11-30" }, group_by: ["store"], compare: "previous_year", compare_period: { from: "2025-11-01", to: "2025-11-30" },
    rows: [{ store_id: 1, store_name: "新宿店", sales_amount: 977, compare_amount: 1000, ratio: 0.977 }],
  };
  await page.route("**/api/chat", (route) =>
    route.fulfill({ json: { conversation_id: "3f2b8c1a-5d4e-4a7b-9c6d-1e2f3a4b5c6d", answer_id: 1, outcome: "answered", message: "答えの文です。", result } }),
  );
  await ask(page, "2026 年 11 月の店舗別の売上を、前年の同じ月と比べて");
  const answer = page.getByRole("main").locator(".exchange").last();
  await expect(answer.getByRole("img", { name: "店舗別の売上の棒グラフ" })).toContainText("前年の同じ月");
  await expect(answer.getByRole("group", { name: "根拠" })).toContainText("前年の同じ月: 2025-11-01");
  await expectLastYear(page);
  await answer.getByRole("button", { name: "表", exact: true }).click();
  await expect(answer.getByRole("columnheader", { name: "前年の同じ月（円）" })).toBeVisible();
  await expectLastYear(page);
});
