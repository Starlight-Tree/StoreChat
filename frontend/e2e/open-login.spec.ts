// だれでも Google で入れる（6-5。docs/adr/0030-open-google-login.md）。AI は呼ばず、決まった返事に差し替える。データは backend/e2e/fixture.sql。
import { expect, test } from "@playwright/test";
import { ask, loginWithGoogle } from "./helpers";

// T-194: プライバシーポリシーのページは、ログインなしで開け、ログイン画面のリンクから行ける
test("T-194: プライバシーポリシーは、ログインなしで開け、ログイン画面のリンクから行ける", async ({ page }) => {
  await page.goto("/login");
  await page.getByRole("link", { name: "プライバシーポリシー" }).click();
  await expect(page).toHaveURL(/\/privacy$/);
  await expect(page.getByRole("heading", { level: 1, name: /プライバシーポリシー/ })).toBeVisible();

  // 書く項目（受け取る情報・使いみち・保存先・AI に送る文・保存する期間と削除・問い合わせ先）
  for (const topic of [/受け取る情報/, /使いみち/, /保存先/, /AI/, /保存する期間と削除/, /問い合わせ先/]) {
    await expect(page.getByRole("heading", { level: 2, name: topic }).first()).toBeVisible();
  }
  // AI に送らない操作は、画面のボタンと同じ名前で書く
  await expect(page.getByText("「選んで質問する」のボタンの操作だけなら、送りません。")).toBeVisible();

  // ログインしていない（Cookie のない）ブラウザーで直接開いても、ログイン画面へ飛ばされない
  await page.context().clearCookies();
  await page.goto("/privacy");
  await expect(page).toHaveURL(/\/privacy$/);
  await expect(page.getByRole("heading", { level: 1, name: /プライバシーポリシー/ })).toBeVisible();
});

// T-195: Google で入った人には、入力欄の下に「データはすべて架空のサンプルです。」だけが出る（共用の文は出ない）
test("T-195: Google で入った人には、共用の文が出ず、架空のサンプルの文だけが出る", async ({ page }) => {
  const NOTE = "データはすべて架空のサンプルです。";
  const note = page.locator(".dock .note");

  await loginWithGoogle(page);
  await expect(note).toHaveText(NOTE);

  // 質問を続けるときも、同じ
  await ask(page, "月別の店舗売上を見せて");
  await expect(page.locator(".exchange .answer")).toBeVisible();
  await expect(note).toHaveText(NOTE);
  await expect(page.getByText("アカウントは共用なので")).toHaveCount(0);
});
