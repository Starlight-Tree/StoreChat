// 左下のアカウントの表示名（A-05。docs/adr/0049-display-name.md）。
// E2E のアカウントのメールアドレスは E2E_EMAIL、表示名は E2E_NAME（scripts/e2e.sh が seed に渡す）。
import { expect, test, type Page } from "@playwright/test";
import { login, loginWithGoogle } from "./helpers";

const NAME = process.env.E2E_NAME ?? "";
const EMAIL = process.env.E2E_EMAIL ?? "";
const INVALID = "1〜50 文字で入力してください。";

/** メールアドレスの @ より前（最初の表示名）。 */
const beforeAt = (email: string) => email.split("@")[0] ?? email;

/** 左下のアカウントのメニューから、表示名を変える小窓を開く（current は、いまの表示名）。 */
async function openDialog(page: Page, current: string) {
  await page.getByRole("button", { name: current, exact: true }).click();
  await page.getByRole("button", { name: "変更" }).click();
  const dialog = page.getByRole("dialog", { name: "表示名を変更" });
  await expect(dialog).toBeVisible();
  return dialog;
}

test("T-385: 左下に表示名が出て、メールアドレスは出ず、メニューの先頭にメールアドレスが出る", async ({ page }) => {
  expect(NAME, "E2E_NAME（E2E のアカウントの表示名）がありません").not.toBe("");
  await login(page);

  const account = page.getByRole("button", { name: NAME, exact: true });
  await expect(account).toBeVisible();
  await expect(page.locator(".sidebar")).not.toContainText(EMAIL);

  await account.click();
  await expect(page.getByText(EMAIL, { exact: true })).toBeVisible();
});

test("T-386: Google で入った人が名前を変えると、左下がすぐ替わり、開き直しても、ログインし直しても、そのまま", async ({
  page,
  context,
}) => {
  const email = await loginWithGoogle(page);
  const first = beforeAt(email);
  // 最初の名前は、メールアドレスの @ より前
  await expect(page.getByRole("button", { name: first, exact: true })).toBeVisible();

  const dialog = await openDialog(page, first);
  await dialog.getByLabel("表示名").fill("山田 太郎");
  await dialog.getByRole("button", { name: "保存" }).click();
  await expect(page.getByRole("button", { name: "山田 太郎", exact: true })).toBeVisible();

  await page.reload();
  await expect(page.getByRole("button", { name: "山田 太郎", exact: true })).toBeVisible();

  // ログインし直しても、名前は @ より前に戻らない
  await context.clearCookies();
  await loginWithGoogle(page, email);
  await expect(page.getByRole("button", { name: "山田 太郎", exact: true })).toBeVisible();
});

test("T-387: 空の名前は保存できず、小窓に理由が出る", async ({ page }) => {
  const email = await loginWithGoogle(page);
  const first = beforeAt(email);

  const dialog = await openDialog(page, first);
  await dialog.getByLabel("表示名").fill("   ");
  await dialog.getByRole("button", { name: "保存" }).click();

  await expect(dialog.getByText(INVALID)).toBeVisible();
  await expect(dialog).toBeVisible();
  // 小窓が開いている間は、後ろの画面は読み上げの対象から外れる。閉じてから、名前が変わっていないことを確かめる
  await dialog.getByRole("button", { name: "キャンセル" }).click();
  await expect(page.getByRole("button", { name: first, exact: true })).toBeVisible();
});

test("T-388: メール・パスワードのアカウントでは、メニューに「変更」が出ない", async ({ page }) => {
  expect(NAME, "E2E_NAME（E2E のアカウントの表示名）がありません").not.toBe("");
  await login(page);

  await page.getByRole("button", { name: NAME, exact: true }).click();
  await expect(page.getByRole("button", { name: "ログアウト" })).toBeVisible();
  await expect(page.getByRole("button", { name: "変更" })).toHaveCount(0);
});
