// 会話の履歴（C-12）。AI は呼ばず、決まった返事に差し替える。データは backend/e2e/fixture.sql。
import { expect, test } from "@playwright/test";
import { ask, login } from "./helpers";

const first = "直近 4 週の地域別の売上は？";
const second = "競合店の売上は？";
const refusal = "競合店の売上は、このアプリのデータにありません。推測では答えません。";

test("T-89: 過去の会話を見返せ、新しい会話を始められる", async ({ page }) => {
  await login(page);
  await ask(page, first);
  const exchanges = page.locator(".exchange");
  await expect(page.getByRole("group", { name: "根拠" })).toBeVisible();

  await page.getByRole("button", { name: "新しい会話" }).click();
  await expect(exchanges).toHaveCount(0);
  await expect(page.getByRole("group", { name: "質問の例" })).toBeVisible();
  await ask(page, second);
  await expect(page.getByText(refusal)).toBeVisible();

  // 前の会話を開くと、そのときの質問と答えが出る
  const history = page.getByRole("navigation", { name: "過去の会話" });
  await history.getByRole("button", { name: first }).first().click();
  await expect(exchanges).toHaveCount(1);
  await expect(exchanges.first()).toContainText(first);
  await expect(page.getByRole("group", { name: "根拠" })).toBeVisible();
  await expect(page.getByText(refusal)).toBeHidden();

  // 開いた会話の続きを聞ける
  await ask(page, "どう計算した？");
  await expect(page.getByLabel("計算方法")).toContainText("地域別");

  // 画面を開き直しても、残っている
  await page.reload();
  await history.getByRole("button", { name: first }).first().click();
  await expect(exchanges).toHaveCount(2);
});

test("T-107: 過去の会話を読み込んでいる間は、質問の例を押せない", async ({ page }) => {
  await login(page);
  await ask(page, first);
  await expect(page.getByRole("group", { name: "根拠" })).toBeVisible();
  await page.getByRole("button", { name: "新しい会話" }).click();

  // 会話の読み込みを止めて、その間の画面を見る。押せると、2 つの会話が混ざる
  let release = () => {};
  const held = new Promise<void>((resolve) => (release = resolve));
  await page.route("**/api/conversations/*", async (route) => {
    await held;
    await route.continue();
  });
  await page.getByRole("navigation", { name: "過去の会話" }).getByRole("button", { name: first }).first().click();
  await expect(page.getByRole("group", { name: "質問の例" }).getByRole("button").first()).toBeDisabled();

  release();
  await expect(page.locator(".exchange")).toHaveCount(1);
});

test("T-114: 過去の会話の一覧に、最後に質問した日時が出る", async ({ page }) => {
  await login(page);
  await ask(page, first);
  await expect(page.getByRole("group", { name: "根拠" })).toBeVisible();

  // 同じ題の会話を見分けられるように、題の下に日本時間の「月/日 時:分」を出す
  const history = page.getByRole("navigation", { name: "過去の会話" });
  await expect(history.getByRole("button").first()).toHaveText(new RegExp(`^${first}\\d{1,2}/\\d{1,2} \\d{1,2}:\\d{2}$`));
});
