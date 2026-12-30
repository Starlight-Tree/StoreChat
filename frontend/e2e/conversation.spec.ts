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
  await expect(page.getByRole("status")).toHaveText("回答を作っています…");
  release();
  await expect(page.getByText(message)).toBeVisible();

  await page.getByRole("button", { name: "もう一度送る" }).click();
  await expect(page.getByText(answer)).toBeVisible();
  await expect(page.locator(".exchange")).toHaveCount(1);
});

test("T-85: 最初の画面のまとめに、質問の列が出て、押すと、そのまま質問になる", async ({ page }) => {
  await login(page);
  const examples = page.getByRole("region", { name: "まとめ 11 月" }).getByRole("group", { name: "質問の例" });
  await expect(examples.getByRole("button")).toHaveCount(8);

  await examples.getByRole("button", { name: "月別の推移は？" }).click();
  await expect(page.getByText("月別の売上です。")).toBeVisible();
  await expect(examples).toBeHidden();
});

test("T-202: 質問の列は横 1 行に並び、続きがある側の端をぼかして、横に送れる", async ({ page }) => {
  await login(page);
  const examples = page.getByRole("group", { name: "質問の例" });
  const buttons = examples.getByRole("button");
  await expect(buttons).toHaveCount(8);
  const rows = await buttons.evaluateAll((all) => new Set(all.map((button) => button.getBoundingClientRect().top)).size);
  expect(rows).toBe(1);

  // 最初は右の端だけ、右の端まで送ると左の端だけをぼかす（本番の build は、to left を 270deg に書き換える）
  await expect(examples).toHaveCSS("mask-image", /^linear-gradient\((to left|270deg)/);
  await examples.hover();
  await page.mouse.wheel(3000, 0);
  await expect(buttons.last()).toBeInViewport({ ratio: 0.99 });
  await expect(examples).toHaveCSS("mask-image", /^linear-gradient\((to right|90deg)/);
  await expect(examples).not.toHaveCSS("mask-image", /calc/);
});

test("T-203: 質問の列にキーボードで移ると、全部が見える位置へ送られる", async ({ page }) => {
  await login(page);
  const buttons = page.getByRole("group", { name: "質問の例" }).getByRole("button");
  await expect(buttons).toHaveCount(8);
  await expect(buttons.first()).toBeEnabled();

  // 列は入力欄の前にあるので、入力欄から逆にたどる
  await page.getByLabel("質問を入力").focus();
  for (let i = 7; i >= 0; i--) {
    await page.keyboard.press("Shift+Tab");
    await expect(buttons.nth(i)).toBeFocused();
    await expect(buttons.nth(i)).toBeInViewport({ ratio: 0.99 });
  }
});

test("T-204: 丸いボタンにカーソルを当てても、枠の色は変わらない", async ({ page }) => {
  await login(page);
  const example = page.getByRole("group", { name: "質問の例" }).getByRole("button").first();
  await expect(example).toBeEnabled();
  // 枠は灰色、文字は青（青い面積を減らす。質問のボタンだとは、文字の色で分かる）
  const token = (name: string) =>
    page.evaluate((name) => {
      const probe = document.body.appendChild(document.createElement("i"));
      probe.style.color = `var(${name})`;
      const color = getComputedStyle(probe).color;
      probe.remove();
      return color;
    }, name);
  await expect(example).toHaveCSS("border-top-color", await token("--border"));
  await expect(example).toHaveCSS("color", await token("--primary"));
  const color = await example.evaluate((button) => getComputedStyle(button).borderTopColor);

  await example.hover();
  await expect(example).toHaveCSS("border-top-color", color);
});

test("T-86:「どう計算した？」で、集計の条件・データの範囲・更新日が出る", async ({ page }) => {
  await login(page);
  await ask(page, "月別の店舗売上を見せて");
  await expect(page.getByText(answer)).toBeVisible();
  await ask(page, "どう計算した？");

  const calculation = page.getByLabel("計算方法");
  for (const text of [
    "月別・店舗別",
    "2026-09-01 〜 2026-11-30",
    "データがある期間",
    "2026-08-31 〜 2026-11-30",
    "データの更新日",
    "2026-12-01",
  ]) {
    await expect(calculation).toContainText(text);
  }
});
