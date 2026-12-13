// MVP の流れ（画面の E2E）。AI は呼ばず、決まった返事に差し替える。データは backend/e2e/fixture.sql。
import { expect, test } from "@playwright/test";

test("T-50: ログインして「月別の店舗売上」を送ると、返答文・グラフ・根拠が出て、表に切り替えられる", async ({ page }) => {
  await page.goto("/login");
  await page.getByLabel("メールアドレス").fill(process.env.E2E_EMAIL ?? "");
  await page.getByLabel("パスワード").fill(process.env.E2E_PASSWORD ?? "");
  await page.getByRole("button", { name: "ログイン", exact: true }).click();

  await page.getByLabel("質問を入力").fill("月別の店舗売上を見せて");
  await page.getByRole("button", { name: "送信" }).click();

  await expect(page.getByText("月別・店舗別の売上です。")).toBeVisible();
  const chart = page.getByRole("img", { name: /月別・店舗別の売上の棒グラフ/ });
  await expect(chart).toBeVisible();

  const basis = page.getByRole("group", { name: "根拠" });
  await expect(basis).toContainText("期間: 2026-09-01 〜 2026-11-30");
  await expect(basis).toContainText("指標: 売上");
  await expect(basis).toContainText("切り口: 月・店舗");

  await page.getByRole("button", { name: "表", exact: true }).click();
  const table = page.getByRole("table");
  await expect(table).toBeVisible();
  await expect(chart).toBeHidden();
  await expect(table.getByRole("row", { name: "2026年9月 新宿店 2,600" })).toBeVisible();
  await expect(basis).toBeVisible();
});
