// ガイドモード（C-15。docs/adr/0019-guide-mode.md）。AI は呼ばない。
// データは backend/e2e/fixture.sql（最終日 2026-11-30。11 月の売上は 新宿店 900・渋谷店 1,800。カテゴリは飲料だけ、予測は牛乳 1L だけ）。
import { expect, test, type Page } from "@playwright/test";
import { expectNoViolations, login } from "./helpers";

const panel = (page: Page) => page.getByRole("region", { name: "ガイドで調べる" });

async function openGuide(page: Page) {
  const toggle = page.getByRole("button", { name: "ガイドで調べる" });
  // 選択肢を読み終えるまでは、押せない
  await expect(toggle).toBeEnabled();
  await toggle.click();
  await expect(panel(page)).toBeVisible();
}

test("T-129: 空の画面から「ガイドで調べる」を選ぶと、知りたいことの選択肢が出る", async ({ page }) => {
  await login(page);
  await openGuide(page);
  await expect(panel(page).getByText("知りたいことを選んでください")).toBeVisible();
  await expect(panel(page).locator(".guide-options button")).toHaveCount(8);
  // ガイドを開いている間は、質問の例を隠す
  await expect(page.getByRole("group", { name: "質問の例" })).toBeHidden();
});

test("T-130: 選ぶたびに次の質問が出て、最後に、結果が会話に出る", async ({ page }) => {
  await login(page);
  await openGuide(page);
  const guide = panel(page);
  await guide.getByRole("button", { name: "売上", exact: true }).click();
  await expect(guide.getByText("どう分けて見ますか？（2 つまで）")).toBeVisible();
  await guide.getByRole("button", { name: "店舗別" }).click();
  await guide.getByRole("button", { name: "次へ" }).click();
  await expect(guide.getByText("いつの数字ですか？")).toBeVisible();
  await guide.getByRole("button", { name: "今月", exact: true }).click();
  await expect(guide.getByText("ほかの月と比べますか？")).toBeVisible();
  await guide.getByRole("button", { name: "比べない" }).click();

  const exchange = page.locator(".exchange").first();
  await expect(exchange.locator(".question")).toHaveText("売上を、店舗別に見る（今月）");
  await expect(exchange.locator(".answer")).toHaveText("店舗別の売上です。");
  await expect(exchange.getByRole("group", { name: "根拠" })).toContainText("2026-11-01");
  await exchange.getByRole("button", { name: "表", exact: true }).click();
  await expect(exchange.getByRole("table").locator("tbody tr")).toHaveCount(2);
  // 答えが出たら、ガイドは閉じる
  await expect(panel(page)).toBeHidden();
});

test("T-131: 決めた内容の帯が出て、「戻る」で前の質問へ、「やり直す」で最初へ戻れる", async ({ page }) => {
  await login(page);
  await openGuide(page);
  const guide = panel(page);
  await guide.getByRole("button", { name: "売れ筋・死に筋" }).click();
  await guide.getByRole("button", { name: "今月", exact: true }).click();
  await expect(guide.getByText("何件ずつ見ますか？")).toBeVisible();
  await expect(guide.locator(".guide-tag")).toHaveText(["売れ筋・死に筋", "今月"]);

  await guide.getByRole("button", { name: "戻る" }).click();
  await expect(guide.getByText("いつの数字ですか？")).toBeVisible();
  await expect(guide.locator(".guide-tag")).toHaveText(["売れ筋・死に筋"]);

  // 帯の項目を押すと、そこから選び直せる
  await guide.getByRole("button", { name: "売れ筋・死に筋（選び直す）" }).click();
  await expect(guide.getByText("知りたいことを選んでください")).toBeVisible();

  await guide.getByRole("button", { name: "売上", exact: true }).click();
  await guide.getByRole("button", { name: "やり直す" }).click();
  await expect(guide.getByText("知りたいことを選んでください")).toBeVisible();
  await expect(guide.locator(".guide-tag")).toHaveCount(0);

  await page.keyboard.press("Escape");
  await expect(panel(page)).toBeHidden();
});

