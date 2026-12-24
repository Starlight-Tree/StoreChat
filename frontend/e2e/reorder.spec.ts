// 在庫の「発注点」タブ（D-20。docs/adr/0053-reorder-point.md）。E2E の DB には、在庫がない（reports.hurl が行 0 を前提にする）ので、
// 表示は、API の返事を差し替えて確かめる（計算は go test、本物の中継は「出せないとき」の 1 本）。
import { expect, test, type Page } from "@playwright/test";
import { login } from "./helpers";

async function loginAsManager(page: Page) {
  await page.goto("/login");
  await page.getByLabel("メールアドレス").fill(process.env.E2E_MANAGER_EMAIL ?? "");
  await page.getByLabel("パスワード").fill(process.env.E2E_PASSWORD ?? "");
  await page.getByRole("button", { name: "ログイン", exact: true }).click();
  await expect(page.getByLabel("質問を入力")).toBeVisible();
}

const row = (store: string, stock: number, point: number, shortfall: number, next: string, stockout: boolean, lost = 0) => ({
  store_id: store === "池袋店" ? 3 : 1,
  store_name: store,
  product_id: 101,
  product_name: "牛乳 1L",
  stock,
  reorder_point: point,
  shortfall,
  next_delivery: next,
  next_orderable_delivery: next,
  on_order: 0,
  stockout_expected: stockout,
  lost_sales: lost,
  arrivals_daily: [] as number[],
  stockout_risk: 0,
  risk_tier: "none",
  risk_from: null as string | null,
});

/** 発注点の API の返事を差し替える。要求の問い合わせ（?store_id=…）を、requests に残す。 */
async function mockReorder(page: Page, body: unknown, requests: string[] = []) {
  await page.route("**/api/inventory/reorder-points**", async (route) => {
    requests.push(new URL(route.request().url()).search);
    await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(body) });
  });
}

// 「状態」の列の中身は T-441、「欠品のリスク」の列の中身は T-499、「在庫の推移」の列の中身（グラフ）は T-421 で確かめる
const STATUS_CELL = /[\s\S]*/;
const RISK_CELL = /[\s\S]*/;
const CHART_CELL = /[\s\S]*/;

const reorderTab = (page: Page) => page.getByRole("tab", { name: "発注点", exact: true });

async function openReorder(page: Page) {
  await page.goto("/reports#stock");
  await expect(page.getByRole("heading", { level: 1, name: "月次レポート › 在庫" })).toBeVisible();
  await reorderTab(page).click();
}

test("T-417: 「在庫」に「発注点」のタブが出て、押すと、在庫の日付・件数・状態ごとの件数と表が出る。行は API の順のまま。月を替えても、中身は変わらない", async ({ page }) => {
  // API の順（失う売上の多い順）。2 行目は欠品中だが、画面で並べ替えないので、2 行目のまま
  await mockReorder(page, {
    as_of: "2026-11-30",
    total: 2,
    out_of_stock: 1,
    runs_out: 1,
    rows: [row("池袋店", 1, 7.3, 7, "2026-12-02", true, 1200), row("新宿店", 0, 13.8, 14, "2026-12-03", true, 400)],
  });
  await login(page);
  await page.goto("/reports#stock");
  await expect(page.getByRole("tab")).toHaveText(["地域別", "店舗別", "欠品の見込み", "発注点"]);
  await reorderTab(page).click();

  await expect(page.getByText("2026-11-30 の在庫と、その先の予測から。全 2 件を、欠品で失う売上の多い順に")).toBeVisible();
  await expect(page.getByText("欠品中 1 件・入庫までに切れる 1 件・入庫までもつ 0 件")).toBeVisible();
  const table = page.getByRole("table", { name: "発注点" });
  await expect(table.getByRole("columnheader")).toHaveText(["店舗", "商品", "状態", "欠品のリスク", "在庫の推移", "今の在庫（個）", "発注済み（個）", "発注点（個）", "不足の目安（個）", "失う売上の見込み（円）"]);
  await expect(table.getByRole("row").nth(1).getByRole("cell")).toHaveText(["池袋店", "牛乳 1L", STATUS_CELL, RISK_CELL, CHART_CELL, "1", "0", "7.3", "7", "1,200"]);
  await expect(table.getByRole("row").nth(2).getByRole("cell")).toHaveText(["新宿店", "牛乳 1L", STATUS_CELL, RISK_CELL, CHART_CELL, "0", "0", "13.8", "14", "400"]);

  // 月は、レポートの月。発注点は、いつもデータの最後の日の時点なので、替えても同じ
  await page.getByRole("combobox", { name: "月", exact: true }).selectOption("2026-10");
  await expect(page.getByRole("heading", { level: 1, name: "月次レポート › 在庫" })).toBeVisible();
  if ((await reorderTab(page).getAttribute("aria-selected")) !== "true") await reorderTab(page).click();
  await expect(page.getByText("2026-11-30 の在庫と、その先の予測から。全 2 件を、欠品で失う売上の多い順に")).toBeVisible();
  await expect(table.getByRole("row")).toHaveCount(3);
});

