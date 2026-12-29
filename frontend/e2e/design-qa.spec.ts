// デザイン QA の 2 回目で直した所（6-5）。AI は呼ばず、決まった返事に差し替える。データは backend/e2e/fixture.sql。
import { expect, test } from "@playwright/test";
import { ask, login } from "./helpers";

test("T-135: 入力欄の案内は、最初は「質問してみましょう…」、続けるときは「続けて質問する…」で、答えのあと入力欄に戻る", async ({ page }) => {
  await login(page);
  const input = page.getByLabel("質問を入力");
  await expect(input).toHaveAttribute("placeholder", "質問してみましょう…");

  await ask(page, "月別の店舗売上を見せて");
  await expect(page.locator(".exchange .answer")).toHaveText("月別・店舗別の売上です。");
  await expect(input).toHaveAttribute("placeholder", "続けて質問する…");
  await expect(input).toBeFocused();
});

test("T-136: 断りと聞き返しは、答えと同じ見た目の文で出る", async ({ page }) => {
  await login(page);
  await ask(page, "競合店の売上は？");
  const refusal = page.locator(".exchange").first().locator(".answer");
  await expect(refusal).toHaveText("競合店の売上は、このアプリのデータにありません。推測では答えません。");

  await ask(page, "売上を見せて");
  await expect(page.locator(".exchange").nth(1).locator(".answer")).toBeVisible();
  // 色の枠と、「答えられません」などの札は出さない
  await expect(page.locator(".badge, .refusal")).toHaveCount(0);
});

test("T-137: 畳んだ左の欄は、帯の空いている所を押しても開く", async ({ page }) => {
  await login(page);
  await page.getByRole("button", { name: "サイドパネルを閉じる" }).click();
  await expect(page.locator("html")).toHaveAttribute("data-sidebar", "closed");

  await page.mouse.click(28, 450);
  await expect(page.locator("html")).toHaveAttribute("data-sidebar", "open");
  await expect(page.getByRole("button", { name: "サイドパネルを閉じる" })).toBeVisible();
});

test("T-212: 畳んだ左の欄の上はロゴだけで、ロゴに当てるかキーボードで移ると開くアイコンに替わり、押すと開く", async ({ page }) => {
  await login(page);
  await page.getByRole("button", { name: "サイドパネルを閉じる" }).click();
  await page.mouse.move(700, 400);

  const open = page.getByRole("button", { name: "サイドパネルを開く" });
  const logo = open.locator(".rail-logo");
  const icon = open.locator(":scope > svg");
  await expect(page.locator(".sidebar .brand")).toBeHidden();
  await expect(logo).toBeVisible();
  await expect(icon).toBeHidden();

  await open.hover();
  await expect(icon).toBeVisible();
  await expect(logo).toBeHidden();

  // キーボードで移ったときも、開くアイコンが見える
  await page.mouse.move(700, 400);
  await expect(logo).toBeVisible();
  await page.keyboard.press("Tab");
  await page.keyboard.press("Shift+Tab");
  await expect(open).toBeFocused();
  await expect(icon).toBeVisible();

  await open.click();
  await expect(page.locator("html")).toHaveAttribute("data-sidebar", "open");
  await expect(page.locator(".sidebar .brand")).toBeVisible();
});

test("T-149: 続けるときの入力欄と、狭い画面の会話の幅は 736px。最初の画面の入力欄は、まとめと質問のカードの中にあり、カードの幅は狭い画面で 640px、広い画面では要対応より上に全幅で出る", async ({ page }) => {
  const width = async (selector: string) => Math.round((await page.locator(selector).first().boundingBox())?.width ?? 0);
  // E2E の DB には在庫がない（発注点の API は 404）ので、要対応が出る返事に差し替える
  await page.route("**/api/inventory/reorder-points**", (route) =>
    route.fulfill({ json: { as_of: "2026-11-30", total: 1, out_of_stock: 1, high_risk: 0, medium_risk: 0, low_risk: 0, rows: [], top_risk: [], top_out: [] } }),
  );
  await page.setViewportSize({ width: 1100, height: 800 });
  await login(page);
  expect(await width(".home-card")).toBe(640);
  await expect(page.locator(".home-card form.composer")).toBeVisible();

  // 本文の欄が 880〜1279px のときは、カードが全幅で、要対応はその下（docs/adr/0070-home-grid.md）
  await page.setViewportSize({ width: 1440, height: 900 });
  const [form, aside] = [await page.locator("form.composer").boundingBox(), await page.locator("aside.home-aside").boundingBox()];
  expect(form!.width).toBeGreaterThan(640);
  expect(form!.y + form!.height).toBeLessThanOrEqual(aside!.y);

  await ask(page, "月別の店舗売上を見せて");
  await expect(page.locator(".exchange .answer")).toBeVisible();
  expect(await width("form.composer")).toBe(736);
  // 会話の列は、広い画面では広がる（docs/adr/0086-conversation-page.md。広い画面の幅は T-726）
  await page.setViewportSize({ width: 1100, height: 800 });
  expect(await width(".exchange")).toBe(736);
  expect(await width("form.composer")).toBe(736);
});
