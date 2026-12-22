// 利用状況（D-18。docs/adr/0051-role-pages.md）。本部だけのページ。manager は、新宿店の店長（backend/e2e/fixture.sql）。
import { expect, test, type Page } from "@playwright/test";
import { expectNoViolations, login } from "./helpers";

const NAME = process.env.E2E_NAME ?? "";
const MANAGER_EMAIL = process.env.E2E_MANAGER_EMAIL ?? "";
const DENIED = "このページは、本部だけが見られます。";

async function loginAsManager(page: Page) {
  await page.goto("/login");
  await page.getByLabel("メールアドレス").fill(MANAGER_EMAIL);
  await page.getByLabel("パスワード").fill(process.env.E2E_PASSWORD ?? "");
  await page.getByRole("button", { name: "ログイン", exact: true }).click();
  await expect(page.getByLabel("質問を入力")).toBeVisible();
}

const usageLink = (page: Page) => page.getByRole("link", { name: "利用状況" });

test("T-395: 本部の画面では、アカウントのメニューに「利用状況」が出て、開くと、今日の数と直近 30 日の表が出る", async ({ page }) => {
  expect(NAME, "E2E_NAME（E2E のアカウントの表示名）がありません").not.toBe("");
  await login(page);
  await page.getByRole("button", { name: NAME, exact: true }).click();
  await usageLink(page).click();

  await expect(page.getByRole("heading", { name: "利用状況", level: 1 })).toBeVisible();
  const today = page.getByRole("region", { name: "今日" });
  await expect(today).toContainText("AI の費用");
  await expect(today).toContainText("ガイドの答え");
  await expect(today).toContainText("上限");
  const table = page.getByRole("table", { name: "直近 30 日の利用" });
  await expect(table.locator("tbody tr")).toHaveCount(30);
  await expect(table.getByRole("columnheader")).toHaveText([
    "日付",
    "使った人",
    "答えた",
    "聞き返し・案内",
    "断った",
    "失敗",
    "ガイドの答え",
    "AI の費用",
  ]);
  // 人ごとの値は出さない
  await expect(page.locator("main")).not.toContainText("@");
});

test("T-396: 店長の画面では、メニューに「利用状況」が出ない。/usage を直接開くと「このページは、本部だけが見られます。」が出る", async ({ page }) => {
  await loginAsManager(page);
  await page.getByRole("button", { name: MANAGER_EMAIL.split("@")[0] ?? "", exact: true }).click();
  await expect(page.getByText(MANAGER_EMAIL, { exact: true })).toBeVisible();
  await expect(usageLink(page)).toHaveCount(0);

  await page.goto("/usage");
  await expect(page.getByText(DENIED)).toBeVisible();
  await expect(page.getByRole("table")).toHaveCount(0);
});

for (const scheme of ["light", "dark"] as const) {
  test(`T-397: 利用状況のページは、${scheme === "light" ? "ライト" : "ダーク"}で自動検査（axe）の違反がない`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await login(page);
    await page.goto("/usage");
    await expect(page.getByRole("heading", { name: "利用状況", level: 1 })).toBeVisible();
    await expectNoViolations(page, `${scheme}・利用状況`);
  });
}
