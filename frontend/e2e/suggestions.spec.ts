// 次の質問の候補（C-16。docs/adr/0020-next-suggestions.md）。候補を押すと、AI は呼ばず、ガイドの条件で答える。
// 候補の文は、AI（偽の返事）が知らない文なので、答えが出れば、ガイドの経路を通っている。
// データは backend/e2e/fixture.sql（最終日 2026-11-30）。
import { expect, test, type Page } from "@playwright/test";
import { ask, login } from "./helpers";

const suggestions = (page: Page) => page.getByRole("group", { name: "次の質問の候補" });

async function loginAsManager(page: Page) {
  await page.goto("/login");
  await page.getByLabel("メールアドレス").fill(process.env.E2E_MANAGER_EMAIL ?? "");
  await page.getByLabel("パスワード").fill(process.env.E2E_PASSWORD ?? "");
  await page.getByRole("button", { name: "ログイン", exact: true }).click();
  await expect(page.getByLabel("質問を入力")).toBeVisible();
}

test("T-138: 売上の答えの下に候補が出て、押すと、AI を呼ばずに、条件を引き継いだ答えが同じ会話に出る", async ({ page }) => {
  await login(page);
  const first = "今月の時間帯別の売上は、先月と比べてどう？";
  await ask(page, first);
  await expect(page.locator(".exchange").first().locator(".answer")).toBeVisible();

  // 今月の売上（前月比）のあと: 前の年と比べる・月別（直近 3 か月）・売れ筋
  await expect(suggestions(page).getByRole("button")).toHaveText([
    "売上を、時間帯別に見る（今月・前年同月比）",
    "売上を、月別に見る（直近 3 か月）",
    "売れ筋・死に筋を見る（今月・上位 10 件）",
  ]);

  const next = "売れ筋・死に筋を見る（今月・上位 10 件）";
  await suggestions(page).getByRole("button", { name: next }).click();
  await expect(page.locator(".exchange")).toHaveCount(2);
  await expect(page.locator(".exchange").nth(1).locator(".question")).toHaveText(next);
  // 答えの文が出る（偽の AI はこの文を知らないので、AI の経路なら、聞き返しになる）。期間は、前の答えと同じ今月
  await expect(page.locator(".exchange").nth(1).locator(".answer")).toHaveText("2026-11-01 〜 2026-11-30 の売れ筋と死に筋の商品です。");
  // 候補は、いちばん新しい答えの下に移る
  await expect(suggestions(page)).toHaveCount(1);
  await expect(page.locator(".exchange").nth(1).getByRole("group", { name: "次の質問の候補" })).toBeVisible();

  // 同じ会話に残る（開き直すと、2 つの質問が並ぶ）
  await page.reload();
  await page.locator(".history-item", { hasText: first }).first().click();
  await expect(page.locator(".exchange .question")).toHaveText([first, next]);
});

test("T-139: 断り・聞き返し・案内のあとには、質問の例 2 つと「ガイドで調べる」が出て、例を押すと文章の質問になる", async ({ page }) => {
  const buttons = ["月別の店舗売上を見せて", "今月の時間帯別の売上は、先月と比べてどう？", "ガイドで調べる"];
  await login(page);
  await ask(page, "こんにちは");
  await expect(page.locator(".exchange").first().locator(".answer")).toBeVisible();
  await expect(suggestions(page).getByRole("button")).toHaveText(buttons);

  await ask(page, "競合店の売上は？");
  await expect(page.locator(".exchange").nth(1).locator(".answer")).toBeVisible();
  await expect(suggestions(page)).toHaveCount(1);
  await expect(suggestions(page).getByRole("button")).toHaveText(buttons);

  // 例を押すと、その文の質問として送る
  await suggestions(page).getByRole("button", { name: buttons[0] }).click();
  await expect(page.locator(".exchange")).toHaveCount(3);
  await expect(page.locator(".exchange").nth(2).locator(".answer")).toHaveText("月別・店舗別の売上です。");

  // 「ガイドで調べる」を押すと、ガイドが開く
  await ask(page, "売上を見せて");
  await expect(page.locator(".exchange").nth(3).locator(".answer")).toBeVisible();
  await suggestions(page).getByRole("button", { name: "ガイドで調べる" }).click();
  await expect(page.getByRole("region", { name: "ガイドで調べる" })).toBeVisible();
});

