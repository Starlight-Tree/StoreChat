// ログインとログアウトの画面。データは backend/e2e/fixture.sql。
import { expect, test } from "@playwright/test";
import { ask, login } from "./helpers";

test("T-80: パスワードが違うと、ログイン画面に、違うことが出る", async ({ page }) => {
  await page.goto("/login");
  await page.getByLabel("メールアドレス").fill(process.env.E2E_EMAIL ?? "");
  await page.getByLabel("パスワード").fill("wrong-password");
  await page.getByRole("button", { name: "ログイン", exact: true }).click();

  await expect(page.getByText("メールアドレスかパスワードが違います。")).toBeVisible();
  await expect(page).toHaveURL(/\/login$/);
});

test("T-81: ログアウトすると、ログイン画面に戻る", async ({ page }) => {
  await login(page);
  // ログアウトは、左下のアカウントのメニューの中にある（ボタンの名前は、表示名）
  await page.getByRole("button", { name: process.env.E2E_NAME ?? "" }).click();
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

// T-184: ログイン画面に「Google でログイン」ボタンと、メール・パスワードの入力欄が出る（docs/adr/0029-identity-platform-login.md）
test("T-184: Google のボタンと、メール・パスワードの入力欄が出る", async ({ page }) => {
  await page.goto("/login");
  await expect(page.getByLabel("メールアドレス")).toBeVisible();
  await expect(page.getByLabel("パスワード")).toBeVisible();
  await expect(page.getByRole("button", { name: "Google でログイン" })).toBeVisible();
});

// T-201: 手元（Auth エミュレーター）で「Google でログイン」を押すと、小窓を出さずに、Google で入った人としてログインできる
test("T-201: 手元では、Google のボタンを押すと、小窓を出さずにログインできる", async ({ page }) => {
  let popups = 0;
  page.on("popup", () => {
    popups += 1;
  });
  await page.goto("/login");
  await page.getByRole("button", { name: "Google でログイン" }).click();

  await expect(page.getByLabel("質問を入力")).toBeVisible();
  // Google で入った人の扱いになる（共用のテストアカウントの文は出ない。T-195）
  await expect(page.locator(".dock .note")).toHaveText("データはすべて架空のサンプルです。");
  expect(popups).toBe(0);
});

// T-185: 登録のないメールアドレスとパスワードでログインすると、ログイン画面にエラーが出る
test("T-185: 登録のないメールアドレスとパスワードは、エラーが出る", async ({ page, request }) => {
  const email = `not-allowed-${Date.now()}@example.com`;
  const password = "not-allowed-password";
  // users テーブルには入れず、Identity Platform（エミュレーター）にだけ、ログインできるアカウントを作る
  await request.post(`http://${process.env.FIREBASE_AUTH_EMULATOR_HOST}/identitytoolkit.googleapis.com/v1/accounts:signUp?key=any`, {
    data: { email, password, returnSecureToken: true },
  });

  await page.goto("/login");
  await page.getByLabel("メールアドレス").fill(email);
  await page.getByLabel("パスワード").fill(password);
  await page.getByRole("button", { name: "ログイン", exact: true }).click();

  await expect(page.getByText("このアカウントでは、ログインできません。")).toBeVisible();
  await expect(page).toHaveURL(/\/login$/);
});

test("T-538: 通信が切れていてログアウトできないときは、できなかったことが出る", async ({ page }) => {
  await login(page);
  await page.route("**/api/logout", (route) => route.abort());
  await page.getByRole("button", { name: process.env.E2E_NAME ?? "" }).click();
  await page.getByRole("button", { name: "ログアウト" }).click();
  await expect(page.getByRole("alert").filter({ hasText: "ログアウトできませんでした" })).toBeVisible();
  await expect(page).toHaveURL(/\/$/);
});
