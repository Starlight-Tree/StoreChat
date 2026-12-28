// 売上の答えのグラフと表（C-03・B-01。docs/adr/0084-verified-questions.md）。AI は呼ばず、API の返事を差し替える。
import { readFile } from "node:fs/promises";
import { expect, test, type Page } from "@playwright/test";
import { ask, login } from "./helpers";

const NOVEMBER = { from: "2026-11-01", to: "2026-11-30" };
const LAST_NOVEMBER = { from: "2025-11-01", to: "2025-11-30" };

const answerWith = (page: Page, result: object) =>
  page.route("**/api/chat", (route) =>
    route.fulfill({ json: { conversation_id: "3f2b8c1a-5d4e-4a7b-9c6d-1e2f3a4b5c6d", answer_id: 1, outcome: "answered", message: "答えの文です。", result: { kind: "sales", ...result } } }),
  );
const exchange = (page: Page) => page.getByRole("main").locator(".exchange").last();
const chart = (page: Page) => exchange(page).getByRole("img", { name: /グラフ$/ });

/** 横軸の下の文字（名前と、その下の増減）を、棒の順に返す */
const ticks = (page: Page) => chart(page).locator(".recharts-xAxis-tick-labels text");

/** 横軸の文字が、隣と重なっていないか */
async function expectNoOverlap(page: Page) {
  const boxes = await ticks(page).evaluateAll((all) => all.map((text) => text.getBoundingClientRect()).map(({ left, right, top, bottom }) => ({ left, right, top, bottom })));
  const overlaps = boxes.flatMap((a, i) => boxes.slice(i + 1).filter((b) => a.left < b.right && b.left < a.right && a.top < b.bottom && b.top < a.bottom));
  expect(overlaps).toEqual([]);
}

/** 2025-12 〜 2026-11 の 12 か月。月ごとに 100 万円ずつ増える */
const MONTHS = Array.from({ length: 12 }, (_, i) => ({ month: i === 0 ? "2025-12" : `2026-${String(i).padStart(2, "0")}`, sales_amount: 110_000_000 + i * 1_000_000 }));

test("T-715: 月だけで分けた売上は、折れ線で出る。月ごとの点があり、当てると値が読める", async ({ page }) => {
  await answerWith(page, { period: { from: "2025-12-01", to: "2026-11-30" }, group_by: ["month"], rows: MONTHS });
  await login(page);
  await ask(page, "直近 12 か月の、月別の売上を見せて");
  const line = exchange(page).getByRole("img", { name: "月別の売上の折れ線グラフ", exact: true });
  await expect(line).toBeVisible();
  await expect(exchange(page).getByRole("img", { name: /棒グラフ/ })).toHaveCount(0);
  await expect(line.locator("path.recharts-line-curve")).toHaveCount(1);
  const points = line.locator("[data-point]");
  await expect(points).toHaveCount(12);
  expect(await points.first().getAttribute("data-point")).toBe("2025年12月 110,000,000円");
  // 年は、最初の月と 1 月の下にだけ書く
  await expect(ticks(page).first()).toHaveText(/^12月\s*2025年$/);
  await expect(ticks(page).nth(1)).toHaveText(/^1月\s*2026年$/);
  await expect(ticks(page).nth(2)).toHaveText("2月");
  await expectNoOverlap(page);
  await points.nth(3).hover();
  await expect(line.locator(".recharts-tooltip-wrapper")).toContainText("2026年3月");
  await expect(line.locator(".recharts-tooltip-wrapper")).toContainText("売上: 113,000,000円");
});

test("T-715: 1 か月だけのときと、月と店舗で分けたときは、棒のまま", async ({ page }) => {
  await answerWith(page, { period: NOVEMBER, group_by: ["month"], rows: MONTHS.slice(-1) });
  await login(page);
  await ask(page, "今月の売上を、月別に見せて");
  await expect(exchange(page).getByRole("img", { name: "月別の売上の棒グラフ" })).toBeVisible();

  await page.unroute("**/api/chat");
  const rows = MONTHS.slice(-2).flatMap((row) => ["新宿店", "渋谷店"].map((store_name, i) => ({ ...row, store_id: i + 1, store_name })));
  await answerWith(page, { period: { from: "2026-10-01", to: "2026-11-30" }, group_by: ["month", "store"], rows });
  await ask(page, "月別の店舗売上を見せて");
  await expect(exchange(page).getByRole("img", { name: "月別・店舗別の売上の棒グラフ" })).toBeVisible();
});

