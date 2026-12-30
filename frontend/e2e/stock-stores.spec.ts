// 在庫の推移のページの、店舗の切り替えと「店舗別」の表（D-20。docs/adr/0092-stock-trend-stores.md）。
// E2E の DB には在庫がないので、API の返事を差し替えて確かめる（計算と並びは go test）。
import { expect, test, type Page } from "@playwright/test";
import { login } from "./helpers";

const dayOf = (offset: number) => new Date(Date.parse("2026-11-30T00:00:00Z") + offset * 86_400_000).toISOString().slice(0, 10);

type Shape = { id: number; name: string; stock: number; shortfall: number; lost: number; risk: number; tier: string; stocks: number[] };

/** 1 店舗の推移。stocks は、最後の数日の終わりの在庫（最後が現在庫） */
const trendOf = ({ id, name, stock, shortfall, lost, risk, tier, stocks }: Shape) => ({
  as_of: "2026-11-30",
  store_id: id,
  store_name: name,
  product_id: 176,
  product_name: "歯ブラシ",
  stock,
  on_order: 0,
  next_delivery: "2026-12-03",
  next_orderable_delivery: "2026-12-03",
  reorder_point: stock + shortfall,
  below_reorder_point: shortfall > 0,
  shortfall,
  stockout_expected: lost > 0,
  lost_sales: lost,
  history: stocks.map((units, i) => ({ day: dayOf(i - stocks.length + 1), stock: units, received: i === 1 ? 90 : 0, sold: 10 })),
  forecast_daily: [30, 30],
  arrivals_daily: [0, 0],
  reorder_point_daily: [stock + shortfall, 40, 0],
  stockout_risk: risk,
  risk_tier: tier,
  risk_from: tier === "none" || tier === "out" ? null : "2026-12-01",
  order_days: [{ day: "2026-11-29", next_order_day: "2026-12-02", reorder_point: 120, reorder_line: 58, safety_stock: 30, stock_with_on_order: 90 }],
});
const NAGOYA = trendOf({ id: 7, name: "名古屋栄店", stock: 8, shortfall: 74, lost: 9360, risk: 0.9999, tier: "high", stocks: [0, 80, 0, 0, 8] });
const UMEDA = trendOf({ id: 4, name: "梅田店", stock: 80, shortfall: 34, lost: 720, risk: 0.585, tier: "high", stocks: [10, 90, 0, 85, 80] });
const NAMBA = trendOf({ id: 5, name: "難波店", stock: 55, shortfall: 0, lost: 0, risk: 0.02, tier: "none", stocks: [20, 100, 75, 65, 55] });
const SAKAI = trendOf({ id: 6, name: "堺店", stock: 0, shortfall: 43, lost: 0, risk: 1, tier: "out", stocks: [15, 95, 20, 10, 0] });
const STORES = [NAGOYA, UMEDA, SAKAI, NAMBA]; // API の並び

/** 1 組の推移と、店舗ごとの推移の、API の返事を差し替えて、名古屋栄店のページを開く。1 組の推移の問い合わせを、requests に残す */
async function open(page: Page, stores: { status: number; body: unknown }, requests: string[] = []) {
  await page.route("**/api/inventory/stock-trend?**", async (route) => {
    const query = new URL(route.request().url()).searchParams;
    requests.push(query.toString());
    const body = STORES.find((store) => String(store.store_id) === query.get("store_id"));
    await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(body) });
  });
  await page.route("**/api/inventory/store-trends?product_id=176", (route) => route.fulfill({ status: stores.status, contentType: "application/json", body: JSON.stringify(stores.body) }));
  await page.goto("/reports/stock/7/176");
  await expect(title(page, "名古屋栄店")).toBeVisible();
}

const title = (page: Page, store: string) => page.getByRole("heading", { level: 1, name: `${store}の歯ブラシ`, exact: true });
const picker = (page: Page) => page.getByRole("combobox", { name: "店舗", exact: true });
const table = (page: Page) => page.getByRole("table", { name: "店舗別" });
const chart = (page: Page, store: string) => page.getByRole("img", { name: new RegExp(`^${store}の歯ブラシ の在庫の推移。`) });
const kpi = (page: Page, id: string) => page.locator(`[data-kpi="${id}"]`);

