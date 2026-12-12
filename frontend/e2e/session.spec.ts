// ログインとログアウトの画面。データは backend/e2e/fixture.sql。
import { expect, test } from "@playwright/test";
import { ask, login } from "./helpers";

test("T-80: パスワードが違うと、ログイン画面に、違うことが出る", async ({ page }) => {
  await page.goto("/login");
  await page.getByLabel("メールアドレス").fill(process.env.E2E_EMAIL ?? "");
  await page.getByLabel("パスワード").fill("wrong-password");
  await page.getByRole("button", { name: "ログイン" }).click();

  await expect(page.getByText("メールアドレスかパスワードが違います。")).toBeVisible();
  await expect(page).toHaveURL(/\/login$/);
});

test("T-81: ログアウトすると、ログイン画面に戻る", async ({ page }) => {
  await login(page);
  // ログアウトは、左下のアカウントのメニューの中にある（ボタンの名前は、メールアドレス）
  await page.getByRole("button", { name: process.env.E2E_EMAIL ?? "" }).click();
  await page.getByRole("button", { name: "ログアウト" }).click();
  await expect(page).toHaveURL(/\/login$/);

  // 質問の画面は、もう開けない
  await page.goto("/");
  await expect(page).toHaveURL(/\/login$/);
});

test("T-82: トークンの期限が切れると、ログイン画面に戻る", async ({ page, context }) => {
  await login(page);
  // 本物の期限は待てないので、API が受け付けないトークンに差し替える（期限の判定は T-12）
  const cookies = await context.cookies();
  await context.addCookies(cookies.map((cookie) => ({ ...cookie, value: "expired-token" })));
  await ask(page, "月別の店舗売上を見せて");

  await expect(page).toHaveURL(/\/login$/);
});
