// レポートと在庫の推移のページの、上の帯（C-12・C-18。docs/adr/0093-home-link.md）。
// E2E の DB には在庫がないので、在庫の推移は、出せないとき（API の 404）と、差し替えた返事で確かめる。
import { expect, test, type Page } from "@playwright/test";
import { ask, login } from "./helpers";

const bar = (page: Page) => page.locator("[data-page-bar]");
const home = (page: Page) => bar(page).getByRole("link", { name: "ホーム", exact: true });

/** 最初の画面に戻り、そこには帯が無い */
async function expectHome(page: Page) {
  await expect(page).toHaveURL(/\/$/);
  await expect(page.getByRole("heading", { level: 1, name: /^ほしのきマート/ })).toBeVisible();
  await expect(bar(page)).toHaveCount(0);
}

test("T-775: レポートの 4 ページの帯に、「ホーム」と、月・店舗・Excel が出る。「ホーム」で最初の画面に戻る", async ({ page }) => {
  await login(page);
  await expect(bar(page)).toHaveCount(0);
  for (const view of ["sales", "products", "stock", "members"]) {
    await page.goto(`/reports#${view}`);
    await expect(home(page)).toBeVisible();
    await expect(bar(page).getByRole("combobox", { name: "月", exact: true })).toBeVisible();
    await expect(bar(page).getByRole("combobox", { name: "店舗", exact: true })).toBeVisible();
    await expect(bar(page).getByRole("button", { name: "Excel で保存" })).toBeVisible();
    // 会話のページの帯に出す、全店舗の数字は出さない
    await expect(page.getByRole("list", { name: "ホームの数字" })).toHaveCount(0);
    await home(page).click();
    await expectHome(page);
  }
});

test("T-775: 帯は、レポート・在庫の推移・会話のページとも低く、「ホーム」と選ぶ欄に枠を付けない", async ({ page }) => {
  await login(page);
  const height = async (selector: string) => (await page.locator(selector).boundingBox())?.height ?? Number.NaN;
  for (const path of ["/reports#sales", "/reports/stock/1/101"]) {
    await page.goto(path);
    await expect(home(page)).toHaveCSS("border-top-width", "0px");
    expect(await height("[data-page-bar]")).toBeLessThanOrEqual(40);
  }
  await page.goto("/reports#sales");
  for (const name of ["月", "店舗"]) {
    await expect(bar(page).getByRole("combobox", { name, exact: true })).toHaveCSS("border-top-color", "rgba(0, 0, 0, 0)");
  }
  expect(await height("[data-page-bar]")).toBeLessThanOrEqual(40);

  // 会話のページの帯。右上のガイドのボタンも、帯の中に収まる
  await page.goto("/");
  await ask(page, "競合店の売上は？");
  await expect(page.locator(".home-strip").getByRole("button", { name: "ホーム", exact: true })).toHaveCSS("border-top-width", "0px");
  await expect(page.getByRole("list", { name: "ホームの数字" })).toBeVisible();
  const strip = await height(".home-strip");
  expect(strip).toBeLessThanOrEqual(40);
  const guide = await page.getByRole("button", { name: "ガイド", exact: true }).boundingBox();
  expect((guide?.y ?? Number.NaN) + (guide?.height ?? Number.NaN)).toBeLessThanOrEqual(strip);
});

test("T-775: 下へ送っても、帯は画面の上に残る", async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 500 });
  await login(page);
  await page.goto("/reports#sales");
  await expect(home(page)).toBeVisible();
  await page.mouse.move(700, 300);
  await page.mouse.wheel(0, 400);
  await expect.poll(() => page.evaluate(() => window.scrollY)).toBeGreaterThan(100);
  expect((await bar(page).boundingBox())?.y).toBe(0);
  await home(page).click();
  await expectHome(page);
});

test("T-775: 在庫の推移のページの帯に、「ホーム」と「在庫 › 発注点」が出る。読めないときも出る", async ({ page }) => {
  await login(page);
  await page.goto("/reports/stock/1/101"); // E2E の DB には在庫がない（404）
  await expect(page.getByRole("heading", { level: 1, name: "在庫の推移", exact: true })).toBeVisible();
  await expect(page.getByRole("navigation", { name: "現在地" })).toHaveCount(1);
  await expect(bar(page).getByRole("navigation", { name: "現在地" })).toHaveText("在庫›発注点");
  await home(page).click();
  await expectHome(page);
});

test("T-775: 下へ送ってから、キーボードで上のリンクに移っても、帯の下に隠れない", async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 500 });
  await login(page);
  await page.goto("/reports#sales");
  const link = page.getByRole("link", { name: "くわしく質問する" });
  await expect(link).toBeVisible();
  // リンクが、ちょうど帯の下に来る所まで送る（画面の中にあるので、指定が無いと、ブラウザは送り直さない）
  const top = (await link.boundingBox())?.y ?? 0;
  await page.evaluate((y) => window.scrollTo(0, y), top - 15);
  expect((await link.boundingBox())?.y).toBeLessThan(51);
  await link.focus();
  await expect.poll(async () => (await link.boundingBox())?.y ?? 0).toBeGreaterThanOrEqual((await bar(page).boundingBox())?.height ?? Number.NaN);
});
