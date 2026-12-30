// データが月の途中までの月（進行中の月）は、前の年の同じ日までと比べる（C-18。docs/adr/0088-month-to-date.md）。数は API が出し、画面は、比べた期間を書く。
// E2E の DB は 2026-11 のまるごとの集計だけなので、月の集計の返事を、12 日までの 2026-12 に差し替える。発注点は、E2E の DB に無い（404）。
import { expect, test, type Page } from "@playwright/test";
import { ask, login, loginWithGoogle } from "./helpers";

// テストが終わって画面が閉じるときに、差し替えの途中だった通信の失敗を、テストの失敗に数えない
test.afterEach(({ page }) => page.unrouteAll({ behavior: "ignoreErrors" }));

type Json = Record<string, unknown> & { total: Record<string, unknown>; trend: Record<string, unknown>[] };

/** 月の集計の返事を、day 日までの 2026-12 にする。total は、全体の数の差し替え */
async function stubDecember(page: Page, day: number, total: Record<string, number | undefined> = {}) {
  const to = String(day).padStart(2, "0");
  await page.route("**/api/reports/monthly", async (route) => {
    const response = await route.fetch();
    const json = (await response.json()) as Json;
    const december = { month: "2026-12", sales: 49810000, sales_last_year: 50870000, customers: 36000, customers_last_year: 36500, spend: 1384, spend_last_year: 1394 };
    await route.fulfill({
      response,
      json: {
        ...json,
        month: "2026-12",
        period: { from: "2026-12-01", to: `2026-12-${to}` },
        compare_period: { from: "2025-12-01", to: `2025-12-${to}` },
        total: { ...json.total, sales: 49810000, sales_last_year: 50870000, sales_yoy: 0.979, customers_yoy: 0.986, spend_yoy: 0.993, ...total },
        trend: [...json.trend.slice(1).map((point) => ({ ...point, sales: 128620000, sales_last_year: 132990000 })), december],
      },
    });
  });
}

const digest = (page: Page) => page.getByRole("region", { name: "まとめ 12 月", exact: true }).getByRole("listitem");
const salesTrend = (page: Page) => page.getByRole("region", { name: "売上の推移", exact: true });

test("T-734: 最初の画面の文・題・大きい指標に、集計した期間が出る", async ({ page }) => {
  await page.setViewportSize({ width: 1920, height: 1080 });
  await stubDecember(page, 12);
  await login(page);
  await expect(digest(page).first()).toHaveText(/^12 月 1〜12 日の売上は、前年の同じ期間より 2\.1% 減\s*客数\s*1\.4% 減\s*客単価\s*0\.7% 減/);
  // 発注点が出せないとき（ここでは 404）も、題の時点は出る
  await expect(page.locator(".home-title")).toContainText("12/12 時点");
  await expect(salesTrend(page)).toContainText("前年 12 月 1〜12 日 5,087 万円");
  await expect(page.getByRole("region", { name: "店舗別の売上", exact: true })).toContainText("12 月 1〜12 日");
});

test("T-734: 1 日目は、「前年の同じ日」と比べた文にする", async ({ page }) => {
  await stubDecember(page, 1);
  await login(page);
  await expect(digest(page).first()).toHaveText(/^12 月 1 日の売上は、前年の同じ日より 2\.1% 減/);
  await expect(page.locator(".home-title")).toContainText("12/1 時点");
});

test("T-734: 動いた指標がないときと、前年のデータがないときの文にも、期間が出る", async ({ page }) => {
  await stubDecember(page, 12, { sales_yoy: 1, customers_yoy: 1, spend_yoy: 1 });
  await login(page);
  await expect(digest(page)).toHaveText(["12 月 1〜12 日は、大きく変わった指標がありません。"]);

  await page.unroute("**/api/reports/monthly");
  await stubDecember(page, 12, { sales_yoy: undefined, customers_yoy: undefined, spend_yoy: undefined });
  await page.goto("/");
  await expect(digest(page)).toHaveText(["前年 12 月 1〜12 日のデータがないので、比べられません。"]);
});

