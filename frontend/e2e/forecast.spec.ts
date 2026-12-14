// 予測の画面。AI は呼ばず、決まった返事に差し替える。データは backend/e2e/fixture.sql。
import { expect, test } from "@playwright/test";
import { ask, login } from "./helpers";

const question = "牛乳の、これから 4 週間の売上の予測を見せて";

test("T-78: 予測の質問で、実績と予測を並べたグラフと、根拠の表が出る", async ({ page }) => {
  await login(page);
  await ask(page, question);

  const chart = page.getByRole("img", { name: "実績と予測の折れ線グラフ" });
  await expect(chart).toBeVisible();
  await expect(chart.locator(".actual path.recharts-line-curve")).toHaveCount(1);
  await expect(chart.locator(".predicted path.recharts-line-curve")).toHaveCount(1);
  const basis = page.getByRole("group", { name: "根拠" });
  await expect(basis).toContainText("商品: 牛乳 1L");
  await expect(basis).toContainText("店舗: 全店舗の合計");
  await expect(basis).toContainText("実績: 2026-11-30 まで");

  await page.getByRole("button", { name: "表", exact: true }).click();
  const table = page.getByRole("table");
  // 実績 28 日と、予測 28 日
  await expect(table.locator("tbody tr")).toHaveCount(56);
  await expect(table.getByRole("row", { name: "2026-11-30 実績 12" })).toBeVisible();
  await expect(table.getByRole("row", { name: "2026-12-01 予測 6.0" })).toBeVisible();
});

test("T-79: 予測と一緒に、当たり具合が出る", async ({ page }) => {
  await login(page);
  await ask(page, question);

  const accuracy = page.getByRole("group", { name: "予測の当たり具合" });
  await expect(accuracy).toContainText("この予測の誤差: 0.80");
  await expect(accuracy).toContainText("7 日前の値を使う場合: 1.00");
  await expect(accuracy).toContainText("2026-11-03 〜 2026-11-30");
});
