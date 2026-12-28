// 在庫の「欠品の見込み」タブ（D-19。docs/adr/0052-stock-outlook.md）。E2E の DB には、在庫がない（reports.hurl が行 0 を前提にする）ので、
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

const row = (store: string, shortage: number, stock: number, next: string, runsOut: string) => ({
  store_id: store === "池袋店" ? 3 : 1,
  store_name: store,
  product_id: 101,
  product_name: "牛乳 1L",
  stock,
  next_delivery: next,
  expected_units: 4,
  shortage,
  runs_out_on: runsOut,
});

/** 欠品の見込みの API の返事を差し替える。要求の問い合わせ（?store_id=…）を、requests に残す。 */
async function mockOutlook(page: Page, body: unknown, requests: string[] = []) {
  await page.route("**/api/inventory/outlook**", async (route) => {
    requests.push(new URL(route.request().url()).search);
    await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(body) });
  });
}

const outlookTab = (page: Page) => page.getByRole("tab", { name: "欠品の見込み", exact: true });

async function openOutlook(page: Page) {
  await page.goto("/reports#stock");
  await expect(page.getByRole("heading", { level: 1, name: "月次レポート › 在庫" })).toBeVisible();
  await outlookTab(page).click();
}

test("T-407: 「在庫」に「欠品の見込み」のタブが出て、押すと、在庫の日付・件数と表が出る。月を替えても、中身は変わらない", async ({ page }) => {
  await mockOutlook(page, {
    as_of: "2026-11-30",
    total: 2,
    rows: [row("池袋店", 3, 1, "2026-12-02", "2026-12-01"), row("新宿店", 1, 3, "2026-12-03", "2026-12-02")],
  });
  await login(page);
  await page.goto("/reports#stock");
  await expect(page.getByRole("tab")).toHaveText(["地域別", "店舗別", "欠品の見込み", "発注点", "行事"]);
  await outlookTab(page).click();

  await expect(page.getByText("2026-11-30 の在庫と、その先の予測から。全 2 件")).toBeVisible();
  const table = page.getByRole("table", { name: "欠品の見込み" });
  await expect(table.getByRole("columnheader")).toHaveText(["店舗", "商品", "今の在庫（個）", "次の入庫", "売れる見込み（個）", "足りない数（個）", "切れる日"]);
  await expect(table.getByRole("row", { name: /^池袋店/ }).getByRole("cell")).toHaveText(["池袋店", "牛乳 1L", "1", "12/2", "4.0", "3", "12/1"]);
  await expect(table.getByRole("row", { name: /^新宿店/ }).getByRole("cell")).toHaveText(["新宿店", "牛乳 1L", "3", "12/3", "4.0", "1", "12/2"]);

  // 月は、レポートの月。欠品の見込みは、いつもデータの最後の日の時点なので、替えても同じ
  await page.getByRole("combobox", { name: "月", exact: true }).selectOption("2026-10");
  await expect(page.getByRole("heading", { level: 1, name: "月次レポート › 在庫" })).toBeVisible();
  if ((await outlookTab(page).getAttribute("aria-selected")) !== "true") await outlookTab(page).click();
  await expect(page.getByText("2026-11-30 の在庫と、その先の予測から。全 2 件")).toBeVisible();
  await expect(table.getByRole("row")).toHaveCount(3);
});

test("T-407: 20 件より多いときは、「全 79 件のうち 20 件」の形で出す", async ({ page }) => {
  const rows = Array.from({ length: 20 }, (_, i) => ({ ...row("新宿店", 50 - i, 0, "2026-12-03", "2026-12-01"), product_id: 200 + i, product_name: `品${i}` }));
  await mockOutlook(page, { as_of: "2026-11-30", total: 79, rows });
  await login(page);
  await openOutlook(page);
  await expect(page.getByText("2026-11-30 の在庫と、その先の予測から。全 79 件のうち 20 件")).toBeVisible();
  await expect(page.getByRole("table", { name: "欠品の見込み" }).getByRole("row")).toHaveCount(21);
});

test("T-408: 欠品の見込みが 0 件なら「次の入庫までに切れる見込みの商品は、ありません。」が出る", async ({ page }) => {
  await mockOutlook(page, { as_of: "2026-11-30", total: 0, rows: [] });
  await login(page);
  await openOutlook(page);
  await expect(page.getByText("次の入庫までに切れる見込みの商品は、ありません。")).toBeVisible();
  await expect(page.getByRole("table", { name: "欠品の見込み" })).toHaveCount(0);
});

test("T-408: 在庫か予測がなくて出せないとき（API の 404）は、その理由が出る", async ({ page }) => {
  await login(page);
  await openOutlook(page); // E2E の DB には在庫がないので、本物の API が 404 を返す
  await expect(page.getByText("欠品の見込みを出せません。在庫と予測が、まだそろっていません。")).toBeVisible();
});

test("T-409: 欠品の見込みの要求には、選んでいる店舗の番号が付く（店長は担当の店舗、本部は選んだ店舗。選ばなければ付けない）", async ({ page, browser }) => {
  const empty = { as_of: "2026-11-30", total: 0, rows: [] };

  const hq: string[] = [];
  await mockOutlook(page, empty, hq);
  await login(page);
  await openOutlook(page);
  await expect(page.getByText("次の入庫までに切れる見込みの商品は、ありません。")).toBeVisible();
  expect(hq.at(-1)).toBe("");
  await page.getByRole("combobox", { name: "店舗", exact: true }).selectOption({ label: "渋谷店" });
  await expect(page.getByRole("heading", { level: 1, name: "月次レポート › 在庫" })).toBeVisible();
  if ((await outlookTab(page).getAttribute("aria-selected")) !== "true") await outlookTab(page).click();
  await expect.poll(() => hq.at(-1)).toBe("?store_id=2");

  const context = await browser.newContext();
  const managerPage = await context.newPage();
  const manager: string[] = [];
  await mockOutlook(managerPage, empty, manager);
  await loginAsManager(managerPage);
  await openOutlook(managerPage);
  await expect(managerPage.getByText("次の入庫までに切れる見込みの商品は、ありません。")).toBeVisible();
  expect(manager.at(-1)).toBe("?store_id=1");
  await context.close();
});
