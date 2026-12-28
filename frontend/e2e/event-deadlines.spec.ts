// 行事の発注の期限（D-23。docs/adr/0079-event-order-deadline.md）。E2E の DB には在庫がない（API は 404）ので、
// 中身は API の返事を差し替えて確かめる（期限と足りない見込みの計算は go test。出せないときは、本物の API の 404）。
import { expect, test, type Page } from "@playwright/test";
import { expectNoViolations, login } from "./helpers";

async function loginAsManager(page: Page) {
  await page.goto("/login");
  await page.getByLabel("メールアドレス").fill(process.env.E2E_MANAGER_EMAIL ?? "");
  await page.getByLabel("パスワード").fill(process.env.E2E_PASSWORD ?? "");
  await page.getByRole("button", { name: "ログイン", exact: true }).click();
  await expect(page.getByLabel("質問を入力")).toBeVisible();
}

const STORES = { 新宿店: 1, 渋谷店: 2, 池袋店: 3 } as const;
const PUMPKIN = { event_name: "冬至", event_date: "2026-12-22", product_id: 204, product_name: "冬至かぼちゃ" };
const CAKE = { event_name: "クリスマス", event_date: "2026-12-24", product_id: 205, product_name: "クリスマスケーキ" };

const row = (event: typeof PUMPKIN, store: keyof typeof STORES, orderBy: string, daysLeft: number, delivery: string, needed: number, stock = 0, onOrder = 0) => ({
  ...event,
  store_id: STORES[store],
  store_name: store,
  order_by: orderBy,
  days_left: daysLeft,
  // 最後の日が期限の日なら、もう過ぎている（API と同じ）
  overdue: daysLeft <= 0,
  delivery,
  needed,
  stock,
  on_order: onOrder,
  shortfall: Math.ceil(needed - stock - onOrder),
});

// API の順（期限の早い順）。冬至は 2 店舗で期限が違い、クリスマスは 1 店舗だけ
const EVENTS = {
  as_of: "2026-11-30",
  rows: [
    row(PUMPKIN, "新宿店", "2026-12-14", 14, "2026-12-21", 1211.6),
    row(PUMPKIN, "渋谷店", "2026-12-15", 15, "2026-12-22", 109.2),
    row(CAKE, "池袋店", "2026-12-16", 16, "2026-12-23", 84.8, 5, 20),
  ],
};
const NO_EVENTS = { as_of: "2026-11-30", rows: [] };

const reorderRow = (productId: number, product: string) => ({
  store_id: 1,
  store_name: "新宿店",
  product_id: productId,
  product_name: product,
  stock: 0,
  reorder_point: 9.5,
  shortfall: 10,
  next_delivery: "2026-12-03",
  next_orderable_delivery: "2026-12-03",
  on_order: 0,
  arrivals_daily: [] as number[],
  stockout_expected: true,
  lost_sales: 1000,
  stockout_risk: 1,
  risk_tier: "out",
  risk_from: null,
});
const REORDER = {
  as_of: "2026-11-30", total: 3, out_of_stock: 3, high_risk: 0, medium_risk: 0, low_risk: 0,
  rows: [reorderRow(101, "牛乳 1L"), reorderRow(102, "緑茶 500ml"), reorderRow(103, "食パン 6 枚切り")],
};
const NO_REORDER = { as_of: "2026-11-30", total: 0, out_of_stock: 0, high_risk: 0, medium_risk: 0, low_risk: 0, rows: [] };

/** 行事の発注の期限の API の返事を差し替える。要求の問い合わせ（?store_id=…）を、requests に残す。 */
async function mockEvents(page: Page, body: unknown, requests: string[] = []) {
  await page.route("**/api/inventory/event-deadlines**", async (route) => {
    requests.push(new URL(route.request().url()).search);
    await route.fulfill({ json: body });
  });
}
const mockReorder = (page: Page, body: unknown) => page.route("**/api/inventory/reorder-points**", (route) => route.fulfill({ json: body }));

const alerts = (page: Page) => page.getByRole("region", { name: "要対応" });
const heading = (page: Page) => alerts(page).getByRole("heading", { name: "行事の発注の期限" });
const eventRows = (page: Page) => alerts(page).getByRole("list", { name: "行事の発注の期限" }).getByRole("listitem");
const eventTab = (page: Page) => page.getByRole("tab", { name: "行事", exact: true });
const table = (page: Page) => page.getByRole("table", { name: "行事の発注の期限" });