test("T-417: 20 件より多いときは、「全 574 件のうち 20 件」の形で出す", async ({ page }) => {
  const rows = Array.from({ length: 20 }, (_, i) => ({ ...row("新宿店", 0, 50 - i, 50 - i, "2026-12-03", true, 1000 - i * 10), product_id: 200 + i, product_name: `品${i}` }));
  await mockReorder(page, { as_of: "2026-11-30", total: 574, out_of_stock: 30, runs_out: 40, rows });
  await login(page);
  await openReorder(page);
  await expect(page.getByText("2026-11-30 の在庫と、その先の予測から。全 574 件のうち 20 件を、欠品で失う売上の多い順に")).toBeVisible();
  await expect(page.getByText("欠品中 30 件・入庫までに切れる 40 件・入庫までもつ 504 件")).toBeVisible();
  await expect(page.getByRole("table", { name: "発注点" }).getByRole("row")).toHaveCount(21);
});

test("T-421: 表の行ごとに、在庫の推移のグラフが出る。実線・点線・日ごとの発注点の線と帯・次に発注できる入庫までの灰色の背景・切れる日の説明も出る", async ({ page }) => {
  await mockReorder(page, {
    as_of: "2026-11-30",
    total: 2,
    out_of_stock: 0,
    runs_out: 1,
    rows: [
      { ...row("池袋店", 1, 7.3, 7, "2026-12-02", true, 600), stock_history: [9, 5, 2, 1], forecast_daily: [4], reorder_point_daily: [7.3, 0] },
      { ...row("新宿店", 12, 13.8, 2, "2026-12-03", false), stock_history: [20, 16, 12], forecast_daily: [1, 1], reorder_point_daily: [13.8, 6.9, 0] },
    ],
  });
  await login(page);
  await openReorder(page);

  for (const legend of ["在庫（直近 14 日）", "予測で引いた在庫", "発注点（日ごと）", "次に発注できる入庫まで", "切れる日"]) {
    await expect(page.getByText(legend, { exact: true })).toBeVisible();
  }

  const table = page.getByRole("table", { name: "発注点" });
  await expect(table.getByRole("img", { name: /の在庫の推移/ })).toHaveCount(2);
  const first = table.getByRole("img", { name: "池袋店の牛乳 1L の在庫の推移。今 1 個、発注点 7.3、12/2 の入庫まで" });
  const second = table.getByRole("img", { name: "新宿店の牛乳 1L の在庫の推移。今 12 個、発注点 13.8、12/3 の入庫まで" });
  await expect(first).toBeVisible();
  await expect(second).toBeVisible();
  // 描いた線: 実線と点線の 2 本と、日ごとの発注点の線と帯（docs/adr/0065-stock-trend.md）。背景は、次に発注できる入庫までの 1 つ。点は、今の在庫と、切れる日（池袋店は 12/1 に切れる。新宿店は切れない）
  await expect(first.locator(".recharts-line")).toHaveCount(2);
  await expect(first.locator(".recharts-area")).toHaveCount(1);
  await expect(first.locator(".recharts-reference-area")).toHaveCount(1);
  await expect(first.locator(".recharts-reference-dot")).toHaveCount(2);
  await expect(second.locator(".recharts-reference-dot")).toHaveCount(1);
});