test("T-770: 「店舗別」の表は、全店舗を API の順に並べ、見ている店舗に印を付ける。小さなグラフの縦の目盛りは、全店舗で同じ", async ({ page }) => {
  await login(page);
  await open(page, { status: 200, body: { stores: STORES } });

  await expect(page.getByRole("heading", { level: 2, name: "店舗別" })).toBeVisible();
  await expect(table(page).getByRole("columnheader")).toHaveText(["店舗", "欠品リスク", "在庫（直近 28 日）", "在庫が切れた日", "現在庫（個）", "不足数（個）", "機会ロス見込み（円）"]);
  // % の意味は、見出しにカーソルを当てると出る
  await table(page).getByRole("button", { name: "欠品リスク", exact: true }).hover();
  await expect(page.locator('[data-slot="popover-content"]')).toHaveText("次回発注の入荷の前の日までに、在庫が 0 になる確率です。");
  const rows = table(page).getByRole("row");
  await expect(rows).toHaveCount(5);
  const cells = (row: number) => rows.nth(row).locator("th, td");
  await expect(cells(1)).toHaveText(["名古屋栄店表示中", "高 99%", "", "3 日", "8", "74", "9,360"]);
  await expect(cells(2)).toHaveText(["梅田店", "高 58%", "", "1 日", "80", "34", "720"]);
  await expect(cells(3)).toHaveText(["堺店", "欠品中", "", "1 日", "0", "43", "0"]);
  await expect(cells(4)).toHaveText(["難波店", "5% 未満", "", "0 日", "55", "—", "0"]); // 発注点以下でなければ、不足は「—」
  await expect(table(page).locator('[aria-current="true"]')).toHaveText("名古屋栄店");

  // 小さなグラフ: 在庫の線は、入荷の所で縦に上がる。赤い線は発注点の平均、赤い点は在庫が切れた日
  const graph = (row: number) => rows.nth(row).getByRole("img");
  await expect(graph(1)).toHaveAccessibleName("名古屋栄店の直近 28 日の在庫。切れた日は 3 日");
  await expect(graph(1).locator("circle")).toHaveCount(3);
  // 発注点の平均（58）は全店舗で同じなので、目盛りがそろっていれば、線の高さも同じ
  const heights = await table(page).locator("[data-reorder-line]").evaluateAll((lines) => lines.map((line) => line.getAttribute("y1")));
  expect(heights).toHaveLength(4);
  expect(new Set(heights).size).toBe(1);
});

test("T-770: 上の帯の欄で店舗を選ぶと、数字とグラフと URL が、その店舗に替わる。戻ると、前の店舗に戻る", async ({ page }) => {
  const requests: string[] = [];
  await login(page);
  await open(page, { status: 200, body: { stores: STORES } }, requests);
  await expect(picker(page)).toHaveValue("7");
  await expect(picker(page).getByRole("option")).toHaveText(["梅田店", "難波店", "堺店", "名古屋栄店"]); // 店舗の番号の順

  await picker(page).selectOption({ label: "梅田店" });
  await expect(page).toHaveURL(/\/reports\/stock\/4\/176$/);
  await expect(chart(page, "梅田店")).toBeVisible();
  await expect(kpi(page, "stock")).toHaveText(/^現在庫\s*80\s*個$/);
  await expect(title(page, "梅田店")).toBeVisible();
  await expect(table(page).locator('[aria-current="true"]')).toHaveText("梅田店");
  expect(requests).toEqual(["store_id=7&product_id=176"]); // 切り替えでは、読み直さない

  await page.goBack();
  await expect(page).toHaveURL(/\/reports\/stock\/7\/176$/);
  await expect(chart(page, "名古屋栄店")).toBeVisible();
  await expect(picker(page)).toHaveValue("7");

  // 替えた後の URL を開き直しても、その店舗が出る
  await page.goForward();
  await expect(chart(page, "梅田店")).toBeVisible();
  await page.reload();
  await expect(chart(page, "梅田店")).toBeVisible();
  await expect(picker(page)).toHaveValue("4");
});

