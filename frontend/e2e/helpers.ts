import { expect, type Page } from "@playwright/test";

export async function login(page: Page) {
  await page.goto("/login");
  await page.getByLabel("メールアドレス").fill(process.env.E2E_EMAIL ?? "");
  await page.getByLabel("パスワード").fill(process.env.E2E_PASSWORD ?? "");
  await page.getByRole("button", { name: "ログイン" }).click();
  await expect(page.getByLabel("質問を入力")).toBeVisible();
}

export async function ask(page: Page, question: string) {
  await page.getByLabel("質問を入力").fill(question);
  await page.getByRole("button", { name: "送信" }).click();
}
