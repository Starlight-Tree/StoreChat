// 集計のページ（D-16。docs/adr/0042-warehouse-batch.md）。AI は呼ばない。データは backend/e2e/aggregates.sql（fixture.sql の次に入れる）。
// 2026-11: 新宿店 売上 900・客数 9、渋谷店 売上 1,800・客数 12。前の年の同じ月は、新宿店 600・渋谷店 1,500。
import { expect, test, type Page } from "@playwright/test";
import { readFileSync } from "node:fs";
import { expectNoViolations, login } from "./helpers";

async function loginAsManager(page: Page) {
  await page.goto("/login");
  await page.getByLabel("メールアドレス").fill(process.env.E2E_MANAGER_EMAIL ?? "");
  await page.getByLabel("パスワード").fill(process.env.E2E_PASSWORD ?? "");
  await page.getByRole("button", { name: "ログイン", exact: true }).click();
  await expect(page.getByLabel("質問を入力")).toBeVisible();
}

const kpi = (page: Page, name: string) => page.locator(`[data-kpi="${name}"]`);

async function openReports(page: Page) {
  await page.getByRole("link", { name: "集計" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "月次の集計" })).toBeVisible();
}

test("T-282: 左の欄の「集計」から集計のページが開き、売上のタブに指標・グラフ・店舗別の表が出る", async ({ page }) => {
  await login(page);
  await openReports(page);
  await expect(page).toHaveURL(/\/reports$/);
  await expect(page.getByRole("link", { name: "集計" })).toHaveAttribute("aria-current", "page");
  await expect(page.getByText("2026 年 11 月・全店舗（2 店舗）")).toBeVisible();

  await expect(kpi(page, "sales")).toContainText("2,700");
  await expect(kpi(page, "sales")).toContainText("前年比 +28.6%");
  await expect(kpi(page, "customers")).toContainText("21");
  await expect(kpi(page, "customers")).toContainText("前年比 +31.3%");
  // 客単価は 2,700 ÷ 21。足してから割った値（店舗の客単価 100 と 150 の平均 125 ではない）
  await expect(kpi(page, "spend")).toContainText("129");
  await expect(kpi(page, "spend")).toContainText("前年比 -2.0%");
  await expect(kpi(page, "units")).toContainText("14");

  const stores = page.getByRole("table", { name: "店舗別の売上" });
  await expect(stores.getByRole("row", { name: /^新宿店/ }).getByRole("cell")).toHaveText(["新宿店", "900", "+50.0%", "9", "100", "33.3%"]);
  await expect(stores.getByRole("row", { name: /^渋谷店/ }).getByRole("cell")).toHaveText(["渋谷店", "1,800", "+20.0%", "12", "150", "66.7%"]);
  await expect(stores.getByRole("row", { name: /^合計/ }).getByRole("cell")).toHaveText(["合計", "2,700", "+28.6%", "21", "129", "100.0%"]);

  // グラフ。棒に「ラベル 金額円」を持たせてある
  const trend = page.getByRole("img", { name: "月別の売上の棒グラフ" });
  await expect(trend.locator('[data-bar="11月 2,700円"]')).toHaveCount(1);
  await expect(trend.locator('[data-bar="10月 2,600円"]')).toHaveCount(1);
  const hours = page.getByRole("img", { name: "時間帯別の売上の棒グラフ" });
  await expect(hours.locator('[data-bar="8時 900円"]')).toHaveCount(1);
  await expect(hours.locator('[data-bar="9時 1,800円"]')).toHaveCount(1);

  // 商品のタブ
  await page.getByRole("tab", { name: "商品" }).click();
  await expect(kpi(page, "class-a")).toContainText("1 商品");
  await expect(kpi(page, "class-a")).toContainText("売上の 55.6%");
  await expect(kpi(page, "class-b")).toContainText("0 商品");
  await expect(kpi(page, "class-c")).toContainText("売上の 44.4%");
  await expect(kpi(page, "products")).toContainText("2 商品");
  await expect(kpi(page, "products")).toContainText("1 カテゴリ");
  const abc = page.getByRole("table", { name: "商品の ABC 分析" });
  await expect(abc.getByRole("row", { name: /牛乳 1L/ }).getByRole("cell")).toHaveText(["1", "牛乳 1L", "飲料", "1,500", "8", "55.6%", "A"]);
  await expect(abc.getByRole("row", { name: /緑茶 500ml/ }).getByRole("cell")).toHaveText(["2", "緑茶 500ml", "飲料", "1,200", "6", "100.0%", "C"]);
  await expect(page.getByRole("group", { name: "カテゴリ別の売上" })).toContainText("飲料");
  await expect(page.getByRole("group", { name: "カテゴリ別の売上" })).toContainText("2,700 円");
  const stockouts = page.getByRole("table", { name: "欠品が多い商品" });
  await expect(stockouts.getByRole("row", { name: /牛乳 1L/ }).getByRole("cell")).toHaveText(["牛乳 1L", "飲料", "2"]);
  await expect(stockouts.getByRole("row", { name: /緑茶 500ml/ }).getByRole("cell")).toHaveText(["緑茶 500ml", "飲料", "1"]);

  // 在庫のタブ
  await page.getByRole("tab", { name: "在庫" }).click();
  await expect(kpi(page, "stock")).toContainText("11");
  await expect(kpi(page, "received")).toContainText("14");
  await expect(kpi(page, "stockout")).toContainText("37.50%");
  await expect(kpi(page, "turnover")).toContainText("0.4");
  const stock = page.getByRole("table", { name: "店舗別の在庫" });
  await expect(stock.getByRole("row", { name: /^新宿店/ }).getByRole("cell")).toHaveText(["新宿店", "5", "10", "5", "25.00%", "0.3"]);
  await expect(stock.getByRole("row", { name: /^渋谷店/ }).getByRole("cell")).toHaveText(["渋谷店", "6", "4", "9", "50.00%", "0.5"]);

  // 会員の来店のタブ
  await page.getByRole("tab", { name: "会員の来店" }).click();
  await expect(kpi(page, "visits")).toContainText("10");
  await expect(kpi(page, "members")).toContainText("5");
  await expect(kpi(page, "repeat")).toContainText("60.0%");
  await expect(kpi(page, "per-visit")).toContainText("105");
  const members = page.getByRole("table", { name: "店舗別の会員の来店" });
  await expect(members.getByRole("row", { name: /^新宿店/ }).getByRole("cell")).toHaveText(["新宿店", "6", "3", "66.7%", "75", "50.0%"]);
  await expect(members.getByRole("row", { name: /^渋谷店/ }).getByRole("cell")).toHaveText(["渋谷店", "4", "2", "50.0%", "150", "33.3%"]);

  // 左の欄の「新しい会話」で、質問の画面へ戻れる
  await page.getByRole("button", { name: "新しい会話" }).click();
  await expect(page).toHaveURL(/\/$/);
  await expect(page.getByLabel("質問を入力")).toBeVisible();
});

