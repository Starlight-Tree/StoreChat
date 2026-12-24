// 最初の画面のまとめ（C-18。docs/adr/0068-home-briefing.md）。月の集計は E2E の DB（backend/e2e/aggregates.sql。2026-11:
// 新宿店 売上 900・渋谷店 1,800。前の年は 600・1,500）から読む。E2E の DB には在庫がない（発注点の API は 404）ので、
// 発注点は返事を差し替える。文の組み立ての場合分けは、月の集計の返事の数を差し替えて確かめる。
import { expect, test, type Page } from "@playwright/test";
import { login } from "./helpers";

async function loginAsManager(page: Page) {
  await page.goto("/login");
  await page.getByLabel("メールアドレス").fill(process.env.E2E_MANAGER_EMAIL ?? "");
  await page.getByLabel("パスワード").fill(process.env.E2E_PASSWORD ?? "");
  await page.getByRole("button", { name: "ログイン", exact: true }).click();
  await expect(page.getByLabel("質問を入力")).toBeVisible();
}

const row = {
  store_id: 1,
  store_name: "新宿店",
  product_id: 101,
  product_name: "洗濯洗剤",
  stock: 0,
  reorder_point: 9.5,
  shortfall: 10,
  next_delivery: "2026-12-03",
  next_orderable_delivery: "2026-12-03",
  on_order: 0,
  arrivals_daily: [] as number[],
  stockout_expected: true,
  lost_sales: 25600,
  stockout_risk: 1,
  risk_tier: "high",
  risk_from: "2026-12-01",
};

const REORDER = { as_of: "2026-11-30", total: 3, out_of_stock: 1, runs_out: 0, high_risk: 2, medium_risk: 5, low_risk: 9, rows: [row] };

async function stubReorder(page: Page, result: object = REORDER) {
  await page.route("**/api/inventory/reorder-points**", (route) => route.fulfill({ json: result }));
}

test("T-504: 最初の画面の題に、だれの・いつまでのデータかが出る", async ({ page }) => {
  await stubReorder(page);
  await login(page);
  await expect(page.getByRole("heading", { level: 1, name: "全店舗のまとめ" })).toBeVisible();
  await expect(page.getByText("11/30 までのデータ")).toBeVisible();
});

test("T-504: 店長には、担当の店舗のまとめが出る", async ({ page }) => {
  await stubReorder(page);
  await loginAsManager(page);
  await expect(page.getByRole("heading", { level: 1, name: "新宿店のまとめ" })).toBeVisible();
});

test("T-504: 月の集計が読めないときは、まとめと指標を出さず、質問の欄と要対応は出す", async ({ page }) => {
  await stubReorder(page);
  await page.route("**/api/reports/monthly", (route) => route.fulfill({ status: 500, json: { code: "internal", message: "失敗" } }));
  await login(page);
  await expect(page.getByRole("heading", { name: "要対応" })).toBeVisible();
  await expect(page.getByLabel("質問を入力")).toBeVisible();
  await expect(page.getByRole("heading", { level: 1, name: "まとめ" })).toBeVisible();
  await expect(page.getByRole("heading", { name: /今日のまとめ/ })).toHaveCount(0);
  await expect(page.getByRole("heading", { name: "追っている指標" })).toHaveCount(0);
});
