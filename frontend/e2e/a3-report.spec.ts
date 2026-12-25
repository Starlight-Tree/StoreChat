// A3 のレポート（C-19。docs/adr/0059-a3-report.md）。入口は、ガイドの最後の質問と、答えの右下のアイコン。
// 紙は API（POST /reports/a3）が作る。データは backend/e2e/fixture.sql（最終日 2026-11-30。11 月の売上は 新宿店 900・渋谷店 1,800）。
import { expect, test, type Page } from "@playwright/test";
import { ask, expectNoViolations, login } from "./helpers";

const main = (page: Page) => page.getByRole("main");
const panel = (page: Page) => page.getByRole("region", { name: "ガイドモード" });
/** 会話の中の A3 の紙 */
const paper = (page: Page) => main(page).getByRole("figure", { name: /^A3 のレポート/ });

/** ガイドで、今月の店舗別の売上を出す */
async function guideToResult(page: Page) {
  await page.getByRole("button", { name: "ガイド", exact: true }).click();
  for (const [prompt, choice] of [
    ["何の数字を見ますか？", "売上"],
    ["どう分けて見ますか？", "店舗別"],
    ["もう 1 つ分けますか？", "分けない"],
    ["いつの数字ですか？", "今月"],
    ["ほかの月と比べますか？", "比べない"],
  ] as const) {
    await panel(page).getByRole("group", { name: prompt }).getByRole("button", { name: choice, exact: true }).click();
  }
  await expect(main(page).locator(".exchange").last().locator(".answer")).toBeVisible();
}

test("T-435: ガイドの結果のあとに「レポートにまとめますか？」が出て、「A3 レポートにする」を押すと、会話の中に A3 の紙が出る", async ({ page }) => {
  await login(page);
  await guideToResult(page);
  const question = main(page).getByRole("group", { name: "レポートにまとめますか？" });
  await expect(main(page).getByText("レポートにまとめますか？", { exact: true })).toBeVisible();
  await expect(question.getByRole("button")).toHaveText(["A3 レポートにする", "まとめない"]);

  await question.getByRole("button", { name: "A3 レポートにする" }).click();
  // 選んだものは、自分の吹き出しに残り、選択肢は消える
  await expect(main(page).locator(".question").filter({ hasText: "A3 レポートにする" })).toBeVisible();
  await expect(question).toHaveCount(0);

  const sheet = paper(page);
  await expect(sheet).toBeVisible();
  await expect(sheet.getByRole("heading", { level: 3 })).toHaveText("売上を、店舗別に見る（今月）");
  await expect(sheet.getByText("期間の売上は 2,700 円。")).toBeVisible();
  for (const name of ["背景・現状", "分析", "対策・フォロー"]) {
    await expect(sheet.getByRole("heading", { name, exact: true })).toBeVisible();
  }
  const table = sheet.getByRole("table", { name: "結果の表" });
  await expect(table.getByRole("row").nth(1)).toHaveText(/新宿店\s*900/);
  // 対策の 4 つの枠は、画面で書ける
  for (const name of ["対策", "担当", "期日", "確かめる日"]) {
    await expect(sheet.getByRole("textbox", { name, exact: true })).toBeEditable();
  }
  await expect(main(page).locator(".divider")).toHaveText("結果が出ました。ガイドを終了します。");
});

test("T-435: 「まとめない」を選ぶと、紙は出ない", async ({ page }) => {
  await login(page);
  await guideToResult(page);
  await main(page).getByRole("group", { name: "レポートにまとめますか？" }).getByRole("button", { name: "まとめない" }).click();
  await expect(main(page).locator(".question").filter({ hasText: "まとめない" })).toBeVisible();
  await expect(paper(page)).toHaveCount(0);
});