test("T-283: 月と店舗を切り替えると、数が変わる", async ({ page }) => {
  await login(page);
  await openReports(page);
  await expect(kpi(page, "sales")).toContainText("2,700");

  await page.getByRole("combobox", { name: "月", exact: true }).selectOption({ label: "2026 年 10 月" });
  await expect(page.getByText("2026 年 10 月・全店舗（2 店舗）")).toBeVisible();
  await expect(kpi(page, "sales")).toContainText("2,600");
  // 前の年の同じ月（2025-10）の行はない
  await expect(kpi(page, "sales")).not.toContainText("前年比 +");
  // 商品と時間帯は、10 月の集計がないので、空のまま
  await page.getByRole("tab", { name: "商品" }).click();
  await expect(kpi(page, "products")).toContainText("0 商品");

  await page.getByRole("combobox", { name: "月", exact: true }).selectOption({ label: "2026 年 11 月" });
  await page.getByRole("tab", { name: "売上" }).click();
  await page.getByRole("combobox", { name: "店舗", exact: true }).selectOption({ label: "渋谷店" });
  await expect(page.getByText("2026 年 11 月・渋谷店")).toBeVisible();
  await expect(kpi(page, "sales")).toContainText("1,800");
  await expect(kpi(page, "sales")).toContainText("前年比 +20.0%");
  const stores = page.getByRole("table", { name: "店舗別の売上" });
  await expect(stores.getByRole("row", { name: /^渋谷店/ })).toBeVisible();
  await expect(stores).not.toContainText("新宿店");
  await expect(stores).not.toContainText("合計");
  // 商品も、渋谷店の売上（牛乳 900・緑茶 900）
  await page.getByRole("tab", { name: "商品" }).click();
  const abc = page.getByRole("table", { name: "商品の ABC 分析" });
  await expect(abc.getByRole("row", { name: /牛乳 1L/ }).getByRole("cell")).toHaveText(["1", "牛乳 1L", "飲料", "900", "5", "50.0%", "A"]);
});