test("T-770: 表の店舗を押すと、上の数字とグラフが替わり、ページの上に戻る", async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 600 });
  await login(page);
  await open(page, { status: 200, body: { stores: STORES } });
  const namba = table(page).getByRole("link", { name: "難波店" });
  await expect(namba).toHaveAttribute("href", "/reports/stock/5/176"); // 別のタブでも開ける
  await namba.scrollIntoViewIfNeeded();
  expect(await page.evaluate(() => window.scrollY)).toBeGreaterThan(0);

  await namba.click();
  await expect(page).toHaveURL(/\/reports\/stock\/5\/176$/);
  await expect(chart(page, "難波店")).toBeVisible();
  await expect(kpi(page, "shortfall")).toHaveText(/^不足数\s*—$/);
  await expect(picker(page)).toHaveValue("5");
  await expect.poll(() => page.evaluate(() => window.scrollY)).toBe(0);
});

test("T-770: 店舗を替えたあと、ほかのページへ移って戻っても、替えた店舗が出る", async ({ page }) => {
  await login(page);
  await open(page, { status: 200, body: { stores: STORES } });
  await picker(page).selectOption({ label: "梅田店" });
  await expect(chart(page, "梅田店")).toBeVisible();
  await page.getByRole("navigation", { name: "現在地" }).getByRole("link", { name: "在庫", exact: true }).click();
  await expect(page).toHaveURL(/\/reports#stock/);
  await page.goBack();
  await expect(page).toHaveURL(/\/reports\/stock\/4\/176$/);
  await expect(chart(page, "梅田店")).toBeVisible();
  await expect(picker(page)).toHaveValue("4");
});

test("T-770: 見られる店舗が 1 つなら（店長）、店舗の欄も「店舗別」の表も出ない", async ({ page }) => {
  await login(page);
  const answered = page.waitForResponse("**/api/inventory/store-trends?product_id=176");
  await open(page, { status: 200, body: { stores: [NAGOYA] } });
  await answered;
  await expect(chart(page, "名古屋栄店")).toBeVisible();
  await expect(picker(page)).toHaveCount(0);
  await expect(page.getByRole("heading", { name: "店舗別" })).toHaveCount(0);
});

test("T-770: 表だけが読めないときは、その理由が表の所に出て、上の数字とグラフはそのまま", async ({ page }) => {
  await login(page);
  await open(page, { status: 500, body: { code: "internal", message: "内部の誤り" } });
  await expect(page.getByText("店舗別の在庫を読めませんでした。少し待って、もう一度開いてください。")).toBeVisible();
  await expect(chart(page, "名古屋栄店")).toBeVisible();
  await expect(kpi(page, "stock")).toHaveText(/^現在庫\s*8\s*個$/);
  await expect(picker(page)).toHaveCount(0);
});

test("T-773: 題は「<店舗>の<商品>」で、日付は、グラフの横軸に「11/30 時点」と出る。店舗を替えると、題も替わる", async ({ page }) => {
  await login(page);
  await open(page, { status: 200, body: { stores: STORES } });
  await expect(chart(page, "名古屋栄店").getByText("11/30 時点", { exact: true })).toBeVisible();
  await expect(page.getByText(/在庫の推移・/)).toHaveCount(0);

  await picker(page).selectOption({ label: "梅田店" });
  await expect(title(page, "梅田店")).toBeVisible();
  await table(page).getByRole("link", { name: "堺店" }).click();
  await expect(title(page, "堺店")).toBeVisible();
  await page.goBack();
  await expect(title(page, "梅田店")).toBeVisible();
  await expect(page.getByRole("heading", { level: 1 })).toHaveCount(1);
});

test("T-775: 店舗を選ぶ欄は、上の帯に出る。店舗を替えても、帯の「ホーム」と「在庫 › 発注点」は残る", async ({ page }) => {
  await login(page);
  await open(page, { status: 200, body: { stores: STORES } });
  const bar = page.locator("[data-page-bar]");
  await bar.getByRole("combobox", { name: "店舗", exact: true }).selectOption({ label: "梅田店" });
  await expect(title(page, "梅田店")).toBeVisible();
  await expect(bar.getByRole("link")).toHaveText([/ホーム$/, "在庫", "発注点"]);
  await expect(page.getByRole("combobox", { name: "店舗", exact: true })).toHaveCount(1);
});

test("T-773: 店舗を選ぶ欄の無いとき（店長）も、題に店舗名が出る", async ({ page }) => {
  await login(page);
  await open(page, { status: 200, body: { stores: [NAGOYA] } });
  await expect(title(page, "名古屋栄店")).toBeVisible();
  await expect(picker(page)).toHaveCount(0);
});