test("T-436: チャットの答えの右下のアイコンから、同じ紙が出る。計算方法の答え・断りには、アイコンが出ない", async ({ page }) => {
  await login(page);
  await ask(page, "月別の店舗売上を見せて");
  const answer = main(page).locator(".exchange").last();
  await expect(answer.locator(".answer")).toBeVisible();
  const icon = answer.getByRole("button", { name: "A3 レポートにする" });
  await expect(icon).toBeVisible();
  // アイコンは、答えの右下（答えの枠の右端に寄る）
  const [box, area] = [await icon.boundingBox(), await answer.boundingBox()];
  expect(box!.x + box!.width).toBeGreaterThan(area!.x + area!.width - 48);
  await icon.click();
  await expect(paper(page)).toBeVisible();
  await expect(paper(page).getByRole("heading", { level: 3 })).toHaveText("月別の店舗売上を見せて");

  await ask(page, "どう計算した？");
  await expect(main(page).locator(".exchange").last().locator(".answer")).toBeVisible();
  await expect(main(page).locator(".exchange").last().getByRole("button", { name: "A3 レポートにする" })).toHaveCount(0);
  await ask(page, "競合店の売上は？");
  await expect(main(page).locator(".exchange").last().locator(".answer")).toBeVisible();
  await expect(main(page).locator(".exchange").last().getByRole("button", { name: "A3 レポートにする" })).toHaveCount(0);
});

test("T-437: 紙の対策の欄に書いて「↓」を押すと、書いた文を付けて PDF を求め、保存される", async ({ page }) => {
  await login(page);
  await guideToResult(page);
  await main(page).getByRole("group", { name: "レポートにまとめますか？" }).getByRole("button", { name: "A3 レポートにする" }).click();
  const sheet = paper(page);
  await sheet.getByRole("textbox", { name: "対策", exact: true }).fill("渋谷店の夕方の品出しを増やす");
  await sheet.getByRole("textbox", { name: "担当", exact: true }).fill("渋谷店の店長");

  const asked = page.waitForRequest((request) => request.url().endsWith("/api/reports/a3") && (request.headers().accept ?? "").includes("application/pdf"));
  const saved = page.waitForEvent("download");
  await sheet.getByRole("button", { name: "PDF で保存" }).click();
  const body = (await asked).postDataJSON() as { answer: number; measures: Record<string, string> };
  expect(body.answer).toBe(1);
  expect(body.measures.action).toBe("渋谷店の夕方の品出しを増やす");
  expect(body.measures.owner).toBe("渋谷店の店長");
  expect((await saved).suggestedFilename()).toMatch(/^storechat-a3-\d{4}-\d{2}-\d{2}\.pdf$/);
});

test("T-438: 紙は、ダークの画面でも白い。axe の違反がない", async ({ page }) => {
  await page.emulateMedia({ colorScheme: "dark" });
  await login(page);
  await guideToResult(page);
  await main(page).getByRole("group", { name: "レポートにまとめますか？" }).getByRole("button", { name: "A3 レポートにする" }).click();
  await expect(paper(page)).toBeVisible();
  const background = await paper(page).locator(".a3-sheet").evaluate((sheet) => getComputedStyle(sheet).backgroundColor);
  expect(background).toBe("rgb(255, 255, 255)");
  await expectNoViolations(page, "ダークの紙");
});

test("T-529: 失敗した質問を、次の質問のあとに送り直しても、A3 のレポートは、押した答えのものになる", async ({ page }) => {
  await login(page);
  await page.route("**/api/chat", (route) => route.fulfill({ status: 502, json: { code: "ai_unavailable", message: "失敗しました。" } }), { times: 1 });
  const exchanges = main(page).locator(".exchange");
  await ask(page, "商品ごとの売上を見せて");
  await expect(page.getByText("失敗しました。")).toBeVisible();
  await ask(page, "月別の店舗売上を見せて");
  await expect(exchanges.nth(1).locator(".answer")).toBeVisible();
  await page.getByRole("button", { name: "もう一度送る" }).click();
  await expect(exchanges.nth(0).locator(".answer")).toBeVisible();

  for (const [index, title] of ["商品ごとの売上を見せて", "月別の店舗売上を見せて"].entries()) {
    await exchanges.nth(index).getByRole("button", { name: "A3 レポートにする" }).click();
    await expect(exchanges.nth(index).getByRole("figure", { name: /^A3 のレポート/ }).getByRole("heading", { level: 3 })).toHaveText(title);
  }
});