test("T-284: 「Excel で保存」を押すと、xlsx のファイルが保存される", async ({ page }) => {
  await login(page);
  await openReports(page);
  const [download] = await Promise.all([page.waitForEvent("download"), page.getByRole("button", { name: "Excel で保存" }).click()]);
  expect(download.suggestedFilename()).toBe("storechat-monthly-2026-11-all.xlsx");
  const path = await download.path();
  // xlsx は zip の形（先頭が PK）
  expect(readFileSync(path).subarray(0, 2).toString()).toBe("PK");

  // 選んだ店舗と月が、ファイルに反映される
  await page.getByRole("combobox", { name: "月", exact: true }).selectOption({ label: "2026 年 10 月" });
  await page.getByRole("combobox", { name: "店舗", exact: true }).selectOption({ label: "新宿店" });
  const [another] = await Promise.all([page.waitForEvent("download"), page.getByRole("button", { name: "Excel で保存" }).click()]);
  expect(another.suggestedFilename()).toBe("storechat-monthly-2026-10-1.xlsx");
});

test("T-285: 店長には、担当の店舗だけが出る", async ({ page }) => {
  await loginAsManager(page);
  await openReports(page);
  await expect(page.getByText("2026 年 11 月・新宿店")).toBeVisible();
  // 店舗を選ぶ欄はない
  await expect(page.getByRole("combobox", { name: "店舗", exact: true })).toHaveCount(0);
  await expect(kpi(page, "sales")).toContainText("900");
  await expect(kpi(page, "sales")).toContainText("前年比 +50.0%");
  const stores = page.getByRole("table", { name: "店舗別の売上" });
  await expect(stores.getByRole("row", { name: /^新宿店/ }).getByRole("cell")).toHaveText(["新宿店", "900", "+50.0%", "9", "100", "100.0%"]);
  await expect(stores).not.toContainText("渋谷店");
  await expect(stores).not.toContainText("合計");

  const [download] = await Promise.all([page.waitForEvent("download"), page.getByRole("button", { name: "Excel で保存" }).click()]);
  expect(download.suggestedFilename()).toBe("storechat-monthly-2026-11-1.xlsx");
});

for (const scheme of ["light", "dark"] as const) {
  test(`T-286: 集計のページは、${scheme === "light" ? "ライト" : "ダーク"}で自動検査（axe）の違反がない`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await login(page);
    await openReports(page);
    await expect(kpi(page, "sales")).toContainText("2,700");
    await expectNoViolations(page, `${scheme}・売上`);
    for (const tab of ["商品", "在庫", "会員の来店"]) {
      await page.getByRole("tab", { name: tab }).click();
      await expectNoViolations(page, `${scheme}・${tab}`);
    }
  });
}

test("T-286: 左の欄を畳むと、「集計」はアイコンだけになり、押せる", async ({ page }) => {
  await login(page);
  await openReports(page);
  await page.getByRole("button", { name: "サイドパネルを閉じる" }).click();
  const link = page.getByRole("link", { name: "集計" });
  await expect(link).toBeVisible();
  const box = await link.boundingBox();
  expect(box?.width ?? 999).toBeLessThanOrEqual(40);
  await expect(link).toHaveAttribute("aria-current", "page");
  // 質問の画面からも、同じ場所に「集計」がある
  await page.getByRole("button", { name: "新しい会話" }).click();
  await expect(page.getByLabel("質問を入力")).toBeVisible();
  await expect(page.getByRole("link", { name: "集計" })).toBeVisible();
  await page.getByRole("link", { name: "集計" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "月次の集計" })).toBeVisible();
});