test("T-441: 状態の列は、欠品中・入庫までに切れる・入庫までもつの名前と、日付の 1 行の 2 段で出る", async ({ page }) => {
  await mockReorder(page, {
    as_of: "2026-11-30",
    total: 3,
    out_of_stock: 1,
    runs_out: 1,
    rows: [
      { ...row("新宿店", 0, 5.2, 6, "2026-12-03", true, 400), product_id: 101, forecast_daily: [1, 1] },
      { ...row("池袋店", 1, 7.3, 7, "2026-12-03", true, 700), product_id: 102, forecast_daily: [0.5, 4] },
      { ...row("新宿店", 12, 13.8, 2, "2026-12-03", false), product_id: 103, forecast_daily: [1, 1] },
    ],
  });
  await login(page);
  await openReorder(page);

  const table = page.getByRole("table", { name: "発注点" });
  const status = (n: number) => table.getByRole("row").nth(n).getByRole("cell").nth(2);
  await expect(status(1)).toHaveText(/^\s*欠品中\s*12\/3 の入庫まで\s*$/);
  await expect(status(2)).toHaveText(/^\s*入庫までに切れる\s*12\/2 に切れる・入庫は 12\/3\s*$/);
  await expect(status(3)).toHaveText(/^\s*入庫までもつ\s*12\/3 の入庫まで\s*$/);
});

test("T-495: 発注済みの数がある組は、グラフの名前に「発注済み n 個」が入り、切れる日は、届く数を入荷の日に足して数える", async ({ page }) => {
  // 渋谷店の牛乳。在庫 1 で、12/1 に発注済みの 10 個が届く。1 日 4 個売れる見込みで、11 − 4 − 4 ＝ 3 個のまま 12/3 に切れる。
  // 次に発注できる入庫は 12/4（docs/adr/0066-order-lead-time.md）
  await mockReorder(page, {
    as_of: "2026-11-30",
    total: 1,
    out_of_stock: 0,
    runs_out: 1,
    rows: [{
      ...row("渋谷店", 1, 15.5, 5, "2026-12-01", true, 200),
      store_id: 2,
      next_orderable_delivery: "2026-12-04",
      on_order: 10,
      stock_history: [6, 3, 1],
      forecast_daily: [4, 4, 4],
      arrivals_daily: [10, 0, 0],
      reorder_point_daily: [15.5, 10.8, 6, 0],
    }],
  });
  await login(page);
  await openReorder(page);

  const table = page.getByRole("table", { name: "発注点" });
  await expect(table.getByRole("row").nth(1).getByRole("cell").nth(2)).toHaveText(/^\s*入庫までに切れる\s*12\/3 に切れる・入庫は 12\/4\s*$/);
  await expect(table.getByRole("row").nth(1).getByRole("cell").nth(6)).toHaveText("10");
  const chart = table.getByRole("img", { name: "渋谷店の牛乳 1L の在庫の推移。今 1 個・発注済み 10 個、発注点 15.5、12/4 の入庫まで" });
  await expect(chart).toBeVisible();
  await expect(chart.locator(".recharts-reference-dot")).toHaveCount(2); // 今の在庫と、切れる日（12/3）
});

