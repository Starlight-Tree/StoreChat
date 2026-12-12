// テーマの切り替え（C-14）。左下のアカウントのメニューで選ぶ。
import { expect, test } from "@playwright/test";
import { login } from "./helpers";

test("T-115: メニューでテーマを切り替えられ、再読み込みしても残る", async ({ page }) => {
  await login(page);
  const root = page.locator("html");
  // 既定は OS の設定に合わせる（印を付けない）
  await expect(root).not.toHaveAttribute("data-theme");

  await page.getByRole("button", { name: process.env.E2E_EMAIL ?? "" }).click();
  await page.getByRole("button", { name: "ダーク" }).click();
  await expect(root).toHaveAttribute("data-theme", "dark");
  await expect(page.locator("body")).toHaveCSS("background-color", "rgb(21, 23, 27)");

  await page.reload();
  await expect(root).toHaveAttribute("data-theme", "dark");

  await page.getByRole("button", { name: process.env.E2E_EMAIL ?? "" }).click();
  await page.getByRole("button", { name: "システム" }).click();
  await expect(root).not.toHaveAttribute("data-theme");
});