const NAMES = ["新宿店", "渋谷店", "池袋店", "横浜店", "名古屋栄店", "豊田店", "梅田店", "難波店", "博多店", "熊本店"];
const RATIOS = [0.977, 0.939, 1.026, 0.9996, 0.88, 1.123, 0.95, 0.947, 1.004, 0.999];
const STORES = NAMES.map((store_name, i) => ({ store_id: i + 1, store_name, sales_amount: Math.round(14_000_000 * RATIOS[i]!), compare_amount: 14_000_000, ratio: RATIOS[i] }));
const GROWTHS = ["-2.3%", "-6.1%", "+2.6%", "±0.0%", "-12.0%", "+12.3%", "-5.0%", "-5.3%", "+0.4%", "-0.1%"];
const COMPARED = { period: NOVEMBER, compare: "previous_year", compare_period: LAST_NOVEMBER };

test("T-715: 比べた売上のグラフは、名前の下に、前年同月比を増減の形で出す。店舗が 10 でも、時間帯が 14 でも重ならない", async ({ page }) => {
  await answerWith(page, { ...COMPARED, group_by: ["store"], rows: STORES });
  await login(page);
  await ask(page, "2026 年 11 月の店舗別の売上を、前年の同じ月と比べて");
  await expect(ticks(page)).toHaveText(NAMES.map((name, i) => `${name}${GROWTHS[i]}`));
  await expect(chart(page)).toContainText("名前の下は、前年同月比");
  await expect(chart(page)).toContainText("前年の同じ月（2025年11月）");
  await expectNoOverlap(page);

  await page.unroute("**/api/chat");
  const hours = Array.from({ length: 14 }, (_, i) => ({ hour: i + 8, sales_amount: 9_000_000, compare_amount: i === 0 ? undefined : 10_250_000, ratio: i === 0 ? undefined : 0.878 }));
  await answerWith(page, { period: NOVEMBER, compare: "previous_month", compare_period: { from: "2026-10-01", to: "2026-10-31" }, group_by: ["hour"], rows: hours });
  await ask(page, "今月の時間帯別の売上は、先月と比べてどう？");
  // 比べる相手のデータが無い棒は「—」
  await expect(ticks(page)).toHaveText(hours.map(({ hour }, i) => `${hour}時${i === 0 ? "—" : "-12.2%"}`));
  await expect(chart(page)).toContainText("名前の下は、前月比");
  await expectNoOverlap(page);
});

test("T-715: 比べた売上の表・CSV・商品の棒も、前年同月比を増減の形で出す", async ({ page }) => {
  const rows = [...STORES.slice(0, 5), { store_id: 11, store_name: "新しい店", sales_amount: 100 }];
  await answerWith(page, { ...COMPARED, group_by: ["store"], rows });
  await login(page);
  await ask(page, "2026 年 11 月の店舗別の売上を、前年の同じ月と比べて");
  await exchange(page).getByRole("button", { name: "表", exact: true }).click();
  const growths = exchange(page).getByRole("table").locator("tbody tr td:last-child");
  await expect(exchange(page).getByRole("columnheader", { name: "前年同月比" })).toBeVisible();
  await expect(growths).toHaveText([...GROWTHS.slice(0, 5), "—"]);
  // 並べ替えは、増減の大きさの順。±0.0% は 0 として並ぶ
  await exchange(page).getByRole("columnheader", { name: "前年同月比" }).getByRole("button").click();
  await expect(growths).toHaveText(["-12.0%", "-6.1%", "-2.3%", "±0.0%", "+2.6%", "—"]);

  const downloading = page.waitForEvent("download");
  await exchange(page).getByRole("button", { name: "CSV で保存" }).click();
  const csv = await readFile(await (await downloading).path(), "utf8");
  expect(csv).toContain("店舗,売上（円）,前年の同じ月（円）,前年同月比");
  expect(csv).toContain("名古屋栄店,12320000,14000000,-12.0%");
  // 表計算が数として読めるように、± は付けない
  expect(csv).toContain("横浜店,13994400,14000000,0.0%");

  await page.unroute("**/api/chat");
  await answerWith(page, { ...COMPARED, group_by: ["product"], rows: [{ product_id: 1, product_name: "牛乳 1L", sales_amount: 977, compare_amount: 1000, ratio: 0.977 }] });
  await ask(page, "2026 年 11 月の商品別の売上を、前年の同じ月と比べて");
  await expect(exchange(page).getByRole("img", { name: "商品別の売上の棒グラフ" }).locator('[data-bar="牛乳 1L 977円（前年同月比 -2.3%）"]')).toHaveCount(1);
});
