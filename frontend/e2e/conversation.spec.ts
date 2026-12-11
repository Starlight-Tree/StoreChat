// 会話の画面。AI は呼ばず、決まった返事に差し替える。データは backend/e2e/fixture.sql。
import { expect, test } from "@playwright/test";
import { ask, login } from "./helpers";

const answer = "月別・店舗別の売上です。";
const refusal = "競合店の売上は、このアプリのデータにありません。推測では答えません。";

test("T-83: 続けて質問すると、前の答えの下に、次の答えが出る", async ({ page }) => {
  await login(page);
  await ask(page, "月別の店舗売上を見せて");
  await expect(page.getByText(answer)).toBeVisible();
  await ask(page, "競合店の売上は？");
  await expect(page.getByText(refusal)).toBeVisible();

  const exchanges = page.locator(".exchange");
  await expect(exchanges).toHaveCount(2);
  await expect(exchanges.nth(0)).toContainText(answer);
  await expect(exchanges.nth(1)).toContainText(refusal);
});

test("T-84: 答えを待つ間は待ちの表示が出て、失敗すると送り直せる", async ({ page }) => {
  await login(page);
  const message = "いまは答えられません。少し待って、もう一度送ってください。";
  // 1 回目だけ、止めてから失敗させる。送り直しは、そのまま API に届く
  let release = () => {};
  const held = new Promise<void>((resolve) => (release = resolve));
  await page.route(
    "**/api/chat",
    async (route) => {
      await held;
      await route.fulfill({ status: 502, json: { code: "ai_unavailable", message } });
    },
    { times: 1 },
  );

  await ask(page, "月別の店舗売上を見せて");
  await expect(page.getByRole("status")).toHaveText("答えを作っています…");
  release();
  await expect(page.getByText(message)).toBeVisible();

  await page.getByRole("button", { name: "もう一度送る" }).click();
  await expect(page.getByText(answer)).toBeVisible();
  await expect(page.locator(".exchange")).toHaveCount(1);
});

test("T-85: 空の画面に、質問の例が出る", async ({ page }) => {
  await login(page);
  const examples = page.getByRole("group", { name: "質問の例" });
  await expect(examples.getByRole("button")).toHaveCount(5);

  // 例を押すと、そのまま質問になる
  await examples.getByRole("button", { name: "月別の店舗売上を見せて" }).click();
  await expect(page.getByText(answer)).toBeVisible();
  await expect(examples).toBeHidden();
});

test("T-86: 「どう計算した？」で、集計の条件・データの範囲・更新日が出る", async ({ page }) => {
  await login(page);
  await ask(page, "月別の店舗売上を見せて");
  await expect(page.getByText(answer)).toBeVisible();
  await ask(page, "どう計算した？");

  const calculation = page.getByLabel("計算方法");
  for (const text of [
    "月別・店舗別",
    "2026-09-01 〜 2026-11-30",
    "使ったデータの範囲",
    "2026-08-31 〜 2026-11-30",
    "データの更新日",
    "2026-12-01",
  ]) {
    await expect(calculation).toContainText(text);
  }
});
