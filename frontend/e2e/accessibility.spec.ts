// 使いやすさ（N-12）。axe の自動検査（WCAG 2.2 の A・AA）と、キーボードだけの操作。
// AI は呼ばず、決まった返事に差し替える。データは backend/e2e/fixture.sql。
import { expect, test } from "@playwright/test";
import { ask, expectNoViolations, login } from "./helpers";

const answer = "月別・店舗別の売上です。";

for (const scheme of ["light", "dark"] as const) {
  const name = scheme === "light" ? "ライト" : "ダーク";

  test.describe(name, () => {
    test.use({ colorScheme: scheme });

    test(`T-116: ログインの画面は、自動検査の違反がない（${name}）`, async ({ page }) => {
      await page.goto("/login");
      await expectNoViolations(page, "開いたとき");

      await page.getByLabel("メールアドレス").fill(process.env.E2E_EMAIL ?? "");
      await page.getByLabel("パスワード").fill("wrong-password");
      await page.getByRole("button", { name: "ログイン", exact: true }).click();
      await expect(page.getByRole("alert")).toBeVisible();
      await expectNoViolations(page, "ログインに失敗したとき");
    });

    test(`T-117: 質問の画面は、どの状態でも、自動検査の違反がない（${name}）`, async ({ page }) => {
      await login(page);
      await expect(page.getByRole("group", { name: "質問の例" })).toBeVisible();
      await expectNoViolations(page, "空の画面");

      await page.getByRole("button", { name: process.env.E2E_EMAIL ?? "" }).click();
      await expect(page.getByRole("button", { name: "ログアウト" })).toBeVisible();
      await expectNoViolations(page, "アカウントのメニュー");
      await page.keyboard.press("Escape");

      await ask(page, "月別の店舗売上を見せて");
      await expect(page.getByRole("img", { name: /棒グラフ/ })).toBeVisible();
      await expectNoViolations(page, "答え（グラフ）");

      await page.getByRole("button", { name: "表", exact: true }).click();
      await expect(page.getByRole("table")).toBeVisible();
      await page.getByRole("region", { name: "会話" }).evaluate((el) => el.scrollTo(0, el.scrollHeight)); // 途中の位置では、次の質問の候補が入力欄の帯に一部隠れる
      await expectNoViolations(page, "答え（表）");

      await ask(page, "どう計算した？");
      await expect(page.getByLabel("計算方法")).toBeVisible();
      await ask(page, "競合店の売上は？");
      await expect(page.getByText("競合店の売上は、このアプリのデータにありません。推測では答えません。")).toBeVisible();
      await ask(page, "売上を見せて");
      await expect(page.locator(".exchange").last().locator(".answer")).toBeVisible();
      await expectNoViolations(page, "計算方法・断り・聞き返し");

      // 失敗の表示は、返事を差し替えて出す
      const message = "いまは答えられません。少し待って、もう一度送ってください。";
      await page.route("**/api/chat", (route) => route.fulfill({ status: 502, json: { code: "ai_unavailable", message } }), { times: 1 });
      await ask(page, "月別の店舗売上を見せて");
      await expect(page.getByRole("button", { name: "もう一度送る" })).toBeVisible();
      await expectNoViolations(page, "失敗");

      await page.getByRole("button", { name: "サイドパネルを閉じる" }).click();
      await expectNoViolations(page, "左の欄を畳んだとき");
    });
  });
}

test("T-118: キーボードだけで、ログインから答えを読むまで操作できる", async ({ page }) => {
  await page.goto("/login");
  // 画面の準備が終わるまで待つ（マウスは使わない）
  await expect(page.getByRole("button", { name: "ログイン", exact: true })).toBeEnabled();

  await page.keyboard.press("Tab");
  await expect(page.getByLabel("メールアドレス")).toBeFocused();
  await page.keyboard.type(process.env.E2E_EMAIL ?? "");
  await page.keyboard.press("Tab");
  await expect(page.getByLabel("パスワード")).toBeFocused();
  await page.keyboard.type(process.env.E2E_PASSWORD ?? "");
  await page.keyboard.press("Enter");

  const input = page.getByLabel("質問を入力");
  await expect(input).toBeEnabled();
  await page.keyboard.press("Tab");
  await expect(page.getByRole("link", { name: "質問の入力へ移動" })).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(input).toBeFocused();

  await page.keyboard.type("月別の店舗売上を見せて");
  await page.keyboard.press("Enter");
  await expect(page.getByText(answer)).toBeVisible();

  // 答えの表も、キーボードで開ける（入力欄から戻る向きに、表のボタンまで）
  const table = page.getByRole("button", { name: "表", exact: true });
  for (let i = 0; i < 20 && !(await table.evaluate((button) => button === document.activeElement)); i++) {
    await page.keyboard.press("Shift+Tab");
  }
  await expect(table).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(page.getByRole("table")).toBeVisible();
  await expect(page.getByRole("row", { name: "2026年9月 新宿店 2,600" })).toBeVisible();
});