test("T-139: 利用の上限の断りのあとには、「ガイドで調べる」だけが出る", async ({ page }) => {
  await login(page);
  await page.route("**/api/chat", (route) =>
    route.fulfill({ json: { conversation_id: "7b0d6c0e-6a0f-4b0a-9d0e-1f3a5c7e9b10", outcome: "refused_limit", message: "今日の利用の上限に達しました。明日、もう一度試してください。" } }),
  );
  await ask(page, "月別の店舗売上を見せて");
  await expect(page.locator(".exchange").first().locator(".answer")).toBeVisible();
  await expect(suggestions(page).getByRole("button")).toHaveText(["ガイドで調べる"]);
});

test("T-140: 店長の画面には、リピート率・店舗別の売上・全店舗の合計の候補が出ない", async ({ page }) => {
  await loginAsManager(page);

  await ask(page, "先月の客単価を、店舗ごとに教えて");
  await expect(page.locator(".exchange").first().locator(".answer")).toBeVisible();
  // 本部なら、リピート率と店舗別の売上が出る。店長は、前の月の客単価だけ
  await expect(suggestions(page).getByRole("button")).toHaveText(["店舗ごとの客単価を見る（2026年9月）"]);

  await ask(page, "直近 4 週の地域別の売上は？");
  await expect(page.locator(".exchange").nth(1).locator(".answer")).toBeVisible();
  await expect(suggestions(page).getByRole("button")).toHaveText([
    "売上を、月別に見る（直近 3 か月）",
    "売れ筋・死に筋を見る（直近 4 週・上位 10 件）",
  ]);

  // 予測は、全店舗の合計へ変える候補がなく、担当の店舗のまま
  await ask(page, "牛乳の、これから 4 週間の売上の予測を見せて");
  await expect(page.locator(".exchange").nth(2).locator(".answer")).toBeVisible();
  await expect(suggestions(page).getByRole("button")).toHaveText([
    "予測の当たり具合を見る",
    "新宿店の牛乳 1L の販売数の予測を見る（7 日先まで）",
  ]);
});

test("T-141: 過去の会話を開くと、いちばん新しい答えにだけ候補が出る", async ({ page }) => {
  await login(page);
  const first = "欠品が多い商品を教えて";
  await ask(page, first);
  await expect(page.locator(".exchange").first().locator(".answer")).toBeVisible();
  await ask(page, "月別の店舗売上を見せて");
  await expect(page.locator(".exchange").nth(1).locator(".answer")).toBeVisible();

  await page.reload();
  await page.locator(".history-item", { hasText: first }).first().click();
  await expect(page.locator(".exchange")).toHaveCount(2);
  await expect(suggestions(page)).toHaveCount(1);
  await expect(page.locator(".exchange").nth(1).getByRole("group", { name: "次の質問の候補" })).toBeVisible();
  await expect(page.locator(".exchange").first().getByRole("group", { name: "次の質問の候補" })).toHaveCount(0);
});

test("T-142: 「どう計算した？」のあとは、説明した結果と同じ候補が出る", async ({ page }) => {
  await login(page);
  await ask(page, "欠品が多い商品を教えて");
  await expect(page.locator(".exchange").first().locator(".answer")).toBeVisible();
  const before = await suggestions(page).getByRole("button").allInnerTexts();
  expect(before.length).toBeGreaterThan(0);

  await ask(page, "どう計算した？");
  await expect(page.locator(".exchange").nth(1).locator(".answer")).toBeVisible();
  await expect(suggestions(page)).toHaveCount(1);
  await expect(suggestions(page).getByRole("button")).toHaveText(before);
});
