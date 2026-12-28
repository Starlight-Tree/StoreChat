// 売上が動いた理由の答え（D-24。docs/adr/0080-why-sales-changed.md）。AI は呼ばず、API の返事を差し替える。
import { expect, test, type Page } from "@playwright/test";
import { ask, expectNoViolations, login } from "./helpers";

const QUESTION = "2026 年 11 月の売上が、前年の同じ月より減ったのはなぜ？";
const MESSAGE = "2026年11月の売上が前年の同じ月より 438 万円（3.3%）減ったのは、主に客数が減ったためです。";
const CHANGE = {
  kind: "sales_change",
  period: { from: "2026-11-01", to: "2026-11-30" },
  compare: "previous_year",
  compare_period: { from: "2025-11-01", to: "2025-11-30" },
  sales: { now: 128618601, before: 132994421 },
  customers: { now: 92577, before: 95880, effect: -4581566 },
  spend: { now: 1389.31, before: 1387.09, effect: 205746 },
  stores: [
    { name: "渋谷店", now: 13610000, before: 14494096 },
    { name: "梅田店", now: 14640000, before: 15406820 },
    { name: "難波店", now: 11810000, before: 12475733 },
  ],
  stores_share: 0.529,
  categories: [
    { name: "乳製品", now: 27053416, before: 32045483 },
    { name: "日用品", now: 37015967, before: 41583459 },
    { name: "惣菜", now: 16626018, before: 13432679 },
  ],
  calendar: { effect: -658220, days: [{ kind: "weekend", now: 9, before: 10 }, { kind: "weekday", now: 19, before: 18 }] },
  stockout_rate: { now: 0.0271, before: 0.0272, moved: false },
  mean_temp: { now: 13.4, before: 13.6, moved: false },
};

const answerWith = (page: Page, result: unknown, extra: Record<string, unknown> = {}) =>
  page.route("**/api/chat", (route) =>
    route.fulfill({ json: { conversation_id: "3f2b8c1a-5d4e-4a7b-9c6d-1e2f3a4b5c6d", answer_id: 1, outcome: "answered", message: MESSAGE, result, ...extra } }),
  );
const exchange = (page: Page) => page.getByRole("main").locator(".exchange").last();
const part = (page: Page, name: string) => exchange(page).getByRole("region", { name, exact: true });
const basis = (page: Page) => exchange(page).getByRole("group", { name: "根拠" });

test("T-679: チャットの答えに、客数と客単価・店舗・カテゴリ・暦・ほかの数字と、根拠が出る", async ({ page }) => {
  await answerWith(page, CHANGE);
  await login(page);
  await ask(page, QUESTION);

  await expect(exchange(page)).toContainText(MESSAGE);
  await expect(part(page, "客数と客単価").getByRole("listitem")).toHaveText([
    /^客数\s*-3\.4%\s*売上 -458 万円分\s*95,880 人 → 92,577 人$/,
    /^客単価\s*\+0\.2%\s*売上 \+21 万円分\s*1,387 円 → 1,389 円$/,
  ]);
  await expect(part(page, "店舗").getByRole("listitem")).toHaveText([/^渋谷店\s*-88 万円\s*-6\.1%$/, /^梅田店\s*-77 万円\s*-5\.0%$/, /^難波店\s*-67 万円\s*-5\.3%$/]);
  await expect(part(page, "店舗")).toContainText("この 3 店舗で、減った分の 53%");
  await expect(part(page, "カテゴリ").getByRole("listitem")).toHaveText([/^乳製品\s*-499 万円\s*-15\.6%$/, /^日用品\s*-457 万円\s*-11\.0%$/, /^惣菜\s*\+319 万円\s*\+23\.8%$/]);
  await expect(part(page, "暦")).toContainText("土日が 10 日 → 9 日、平日が 18 日 → 19 日");
  await expect(part(page, "暦")).toContainText("売上 -66 万円分");
  await expect(part(page, "ほとんど変わっていないもの").getByRole("listitem")).toHaveText(["欠品率 2.72% → 2.71%", "平均気温 13.6℃ → 13.4℃"]);
  await expect(part(page, "同じ時期に変わったもの")).toHaveCount(0);

  await expect(basis(page)).toContainText("期間: 2026-11-01 〜 2026-11-30");
  await expect(basis(page)).toContainText("比べた期間: 2025-11-01 〜 2025-11-30");
  await expect(basis(page)).toContainText("原因の証明ではありません");
});

test("T-679: 無い数は出さず、変わった数字は「同じ時期に変わったもの」に分ける。店舗だけの答えには、店舗の内訳が出ない", async ({ page }) => {
  const { stores, stores_share, customers, spend, calendar, ...rest } = CHANGE;
  await answerWith(page, { ...rest, store_name: "渋谷店", stockout_rate: { now: 0.05, before: 0.02, moved: true } });
  await login(page);
  await ask(page, "渋谷店の売上が減ったのはなぜ？");

  await expect(part(page, "カテゴリ")).toBeVisible();
  for (const name of ["客数と客単価", "店舗", "暦"]) await expect(part(page, name)).toHaveCount(0);
  await expect(part(page, "同じ時期に変わったもの").getByRole("listitem")).toHaveText(["欠品率 2.00% → 5.00%"]);
  await expect(part(page, "同じ時期に変わったもの")).toContainText("売上への影響は、計算していません");
  await expect(part(page, "ほとんど変わっていないもの").getByRole("listitem")).toHaveText(["平均気温 13.6℃ → 13.4℃"]);
  await expect(basis(page)).toContainText("店舗: 渋谷店だけ");
});

for (const scheme of ["light", "dark"] as const) {
  test(`T-679: 売上が動いた理由は、${scheme === "light" ? "ライト" : "ダーク"}で自動検査（axe）の違反がない`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await answerWith(page, CHANGE);
    await login(page);
    await ask(page, QUESTION);
    await expect(part(page, "店舗")).toBeVisible();
    await expectNoViolations(page, `${scheme}・売上が動いた理由`);
  });
}

test("T-680: 売上が動いた理由の答えには、A3 レポートのアイコンが出ない", async ({ page }) => {
  await answerWith(page, CHANGE);
  await login(page);
  await ask(page, QUESTION);
  await expect(basis(page)).toBeVisible();
  await expect(exchange(page).getByRole("button", { name: "A3 レポートにする" })).toHaveCount(0);
});