test("T-132: 店長の画面では、店舗の選択肢とリピート率の選択肢が出ない", async ({ page }) => {
  await page.goto("/login");
  await page.getByLabel("メールアドレス").fill(process.env.E2E_MANAGER_EMAIL ?? "");
  await page.getByLabel("パスワード").fill(process.env.E2E_PASSWORD ?? "");
  await page.getByRole("button", { name: "ログイン" }).click();
  await expect(page.getByLabel("質問を入力")).toBeVisible();

  await openGuide(page);
  const guide = panel(page);
  await expect(guide.locator(".guide-options button")).toHaveCount(7);
  await expect(guide.getByRole("button", { name: "リピート率" })).toHaveCount(0);

  // 予測は、店舗を聞かずに、担当の店舗になる
  await guide.getByRole("button", { name: "販売数の予測" }).click();
  await guide.getByRole("button", { name: "飲料" }).click();
  await guide.getByRole("button", { name: "牛乳 1L" }).click();
  await expect(guide.getByText("何日先まで見ますか？")).toBeVisible();
  await guide.getByRole("button", { name: "7 日先まで" }).click();

  const exchange = page.locator(".exchange").first();
  await expect(exchange.locator(".question")).toHaveText("新宿店の牛乳 1L の販売数の予測を見る（7 日先まで）");
  await expect(exchange.locator(".answer")).toHaveText("新宿店の牛乳 1L の、7 日先までの販売数の予測です。");
});

test("T-133: ガイドで出した結果が、会話の履歴に残り、開き直せる", async ({ page }) => {
  await login(page);
  await openGuide(page);
  const guide = panel(page);
  await guide.getByRole("button", { name: "欠品が多い商品" }).click();
  await guide.getByRole("button", { name: "先月", exact: true }).click();
  const question = "欠品が多い商品を見る（先月）";
  await expect(page.locator(".exchange .question")).toHaveText(question);
  await expect(page.locator(".exchange .answer")).toBeVisible();

  await page.reload();
  await page.locator(".history-item", { hasText: question }).first().click();
  await expect(page.locator(".exchange .question")).toHaveText(question);
  await expect(page.locator(".exchange .answer")).toBeVisible();
});

for (const scheme of ["light", "dark"] as const) {
  const name = scheme === "light" ? "ライト" : "ダーク";

  test.describe(name, () => {
    test.use({ colorScheme: scheme });

    test(`T-134: ガイドの画面は、キーボードだけで最後まで操作でき、自動検査の違反がない（${name}）`, async ({ page }) => {
      await login(page);
      const toggle = page.getByRole("button", { name: "ガイドで調べる" });
      await expect(toggle).toBeEnabled();
      await toggle.focus();
      await page.keyboard.press("Enter");
      await expect(panel(page)).toBeVisible();
      // 開くと、最初の選択肢にフォーカスが移る
      await expect(page.locator(":focus")).toHaveText("売上");
      await expectNoViolations(page, "ガイドを開いたとき");

      await page.keyboard.press("Enter");
      await expect(page.locator(":focus")).toHaveText("月別");
      await page.keyboard.press("Space");
      await expect(panel(page).getByRole("button", { name: "月別" })).toHaveAttribute("aria-pressed", "true");
      await expectNoViolations(page, "切り口を選んでいるとき");

      // 「次へ」まで Tab で進む
      for (let i = 0; i < 10; i++) {
        if ((await page.locator(":focus").textContent()) === "次へ") break;
        await page.keyboard.press("Tab");
      }
      await expect(page.locator(":focus")).toHaveText("次へ");
      await page.keyboard.press("Enter");
      await expect(page.locator(":focus")).toHaveText("今月");
      // 月の切り口があるので、比べる質問は出ずに、答えになる
      await page.keyboard.press("Enter");
      await expect(page.locator(".exchange .question")).toHaveText("売上を、月別に見る（今月）");
      await expect(page.locator(".exchange .answer")).toHaveText("月別の売上です。");
    });
  });
}