test("T-499: 欠品のリスクの列は、段階と確率（切り捨ての %）の「高 62%」と、おそれが出る日の「12/2 から」の 2 段で出す。5% 未満（段階なし）は「—」", async ({ page }) => {
  // 段階と日は API のまま（docs/adr/0067-stockout-risk.md）。% は切り捨てなので、段階の境（50%）の手前は「中 49%」
  await mockReorder(page, {
    as_of: "2026-11-30",
    total: 4,
    out_of_stock: 0,
    runs_out: 1,
    rows: [
      { ...row("池袋店", 1, 7.3, 7, "2026-12-03", true, 900), product_id: 101, stockout_risk: 0.624, risk_tier: "high", risk_from: "2026-12-02" },
      { ...row("新宿店", 4, 6.1, 3, "2026-12-03", false, 300), product_id: 102, stockout_risk: 0.499, risk_tier: "medium", risk_from: "2026-12-01" },
      { ...row("新宿店", 6, 6.5, 1, "2026-12-03", false, 100), product_id: 103, stockout_risk: 0.071, risk_tier: "low", risk_from: "2026-12-02" },
      { ...row("新宿店", 7, 7.2, 1, "2026-12-03", false), product_id: 104, stockout_risk: 0.031, risk_tier: "none", risk_from: null },
    ],
  });
  await login(page);
  await openReorder(page);

  const table = page.getByRole("table", { name: "発注点" });
  const risk = (n: number) => table.getByRole("row").nth(n).getByRole("cell").nth(3);
  await expect(risk(1)).toHaveText(/^\s*高 62%\s*12\/2 から\s*$/);
  await expect(risk(2)).toHaveText(/^\s*中 49%\s*12\/1 から\s*$/);
  await expect(risk(3)).toHaveText(/^\s*低 7%\s*12\/2 から\s*$/);
  await expect(risk(4)).toHaveText(/^\s*—\s*$/);
});

test("T-418: 発注点を下回る商品が 0 件なら「発注点を下回る商品は、ありません。」が出る", async ({ page }) => {
  await mockReorder(page, { as_of: "2026-11-30", total: 0, rows: [] });
  await login(page);
  await openReorder(page);
  await expect(page.getByText("発注点を下回る商品は、ありません。")).toBeVisible();
  await expect(page.getByRole("table", { name: "発注点" })).toHaveCount(0);
});

test("T-418: 在庫か予測がなくて出せないとき（API の 404）は、その理由が出る", async ({ page }) => {
  await login(page);
  await openReorder(page); // E2E の DB には在庫がないので、本物の API が 404 を返す
  await expect(page.getByText("発注点を出せません。在庫と予測が、まだそろっていません。")).toBeVisible();
});

test("T-419: 発注点の要求には、選んでいる店舗の番号が付く（店長は担当の店舗、本部は選んだ店舗。選ばなければ付けない）", async ({ page, browser }) => {
  const empty = { as_of: "2026-11-30", total: 0, rows: [] };

  const hq: string[] = [];
  await mockReorder(page, empty, hq);
  await login(page);
  await openReorder(page);
  await expect(page.getByText("発注点を下回る商品は、ありません。")).toBeVisible();
  expect(hq.at(-1)).toBe("");
  await page.getByRole("combobox", { name: "店舗", exact: true }).selectOption({ label: "渋谷店" });
  await expect(page.getByRole("heading", { level: 1, name: "月次レポート › 在庫" })).toBeVisible();
  if ((await reorderTab(page).getAttribute("aria-selected")) !== "true") await reorderTab(page).click();
  await expect.poll(() => hq.at(-1)).toBe("?store_id=2");

  const context = await browser.newContext();
  const managerPage = await context.newPage();
  const manager: string[] = [];
  await mockReorder(managerPage, empty, manager);
  await loginAsManager(managerPage);
  await openReorder(managerPage);
  await expect(managerPage.getByText("発注点を下回る商品は、ありません。")).toBeVisible();
  expect(manager.at(-1)).toBe("?store_id=1");
  await context.close();
});
