// 最初の画面の「要対応」（D-20。docs/adr/0063-action-alerts.md）。E2E の DB には在庫がない（発注点の API は 404）ので、
// 中身は発注点の API の返事を差し替えて確かめる（件数と並びの計算は go test。読めないときは、本物の API の 404）。
import { expect, test, type Page } from "@playwright/test";
import { ask, expectNoViolations, login } from "./helpers";

async function loginAsManager(page: Page) {
  await page.goto("/login");
  await page.getByLabel("メールアドレス").fill(process.env.E2E_MANAGER_EMAIL ?? "");
  await page.getByLabel("パスワード").fill(process.env.E2E_PASSWORD ?? "");
  await page.getByRole("button", { name: "ログイン", exact: true }).click();
  await expect(page.getByLabel("質問を入力")).toBeVisible();
}

const row = (productId: number, product: string, store: string, stock: number, stockout: boolean, lost: number, risk = 0, tier = "none", from: string | null = null) => ({
  store_id: store === "池袋店" ? 3 : 1,
  store_name: store,
  product_id: productId,
  product_name: product,
  stock,
  reorder_point: 9.5,
  shortfall: 10 - stock,
  next_delivery: "2026-12-03",
  next_orderable_delivery: "2026-12-03",
  on_order: 0,
  arrivals_daily: [] as number[],
  stockout_expected: stockout,
  lost_sales: lost,
  // 今の在庫が 0 の組は、段階が out（欠品中）で確率 1（docs/adr/0069-stockout-terms.md）
  stockout_risk: stock === 0 ? 1 : risk,
  risk_tier: stock === 0 ? "out" : tier,
  risk_from: stock === 0 ? null : from,
});

const DETERGENT = row(101, "洗濯洗剤", "新宿店", 0, true, 25600);
const CHICKEN = row(102, "唐揚げ（大盛り）", "池袋店", 2, true, 10368, 0.624, "high", "2026-12-02");
const TEA = row(104, "緑茶 500ml", "池袋店", 0, true, 800);
const BREAD = row(105, "食パン 6 枚切り", "新宿店", 0, true, 0);
// 一覧（rows）は、欠品中と「高」が混ざる。要対応に出るのは、欠品中の組だけの 3 件（top_out。docs/adr/0082-home-priority-items.md）
const RESULT = {
  as_of: "2026-11-30",
  total: 503,
  out_of_stock: 24,
  high_risk: 59,
  medium_risk: 80,
  low_risk: 100,
  rows: [DETERGENT, CHICKEN, TEA, BREAD],
  top_risk: [{ ...CHICKEN, order_by: "2026-12-02" }],
  top_out: [DETERGENT, TEA, BREAD],
};

/** 発注点の API の返事を差し替える。要求の問い合わせ（?store_id=…）を、requests に残す。 */
async function mockReorder(page: Page, body: unknown, requests: string[] = []) {
  await page.route("**/api/inventory/reorder-points**", async (route) => {
    requests.push(new URL(route.request().url()).search);
    await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(body) });
  });
}

const alerts = (page: Page) => page.getByRole("region", { name: "要対応" });
const counts = (page: Page) => alerts(page).getByRole("link", { name: /発注点の一覧を開く$/ });
const reorderTab = (page: Page) => page.getByRole("tab", { name: "発注点", exact: true });

/** 発注点の返事が届いて、画面に描き終えるまで待つ */
async function settled(page: Page, response: Promise<unknown>) {
  await response;
  await page.evaluate(() => new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))));
}

test("T-465: 会話のない質問の画面に「要対応」が出て、在庫の日付・件数・欠品中の 3 件が出る。行は API の順のまま", async ({ page }) => {
  await mockReorder(page, RESULT);
  await login(page);

  await expect(alerts(page)).toBeVisible();
  await expect(alerts(page)).toContainText("11/30 の在庫から");
  await expect(counts(page)).toBeVisible();
  // 件数の文と、各行の状態の言葉は T-703
  await expect(alerts(page).getByRole("listitem")).toHaveText([/^洗濯洗剤\s*新宿店/, /^緑茶 500ml\s*池袋店/, /^食パン 6 枚切り\s*新宿店/]);

  // 本文の欄が 880px 以上では、推移のグラフの右（docs/adr/0070-home-grid.md）。狭い画面では、入力欄より下
  await page.setViewportSize({ width: 1440, height: 900 });
  const [chart, box] = [await page.getByRole("region", { name: "売上の推移" }).boundingBox(), await alerts(page).boundingBox()];
  expect(box!.x).toBeGreaterThanOrEqual(chart!.x + chart!.width);
  await page.setViewportSize({ width: 1100, height: 800 });
  const [narrowForm, narrowBox] = [await page.getByLabel("質問を入力").boundingBox(), await alerts(page).boundingBox()];
  expect(narrowBox!.y).toBeGreaterThan(narrowForm!.y + narrowForm!.height - 1);
});

test("T-703: 要対応の件数は「欠品中 n 件」と「発注点以下は n 件」。上位 3 件は、欠品中の組だけ", async ({ page }) => {
  await mockReorder(page, RESULT);
  await login(page);

  await expect(counts(page)).toHaveText(/^欠品中 24 件\s*発注点以下は 503 件$/);
  // 読み上げの名前は、見えている文字で始める（WCAG 2.5.3）
  await expect(counts(page)).toHaveAccessibleName("欠品中 24 件 発注点以下は 503 件。発注点の一覧を開く");
  await expect(alerts(page).getByRole("listitem")).toHaveText([
    /^洗濯洗剤\s*新宿店\s*欠品中\s*機会ロス\s*25,600 円$/,
    /^緑茶 500ml\s*池袋店\s*欠品中\s*機会ロス\s*800 円$/,
    /^食パン 6 枚切り\s*新宿店\s*欠品中\s*機会ロス\s*0 円$/,
  ]);
});

