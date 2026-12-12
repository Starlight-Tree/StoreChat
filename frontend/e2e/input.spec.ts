// 質問の入力欄（C-01）とキーボードでの操作（N-12）。AI は呼ばず、決まった返事に差し替える。データは backend/e2e/fixture.sql。
import { expect, test } from "@playwright/test";
import { login } from "./helpers";

const answer = "月別・店舗別の売上です。";

test("T-111: 最初の Tab で「質問の入力へ移動」に止まり、押すと入力欄に移る", async ({ page }) => {
  await login(page);
  const input = page.getByLabel("質問を入力");
  await expect(input).toBeEnabled();

  await page.keyboard.press("Tab");
  const skip = page.getByRole("link", { name: "質問の入力へ移動" });
  await expect(skip).toBeFocused();
  await expect(skip).toBeVisible();
  await page.keyboard.press("Enter");
  await expect(input).toBeFocused();
});

test("T-112: Enter で送り、Shift+Enter で改行し、変換中の Enter では送らない", async ({ page }) => {
  await login(page);
  const input = page.getByLabel("質問を入力");

  await input.fill("月別の店舗売上を");
  await input.press("Shift+Enter");
  await input.pressSequentially("見せて");
  await expect(input).toHaveValue("月別の店舗売上を\n見せて");

  // 日本語の変換を確定する Enter（isComposing）では、送らない
  await input.fill("月別の店舗売上を見せて");
  await input.dispatchEvent("keydown", { key: "Enter", isComposing: true });
  await expect(page.locator(".exchange")).toHaveCount(0);

  await input.press("Enter");
  await expect(page.getByText(answer)).toBeVisible();
  await expect(input).toHaveValue("");
});

test("T-113: 残りが 50 文字になると、残りの文字数が出る", async ({ page }) => {
  await login(page);
  const input = page.getByLabel("質問を入力");

  await input.fill("あ".repeat(449));
  await expect(page.getByText(/^あと \d+ 文字$/)).toHaveCount(0);
  await input.fill("あ".repeat(450));
  await expect(page.getByText("あと 50 文字")).toBeVisible();
  // 読み上げでも、入力欄の説明として伝わる
  await expect(input).toHaveAccessibleDescription("あと 50 文字");
});
