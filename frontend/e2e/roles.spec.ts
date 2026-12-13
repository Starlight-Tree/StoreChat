// 店長の画面（D-11）。manager は、新宿店の店長。データは backend/e2e/fixture.sql。
import { expect, test } from "@playwright/test";
import { ask } from "./helpers";

test("T-105: 店長の画面では、担当の店舗の数字だけが出て、根拠に店舗が出る", async ({ page }) => {
  await page.goto("/login");
  await page.getByLabel("メールアドレス").fill(process.env.E2E_MANAGER_EMAIL ?? "");
  await page.getByLabel("パスワード").fill(process.env.E2E_PASSWORD ?? "");
  await page.getByRole("button", { name: "ログイン", exact: true }).click();
  await expect(page.getByLabel("質問を入力")).toBeVisible();

  await ask(page, "月別の店舗売上を見せて");
  await expect(page.getByRole("group", { name: "根拠" })).toContainText("店舗: 新宿店だけ");

  await page.getByRole("button", { name: "表", exact: true }).click();
  const table = page.getByRole("table");
  await expect(table.locator("tbody tr")).toHaveCount(3);
  await expect(table).not.toContainText("渋谷店");

  // 予測の根拠も、担当の店舗だけだと分かる
  await ask(page, "牛乳の、これから 4 週間の売上の予測を見せて");
  await expect(page.locator(".exchange").nth(1).getByRole("group", { name: "根拠" })).toContainText("店舗: 新宿店だけ");
});