test("T-703: 欠品中が 0 件なら、件数は「発注点以下は n 件」だけで、一覧は出さない", async ({ page }) => {
  await mockReorder(page, { ...RESULT, out_of_stock: 0, rows: [CHICKEN], top_out: [] });
  await login(page);
  await expect(counts(page)).toHaveText(/^発注点以下は 503 件$/);
  await expect(counts(page)).toHaveAccessibleName("発注点以下は 503 件。発注点の一覧を開く");
  await expect(alerts(page).getByRole("listitem")).toHaveCount(0);
});

for (const scheme of ["light", "dark"] as const) {
  test(`T-703: 在庫の 3 件と要対応のある最初の画面は、${scheme === "light" ? "ライト" : "ダーク"}で自動検査（axe）の違反がない`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await mockReorder(page, RESULT);
    await login(page);
    await expect(page.getByRole("list", { name: "機会ロスの大きい商品" })).toBeVisible();
    await expect(alerts(page)).toBeVisible();
    await expectNoViolations(page, `${scheme}・在庫の行と要対応`);
  });
}

test("T-466: 要対応の件数を押すと、レポートの「在庫」の「発注点」のタブが開く。在庫のタブを選ぶと、URL が替わる。各行は、その組の在庫の推移のページへ（T-476）", async ({ page }) => {
  await mockReorder(page, RESULT);
  await login(page);

  await counts(page).click();
  await expect(page).toHaveURL(/\/reports#stock-reorder$/);
  await expect(page.getByRole("heading", { level: 1, name: "月次レポート › 在庫" })).toBeVisible();
  await expect(reorderTab(page)).toHaveAttribute("aria-selected", "true");
  await expect(page.getByRole("table", { name: "発注点" })).toBeVisible();

  await page.getByRole("tab", { name: "店舗別", exact: true }).click();
  await expect(page).toHaveURL(/\/reports#stock-stores$/);

  // 各行の行き先は、その組の在庫の推移のページ（docs/adr/0065-stock-trend.md。開いた中身は T-476）
  await page.goto("/");
  await expect(alerts(page).getByRole("listitem").nth(1).getByRole("link")).toHaveAttribute("href", "/reports/stock/3/104");
});

test("T-467: 発注点以下が 0 件のときは、要対応が出ない", async ({ page }) => {
  await mockReorder(page, { as_of: "2026-11-30", total: 0, out_of_stock: 0, high_risk: 0, medium_risk: 0, low_risk: 0, rows: [], top_risk: [], top_out: [] });
  const response = page.waitForResponse("**/api/inventory/reorder-points**");
  await login(page);
  await settled(page, response);
  await expect(page.getByRole("group", { name: "質問の例" })).toBeVisible();
  await expect(alerts(page)).toHaveCount(0);
});

test("T-467: 発注点を読めないとき（API の 404）は、要対応も、理由の文も出ない", async ({ page }) => {
  const response = page.waitForResponse((r) => r.url().includes("/api/inventory/reorder-points") && r.status() === 404);
  await login(page); // E2E の DB には在庫がないので、本物の API が 404 を返す
  await settled(page, response);
  await expect(page.getByRole("group", { name: "質問の例" })).toBeVisible();
  await expect(alerts(page)).toHaveCount(0);
  await expect(page.getByText("発注点を出せません")).toHaveCount(0);
});

test("T-467: ガイドを開いている間と、会話を始めたあとは、要対応が出ない", async ({ page }) => {
  await mockReorder(page, RESULT);
  await page.route("**/api/chat", (route) =>
    route.fulfill({ json: { conversation_id: "3f2b8c1a-5d4e-4a7b-9c6d-1e2f3a4b5c6d", outcome: "refused_out_of_scope", message: "返事です。" } }),
  );
  await login(page);
  await expect(alerts(page)).toBeVisible();

  const guide = page.getByRole("button", { name: "ガイドモード", exact: true });
  await expect(guide).toBeEnabled();
  await guide.click();
  await expect(page.getByRole("region", { name: "ガイドモード" })).toBeVisible();
  await expect(alerts(page)).toHaveCount(0);

  await page.goto("/");
  await expect(alerts(page)).toBeVisible();
  await ask(page, "天気は？");
  await expect(page.getByText("返事です。")).toBeVisible();
  await expect(alerts(page)).toHaveCount(0);
});

test("T-468: 要対応の要求には、店舗の番号を付けない（店長には、API が担当の店舗だけを返す）。店長の画面にも出る", async ({ page, browser }) => {
  const hq: string[] = [];
  await mockReorder(page, RESULT, hq);
  await login(page);
  await expect(alerts(page)).toBeVisible();
  expect(hq.length).toBeGreaterThan(0);
  expect(hq.every((query) => query === "")).toBe(true);

  const context = await browser.newContext();
  const managerPage = await context.newPage();
  const manager: string[] = [];
  await mockReorder(managerPage, RESULT, manager);
  await loginAsManager(managerPage);
  await expect(alerts(managerPage)).toBeVisible();
  expect(manager.length).toBeGreaterThan(0);
  expect(manager.every((query) => query === "")).toBe(true);
  await context.close();
});