async function openEvents(page: Page) {
  await page.goto("/reports#stock-event");
  await expect(page.getByRole("heading", { level: 1, name: "月次レポート › 在庫" })).toBeVisible();
  await expect(eventTab(page)).toHaveAttribute("aria-selected", "true");
}

test("T-646: 要対応に、行事 × 商品ごとの 1 行で、店舗の数・期限の幅・あと何日かが出る。押すと、レポートの「在庫」の「行事」のタブが開く", async ({ page }) => {
  await mockReorder(page, REORDER);
  await mockEvents(page, EVENTS);
  await login(page);

  await expect(heading(page)).toBeVisible();
  await expect(eventRows(page)).toHaveText([
    /^冬至かぼちゃ\s*冬至 12\/22・2 店舗\s*期限 12\/14〜12\/15\s*あと 14 日$/,
    // 1 店舗だけなら、店舗の名前と、その 1 日
    /^クリスマスケーキ\s*クリスマス 12\/24・池袋店\s*期限 12\/16\s*あと 16 日$/,
  ]);

  await eventRows(page).first().getByRole("link").click();
  await expect(page).toHaveURL(/\/reports#stock-event$/);
  await expect(eventTab(page)).toHaveAttribute("aria-selected", "true");
  await expect(table(page)).toBeVisible();
});

test("T-647: 期限を過ぎても足りない店舗は「期限を過ぎた」と出る。要対応では、一部の店舗だけならその数を出す", async ({ page }) => {
  await mockReorder(page, REORDER);
  await mockEvents(page, {
    as_of: "2026-12-14",
    rows: [
      row(PUMPKIN, "新宿店", "2026-12-14", 0, "2026-12-21", 211.6),
      row(PUMPKIN, "渋谷店", "2026-12-15", 1, "2026-12-22", 109.2),
      row(CAKE, "池袋店", "2026-12-13", -1, "2026-12-20", 84.8),
    ],
  });
  await login(page);
  await expect(eventRows(page)).toHaveText([/期限 12\/14〜12\/15\s*1 店舗が期限を過ぎた$/, /期限 12\/13\s*期限を過ぎた$/]);

  await openEvents(page);
  await expect(table(page).getByRole("row", { name: /^新宿店/ })).toContainText(/12\/14\s*期限を過ぎた/);
  await expect(table(page).getByRole("row", { name: /^渋谷店/ })).toContainText(/12\/15\s*あと 1 日/);
});

test("T-648: 発注点以下が 0 件のときも、読めないときも、行事があれば要対応が出る。行事がないときと読めないときは、行事の見出しを出さない", async ({ page }) => {
  await mockEvents(page, EVENTS);
  await login(page); // 発注点は、E2E の DB に在庫がないので、本物の API が 404 を返す
  await expect(eventRows(page)).toHaveCount(2);
  await expect(alerts(page)).toContainText("11/30 の在庫から");
  await expect(alerts(page).getByRole("link", { name: /^発注点の一覧を開く/ })).toHaveCount(0);

  await mockReorder(page, NO_REORDER);
  await page.goto("/");
  await expect(eventRows(page)).toHaveCount(2);
  await expect(alerts(page).getByRole("link", { name: /^発注点の一覧を開く/ })).toHaveCount(0);

  await mockReorder(page, REORDER);
  await mockEvents(page, NO_EVENTS);
  await page.goto("/");
  await expect(alerts(page).getByRole("listitem")).toHaveCount(3);
  await expect(heading(page)).toHaveCount(0);

  await page.unroute("**/api/inventory/event-deadlines**");
  const response = page.waitForResponse((r) => r.url().includes("/api/inventory/event-deadlines") && r.status() === 404);
  await page.goto("/");
  await response;
  await expect(alerts(page).getByRole("listitem")).toHaveCount(3);
  await expect(heading(page)).toHaveCount(0);
  await expect(page.getByText("行事の発注の期限を出せません")).toHaveCount(0);
});

test("T-649: 「在庫」に「行事」のタブが出て、行事 × 商品ごとに、足りない見込みの店舗が API の順で出る", async ({ page }) => {
  await mockEvents(page, EVENTS);
  await login(page);
  await page.goto("/reports#stock");
  await expect(page.getByRole("tab")).toHaveText(["地域別", "店舗別", "欠品の見込み", "発注点", "行事"]);
  await eventTab(page).click();
  await expect(page).toHaveURL(/\/reports#stock-event$/);

  await expect(page.getByText("2026-11-30 の在庫と、28 日先までの予測から。行事に足りない見込みの店舗を、発注の期限の早い順に")).toBeVisible();
  await expect(table(page).getByRole("columnheader")).toHaveText(["店舗", "発注の期限", "間に合う入庫", "要る数（個）", "今の在庫（個）", "発注済み（個）", "足りない見込み（個）"]);
  await expect(table(page).getByRole("rowheader")).toHaveText([/^冬至かぼちゃ\s*冬至 12\/22・2 店舗$/, /^クリスマスケーキ\s*クリスマス 12\/24$/]);
  // 見出しの行を含めた並び: 列の名前・冬至・新宿店・渋谷店・クリスマス・池袋店
  const cells = (n: number) => table(page).getByRole("row").nth(n).getByRole("cell");
  await expect(cells(2)).toHaveText(["新宿店", /^12\/14\s*あと 14 日$/, "12/21", "1,211.6", "0", "0", "1,212"]);
  await expect(cells(3)).toHaveText(["渋谷店", /^12\/15\s*あと 15 日$/, "12/22", "109.2", "0", "0", "110"]);
  await expect(cells(5)).toHaveText(["池袋店", /^12\/16\s*あと 16 日$/, "12/23", "84.8", "5", "20", "60"]);
  await expect(table(page).getByRole("row")).toHaveCount(6);
});

test("T-649: 足りない見込みがなければ、そのことが出る。在庫か予測がなくて出せないとき（API の 404）は、その理由が出る", async ({ page }) => {
  await mockEvents(page, NO_EVENTS);
  await login(page);
  await openEvents(page);
  await expect(page.getByText("28 日先までの行事で、足りない見込みの商品は、ありません。")).toBeVisible();
  await expect(table(page)).toHaveCount(0);

  await page.unroute("**/api/inventory/event-deadlines**");
  await page.reload();
  await expect(page.getByText("行事の発注の期限を出せません。在庫と予測が、まだそろっていません。")).toBeVisible();
});

test("T-650: 行事の期限の要求には、レポートで選んでいる店舗の番号が付く。最初の画面では付けない（店長には、API が担当の店舗だけを返す）", async ({ page, browser }) => {
  const hq: string[] = [];
  await mockEvents(page, EVENTS, hq);
  await login(page);
  await expect(heading(page)).toBeVisible();
  expect(hq.every((query) => query === "")).toBe(true);
  await openEvents(page);
  await expect(table(page)).toBeVisible();
  expect(hq.at(-1)).toBe("");
  await page.getByRole("combobox", { name: "店舗", exact: true }).selectOption({ label: "渋谷店" });
  await expect.poll(() => hq.at(-1)).toBe("?store_id=2");

  const context = await browser.newContext();
  const managerPage = await context.newPage();
  const manager: string[] = [];
  await mockEvents(managerPage, EVENTS, manager);
  await loginAsManager(managerPage);
  await expect(heading(managerPage)).toBeVisible();
  expect(manager.every((query) => query === "")).toBe(true);
  await openEvents(managerPage);
  await expect.poll(() => manager.at(-1)).toBe("?store_id=1");
  await context.close();
});

test("T-651: 要対応が長いときは、推移のグラフが同じ高さまで伸び、グラフのカードの下が空かない", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await mockReorder(page, REORDER);
  await mockEvents(page, EVENTS);
  await login(page);
  await expect(eventRows(page)).toHaveCount(2);

  const card = page.getByRole("region", { name: "売上の推移" });
  const bottom = async (locator: ReturnType<Page["locator"]>) => locator.evaluate((e) => e.getBoundingClientRect().bottom);
  expect(Math.abs((await bottom(card)) - (await bottom(page.locator(".home-aside"))))).toBeLessThan(2);
  // カードの内側の余白（20px）と、押しやすくするための高さの分だけ
  await expect.poll(async () => (await bottom(card)) - (await bottom(card.getByRole("link", { name: "レポートで見る" })))).toBeLessThan(40);
});

for (const scheme of ["light", "dark"] as const) {
  test(`T-652: 行事の期限が出ている最初の画面と「行事」のタブは、${scheme === "light" ? "ライト" : "ダーク"}で自動検査（axe）の違反がない`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await mockReorder(page, REORDER);
    // 期限を過ぎた赤の文字も調べる
    await mockEvents(page, { ...EVENTS, rows: [row(PUMPKIN, "新宿店", "2026-11-30", 0, "2026-12-07", 10), ...EVENTS.rows.slice(1)] });
    await login(page);
    await expect(heading(page)).toBeVisible();
    await expectNoViolations(page, `${scheme}・最初の画面`);
    await openEvents(page);
    await expect(table(page)).toBeVisible();
    await expectNoViolations(page, `${scheme}・行事のタブ`);
  });
}
