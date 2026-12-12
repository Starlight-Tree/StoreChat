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

test("T-149: 会話と、続けるときの入力欄の幅は 736px、空の画面の入力欄の幅は 640px（MixSim と同じ）", async ({ page }) => {
  const width = async (selector: string) => Math.round((await page.locator(selector).first().boundingBox())?.width ?? 0);
  await login(page);
  expect(await width("form.composer")).toBe(640);

  await ask(page, "月別の店舗売上を見せて");
  await expect(page.locator(".exchange .answer")).toBeVisible();
  expect(await width(".exchange")).toBe(736);
  expect(await width("form.composer")).toBe(736);
});
