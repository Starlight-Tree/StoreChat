// 左の欄の「ホーム」と、左上の「StoreChat」（C-12・C-18。docs/adr/0093-home-link.md）。
// AI は呼ばず、決まった返事（E2E の偽の AI）を使う。
import { expect, test, type Page } from "@playwright/test";
import { ask, login } from "./helpers";

const REFUSED = "競合店の売上は？";
const refusal = "競合店の売上は、このアプリのデータにありません。推測では答えません。";

const sidebar = (page: Page) => page.locator(".sidebar");
const homeLink = (page: Page) => sidebar(page).getByRole("link", { name: "ホーム", exact: true });
const brand = (page: Page) => sidebar(page).getByRole("link", { name: "StoreChat", exact: true });

/** 最初の画面が出ている（題が見え、会話が無い） */
async function expectHome(page: Page) {
  await expect(page).toHaveURL(/\/$/);
  await expect(page.getByRole("heading", { level: 1, name: /^ほしのきマート/ })).toBeVisible();
  await expect(page.locator(".exchange")).toHaveCount(0);
}

test("T-772: 左の欄の「ホーム」と左上の「StoreChat」で、レポートと在庫の推移から、最初の画面に戻る。選択中の印は、最初の画面だけに付く", async ({ page }) => {
  await login(page);
  await expect(homeLink(page)).toHaveAttribute("aria-current", "page");

  for (const path of ["/reports#sales", "/reports/stock/3/101"]) {
    for (const link of [homeLink(page), brand(page)]) {
      await page.goto(path);
      await expect(homeLink(page)).toBeVisible();
      await expect(homeLink(page)).not.toHaveAttribute("aria-current");
      await link.click();
      await expectHome(page);
      await expect(homeLink(page)).toHaveAttribute("aria-current", "page");
    }
  }
});

test("T-772: 会話のページから「ホーム」と「StoreChat」で最初の画面に戻り、「戻る」で同じ会話に戻れる", async ({ page }) => {
  await login(page);
  await ask(page, REFUSED);
  await expect(page.getByText(refusal)).toBeVisible();
  const url = page.url();
  await expect(homeLink(page)).not.toHaveAttribute("aria-current");

  for (const link of [homeLink(page), brand(page)]) {
    await link.click();
    await expectHome(page);
    await page.goBack();
    await expect(page).toHaveURL(url);
    await expect(page.getByText(refusal)).toBeVisible();
  }
});

test("T-772: 畳んだ帯では、「ホーム」は家のアイコンだけになり、押すと最初の画面に戻る", async ({ page }) => {
  await login(page);
  await page.goto("/reports#sales");
  await page.getByRole("button", { name: "サイドパネルを閉じる" }).click();
  await expect(brand(page)).toBeHidden();
  await expect(homeLink(page).locator("svg")).toBeVisible();
  const box = await homeLink(page).boundingBox();
  expect(box?.width).toBeLessThanOrEqual(40);
  await homeLink(page).click();
  await expectHome(page);
});