test("T-734: そろった月は、今の文のまま。題の時点は、月の最後の日", async ({ page }) => {
  await login(page); // E2E の DB の 2026-11
  await expect(page.getByRole("region", { name: "まとめ 11 月", exact: true }).getByRole("listitem").first()).toHaveText(/^11 月の売上は前年より 28\.6% 増/);
  await expect(page.locator(".home-title")).toContainText("11/30 時点");
});

test("T-734: 会話のページの帯の時点も、月の集計から出す", async ({ page }) => {
  await stubDecember(page, 12);
  await loginWithGoogle(page);
  await ask(page, "競合店の売上は？");
  await expect(page.locator(".home-strip")).toContainText("ほしのきマート 全店舗・12/12 時点");
});

test("T-735: 推移のグラフの、月の途中までの点へ向かう線は点線で、月の名前に最後の日が付く", async ({ page }) => {
  await stubDecember(page, 12);
  await login(page);
  const chart = salesTrend(page).getByRole("img", { name: "月別の売上の折れ線グラフ" });
  await expect(chart.locator(".trend-open path")).toHaveCount(1);
  await expect(chart.locator(".trend-open path")).toHaveAttribute("stroke-dasharray", /\d/);
  await expect(chart.locator(".recharts-xAxis-tick-labels")).toContainText(/12月\s*（12 日まで）/);
  await expect(chart.locator('[data-point="12月（12 日まで） 49,810,000円"]')).toHaveCount(1);
  await expect(chart.locator('[data-point="11月 128,620,000円"]')).toHaveCount(1);
  // 月の名前は、グラフの右の端で切れない
  const [frame, name] = [await chart.boundingBox(), await chart.locator(".recharts-xAxis-tick-labels").getByText("日まで").boundingBox()];
  expect(name!.x + name!.width).toBeLessThanOrEqual(frame!.x + frame!.width);
});

test("T-735: そろった月は、最後の点まで実線", async ({ page }) => {
  await login(page);
  const chart = salesTrend(page).getByRole("img", { name: "月別の売上の折れ線グラフ" });
  await expect(chart.locator('[data-point="11月 2,700円"]')).toHaveCount(1);
  await expect(chart.locator(".trend-open")).toHaveCount(0);
  await expect(chart).not.toContainText("日まで");
});

/** 画面のサーバーが読むレポート（ブラウザーには、画面の部品として届く）の期間を、12 日までに書き換える */
async function cutReport(page: Page) {
  await page.route(/\/reports\?.*_rsc=/, async (route) => {
    const response = await route.fetch();
    const body = (await response.text()).replaceAll('"to":"2026-11-30"', '"to":"2026-11-12"').replaceAll('"to":"2025-11-30"', '"to":"2025-11-12"');
    await route.fulfill({ response, body });
  });
}

test("T-736: レポートの見出し・要点・前年比の説明に、集計した期間が出る", async ({ page }) => {
  await cutReport(page);
  await login(page);
  await page.getByRole("navigation", { name: "レポート" }).getByRole("link", { name: "売上" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "月次レポート › 売上", exact: true })).toBeVisible();
  await expect(page.getByText("2026 年 11 月 1〜12 日・全店舗（2 店舗）")).toBeVisible();
  await expect(page.locator("[data-summary]")).toContainText("売上は前年の同じ期間より 28.6% 増。伸びが大きいのは新宿店");
  await expect(page.getByText("前年比 = 前年の同じ期間（2025 年 11 月 1〜12 日）との比。")).toBeVisible();
  await expect(page.locator(".trend-open path")).toHaveCount(1);
});

test("T-736: そろった月のレポートは、今の見出し・要点・説明のまま", async ({ page }) => {
  await login(page);
  await page.goto("/reports#sales");
  await expect(page.getByText("2026 年 11 月・全店舗（2 店舗）")).toBeVisible();
  await expect(page.locator("[data-summary]")).toContainText("売上は前年より 28.6% 増。");
  await expect(page.getByText("前年比 = 前年の同じ月との比。")).toBeVisible();
});
