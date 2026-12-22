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

const row = (store: string, stock: number, point: number, shortfall: number, next: string, stockout: boolean) => ({
  store_id: store === "池袋店" ? 3 : 1,
  store_name: store,
  product_id: 101,
  product_name: "牛乳 1L",
  stock,
  reorder_point: point,
  shortfall,
  next_delivery: next,
  stockout_expected: stockout,
});

/** 発注点の API の返事を差し替える。要求の問い合わせ（?store_id=…）を、requests に残す。 */
async function mockReorder(page: Page, body: unknown, requests: string[] = []) {
  await page.route("**/api/inventory/reorder-points**", async (route) => {
    requests.push(new URL(route.request().url()).search);
    await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(body) });
  });
}

// 「在庫の推移」の列の中身（グラフ）は、T-421 で確かめる
const CHART_CELL = /[\s\S]*/;

const reorderTab = (page: Page) => page.getByRole("tab", { name: "発注点", exact: true });

async function openReorder(page: Page) {
  await page.goto("/reports#stock");
  await expect(page.getByRole("heading", { level: 1, name: "月次レポート › 在庫" })).toBeVisible();
  await reorderTab(page).click();
}

test("T-417: 「在庫」に「発注点」のタブが出て、押すと、在庫の日付・件数と表が出る。月を替えても、中身は変わらない", async ({ page }) => {
  await mockReorder(page, {
    as_of: "2026-11-30",
    total: 2,
    rows: [row("池袋店", 1, 7.3, 7, "2026-12-02", true), row("新宿店", 12, 13.8, 2, "2026-12-03", false)],
  });
  await login(page);
  await page.goto("/reports#stock");
  await expect(page.getByRole("tab")).toHaveText(["地域別", "店舗別", "欠品の見込み", "発注点"]);
  await reorderTab(page).click();

  await expect(page.getByText("2026-11-30 の在庫と、その先の予測から。全 2 件")).toBeVisible();
  const table = page.getByRole("table", { name: "発注点" });
  await expect(table.getByRole("columnheader")).toHaveText(["店舗", "商品", "在庫の推移", "今の在庫（個）", "発注点（個）", "不足の目安（個）", "次の入庫", "欠品の見込み"]);
  await expect(table.getByRole("row", { name: /^池袋店/ }).getByRole("cell")).toHaveText(["池袋店", "牛乳 1L", CHART_CELL, "1", "7.3", "7", "12/2", "あり"]);
  await expect(table.getByRole("row", { name: /^新宿店/ }).getByRole("cell")).toHaveText(["新宿店", "牛乳 1L", CHART_CELL, "12", "13.8", "2", "12/3", "—"]);

  // 月は、レポートの月。発注点は、いつもデータの最後の日の時点なので、替えても同じ
  await page.getByRole("combobox", { name: "月", exact: true }).selectOption("2026-10");
  await expect(page.getByRole("heading", { level: 1, name: "月次レポート › 在庫" })).toBeVisible();
  if ((await reorderTab(page).getAttribute("aria-selected")) !== "true") await reorderTab(page).click();
  await expect(page.getByText("2026-11-30 の在庫と、その先の予測から。全 2 件")).toBeVisible();
  await expect(table.getByRole("row")).toHaveCount(3);
});

test("T-417: 20 件より多いときは、「全 574 件のうち 20 件」の形で出す", async ({ page }) => {
  const rows = Array.from({ length: 20 }, (_, i) => ({ ...row("新宿店", 0, 50 - i, 50 - i, "2026-12-03", true), product_id: 200 + i, product_name: `品${i}` }));
  await mockReorder(page, { as_of: "2026-11-30", total: 574, rows });
  await login(page);
  await openReorder(page);
  await expect(page.getByText("2026-11-30 の在庫と、その先の予測から。全 574 件のうち 20 件")).toBeVisible();
  await expect(page.getByRole("table", { name: "発注点" }).getByRole("row")).toHaveCount(21);
});

test("T-421: 表の行ごとに、在庫の推移のグラフが出る。実線・点線・破線・縦線の説明も出る", async ({ page }) => {
  await mockReorder(page, {
    as_of: "2026-11-30",
    total: 2,
    rows: [
      { ...row("池袋店", 1, 7.3, 7, "2026-12-02", true), stock_history: [9, 5, 2, 1], forecast_daily: [4] },
      { ...row("新宿店", 12, 13.8, 2, "2026-12-03", false), stock_history: [20, 16, 12], forecast_daily: [1, 1] },
    ],
  });
  await login(page);
  await openReorder(page);

  await expect(page.getByText("実線: 直近 14 日の在庫")).toBeVisible();
  await expect(page.getByText("点線: 次の入庫の前の日までの、予測で引いた在庫")).toBeVisible();
  await expect(page.getByText("破線: 発注点")).toBeVisible();
  await expect(page.getByText("縦線: 次の入庫の日")).toBeVisible();

  const table = page.getByRole("table", { name: "発注点" });
  await expect(table.getByRole("img", { name: /の在庫の推移/ })).toHaveCount(2);
  const first = table.getByRole("img", { name: "池袋店の牛乳 1L の在庫の推移。今 1 個、発注点 7.3、12/2 に入庫" });
  await expect(first).toBeVisible();
  await expect(table.getByRole("img", { name: "新宿店の牛乳 1L の在庫の推移。今 12 個、発注点 13.8、12/3 に入庫" })).toBeVisible();
  // 描いた線: 実線と点線の 2 本。基準の線は、発注点の横線と、次の入庫の縦線の 2 本
  await expect(first.locator(".recharts-line")).toHaveCount(2);
  await expect(first.locator(".recharts-reference-line")).toHaveCount(2);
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
