// 質問の入力欄（C-01）とキーボードでの操作（N-12）。
// 質問は API に送らない（デモ用のユーザーの、1 日の質問の上限を使わないため）。
import { expect, test } from "@playwright/test";
import { login } from "./helpers";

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
  // 送られたことは、質問が会話に出ることで確かめる。返事は、ここで決める
  const message = "いまは答えられません。少し待って、もう一度送ってください。";
  await page.route("**/api/chat", (route) => route.fulfill({ status: 502, json: { code: "ai_unavailable", message } }));

  await input.fill("月別の店舗売上を");
  await input.press("Shift+Enter");
  await input.pressSequentially("見せて");
  await expect(input).toHaveValue("月別の店舗売上を\n見せて");

  // 日本語の変換を確定する Enter（isComposing）では、送らない
  await input.fill("月別の店舗売上を見せて");
  await input.dispatchEvent("keydown", { key: "Enter", isComposing: true });
  await expect(page.locator(".exchange")).toHaveCount(0);

  await input.press("Enter");
  await expect(page.locator(".exchange .question")).toHaveText("月別の店舗売上を見せて");
  await expect(page.getByText(message)).toBeVisible();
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

test("T-225: Safari の、日本語の変換を確定する Enter（keyCode 229）では送らない", async ({ page }) => {
  await login(page);
  const input = page.getByLabel("質問を入力");
  await input.fill("月別の店舗売上を見せて");
  // Safari は、確定の Enter を、変換が終わったあとに届ける（isComposing は false で、keyCode が 229）
  await input.dispatchEvent("keydown", { key: "Enter", keyCode: 229 });
  await expect(page.locator(".exchange")).toHaveCount(0);
  await expect(input).toHaveValue("月別の店舗売上を見せて");
});
