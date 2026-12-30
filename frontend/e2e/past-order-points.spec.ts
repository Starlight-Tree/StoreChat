// 在庫の推移のページの、過去の発注の日（D-20。docs/adr/0091-past-order-points.md）と、商品の写真。
// E2E の DB には在庫がないので、API の返事を差し替えて確かめる（計算は go test）。過去の発注の日が無いときの表示は stock-trend.spec.ts。
import { existsSync } from "node:fs";
import { expect, test, type Page } from "@playwright/test";
import { pairedAxes } from "../lib/format";
import { productPhoto } from "../lib/product-photos";
import { login } from "./helpers";

const dayOf = (offset: number) => new Date(Date.parse("2026-11-30T00:00:00Z") + offset * 86_400_000).toISOString().slice(0, 10);

// 名古屋栄店の歯ブラシ。入荷は月・木なので、発注の日は日・水。グラフの 28 日は 11/3 から
// reorder_line は、発注点の線の値（翌日に売れる見込み〔日曜の発注は 24 個、水曜は 38 個〕 ＋ 安全在庫）。在庫のいちばん多い時の 127 個より下に来る
const order = (day: string, next_order_day: string, reorder_point: number, safety_stock: number, stock_with_on_order: number) =>
  ({ day, next_order_day, reorder_point, reorder_line: (new Date(day).getUTCDay() === 0 ? 24 : 38) + safety_stock, safety_stock, stock_with_on_order });
const ORDER_DAYS = [
  order("2026-11-01", "2026-11-04", 121.6, 27.7, 130), // 28 日の前の、最後の発注の日
  order("2026-11-04", "2026-11-08", 182.1, 34.2, 127), // 足りない
  order("2026-11-08", "2026-11-11", 121.6, 27.7, 125),
  order("2026-11-11", "2026-11-15", 192.1, 35.8, 127), // 足りない
  order("2026-11-15", "2026-11-18", 128.2, 29.5, 130),
  order("2026-11-18", "2026-11-22", 188.4, 35, 190),
  order("2026-11-22", "2026-11-25", 122.8, 29.5, 124),
  order("2026-11-25", "2026-11-29", 186.6, 43.8, 187),
  order("2026-11-29", "2026-12-02", 122.2, 29.5, 96), // 足りない
];
// 11/3〜11/30 の、1 日の終わりの在庫・入荷・販売（手元のデータの、名古屋栄店の歯ブラシ）。前の日の在庫 ＋ 入荷 − 販売 ＝ その日の在庫
const DAYS: [number, number, number][] = [
  [45, 0, 27], [31, 0, 14], [85, 96, 42], [60, 0, 25], [33, 0, 27], [4, 0, 29], [65, 92, 31], [41, 0, 24], [9, 0, 32], [80, 118, 47],
  [35, 0, 45], [0, 0, 35], [0, 0, 0], [57, 96, 39], [16, 0, 41], [0, 0, 16], [106, 127, 21], [75, 0, 31], [35, 0, 40], [7, 0, 28],
  [78, 100, 29], [52, 0, 26], [36, 0, 16], [110, 91, 17], [81, 0, 29], [59, 0, 22], [35, 0, 24], [8, 0, 27],
];
const TREND = {
  as_of: "2026-11-30",
  store_id: 7,
  store_name: "名古屋栄店",
  product_id: 176,
  product_name: "歯ブラシ",
  stock: 8,
  on_order: 0,
  next_delivery: "2026-12-03",
  next_orderable_delivery: "2026-12-03",
  reorder_point: 81.9,
  below_reorder_point: true,
  shortfall: 74,
  stockout_expected: true,
  lost_sales: 9360,
  history: DAYS.map(([stock, received, sold], i) => ({ day: dayOf(i - 27), stock, received, sold })),
  forecast_daily: [30.2, 29.5],
  arrivals_daily: [0, 0],
  reorder_point_daily: [81.9, 45.4, 0],
  stockout_risk: 0.99,
  risk_tier: "high",
  risk_from: "2026-12-01",
  order_days: ORDER_DAYS,
};

/** API の返事を差し替えて、在庫の推移のページを開く */
async function open(page: Page, body: typeof TREND) {
  await page.unrouteAll({ behavior: "ignoreErrors" });
  await page.route("**/api/inventory/stock-trend**", (route) => route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(body) }));
  await page.goto(`/reports/stock/${body.store_id}/${body.product_id}`);
  await expect(page.getByRole("heading", { level: 1, name: `${body.store_name}の${body.product_name}`, exact: true })).toBeVisible();
}

const chartOf = (page: Page) => page.getByRole("img", { name: /^名古屋栄店の歯ブラシ の在庫の推移。今 8 個、発注点 6[34]、12\/3 の入荷まで$/ });

test("T-764: 過去の発注の日があると、グラフに、発注点と安全在庫の平均の線・入荷の棒・販売実績の線・在庫が切れた日の点が出て、名前は線のそばに書く", async ({ page }) => {
  await login(page);
  await open(page, TREND);

  const chart = chartOf(page);
  await expect(chart).toBeVisible();
  // 線は、28 日の中の 8 回の平均。28 日の前の 1 回は、入れない。線のそばには名前だけを書き、数は名前の説明に書く
  await expect(chart.locator(".rop-line")).toHaveCount(1);
  await expect(chart.getByText("発注点", { exact: true })).toBeVisible();
  await expect(chart.locator(".safety-line")).toHaveCount(1);
  await expect(chart.getByText("安全在庫", { exact: true })).toBeVisible();
  // 発注点の線は、在庫のいちばん多い時より下で、安全在庫の線より上
  const heightOf = async (selector: string) => (await chart.locator(selector).boundingBox())?.y ?? Number.NaN;
  const highest = (await chart.locator(".stock-line path.recharts-curve").boundingBox())?.y ?? Number.NaN;
  expect(await heightOf(".rop-line line")).toBeGreaterThan(highest);
  expect(await heightOf(".rop-line line")).toBeLessThan(await heightOf(".safety-line line"));
  await expect(chart.locator(".past-stockout")).toHaveCount(3); // 11/14・11/15・11/18
  // 入荷は、入荷のあった日だけの棒。販売は、28 日の累計の線で、右の目盛りで読む
  await expect(chart.locator(".received-bar line")).toHaveCount(DAYS.filter(([, received]) => received > 0).length);
  await expect(chart.locator(".sold-line path.recharts-curve")).toHaveCount(1);
  await expect(chart.locator(".sold-axis")).toHaveCount(1);
  // 凡例は無く、名前は線のそばに書く。入荷は、増えた数を書く（初めの 1 つにだけ「入荷」と付ける）
  await expect(page.locator("[data-trend-legend]")).toHaveCount(0);
  for (const name of ["在庫", "販売実績", "予測", "12/1 切れ", "入荷 +96", "+92", "+118", "+96", "+127", "+100", "+91"]) {
    await expect(chart.getByText(name, { exact: true })).toBeVisible();
  }
});

test("T-764: 過去の発注の日があると、上の数字は 4 つで、言葉の説明は、カーソルを当てるか、押すと出る", async ({ page }) => {
  await login(page);
  await open(page, TREND);
  // 同じことを 2 回書かない: 「発注点以下」は不足の数、「12/1 から」はグラフの「12/1 切れ」で分かる
  // 日付は、グラフの横軸の 1 か所だけ（docs/adr/0092-stock-trend-stores.md）
  await expect(chartOf(page).getByText("11/30 時点", { exact: true })).toBeVisible();
  await expect(page.getByText(/在庫の推移・|（今日）/)).toHaveCount(0);
  await expect(page.getByText("欠品リスク 高 99%")).toBeVisible();
  await expect(page.getByText("発注点以下")).toHaveCount(0);
  await expect(page.getByText("12/1 から")).toHaveCount(0);
  await expect(page.locator("[data-kpi]")).toHaveText([/^現在庫\s*8\s*個$/, /^不足数\s*74\s*個$/, /^次回発注の入荷\s*12\/3$/, /^機会ロス見込み\s*9,360\s*円$/]);

  await expect(page.getByText("線と数字の見方")).toHaveCount(0);
  const help = page.locator('[data-slot="popover-content"]');
  const word = (name: string) => page.getByRole("button", { name, exact: true });
  // 線の名前には「平均」と書かないので、ここで説明する
  for (const [name, text] of [
    ["不足数", "次回発注の入荷までに要る 81.9 個から、在庫 8 個を引いた目安です。"],
    ["機会ロス見込み", "12/2 までに足りない分の売上です。"],
    ["発注点の説明", "在庫がここまで減ったら、発注の合図です。線は、直近 28 日の平均（64 個）です。"],
    ["安全在庫の説明", "見込みより多く売れたときの備えです。線は、直近 28 日の平均（33 個）です。"],
  ] as const) {
    // 点線の下線は、カーソルを当てたときだけ出す
    await expect(word(name)).toHaveCSS("border-bottom-color", "rgba(0, 0, 0, 0)");
    await word(name).hover();
    await expect(help).toHaveText(text);
    await expect(word(name)).not.toHaveCSS("border-bottom-color", "rgba(0, 0, 0, 0)");
  }
  await expect(chartOf(page).locator(".recharts-tooltip-wrapper dl")).toHaveCount(0); // その日の注釈とは、重ねて出さない
  // キーボードでも開いて、Escape で閉じる
  await page.mouse.move(0, 0);
  await expect(help).toHaveCount(0);
  await word("不足数").press("Enter");
  await expect(help).toHaveCount(1);
  await page.keyboard.press("Escape");
  await expect(help).toHaveCount(0);

  // 発注済みは、あるときだけ、届く日と一緒に出す。欠品リスクの始まる日は、グラフの切れる日と違うときだけ出す
  await open(page, { ...TREND, on_order: 5, arrivals_daily: [5, 0], risk_from: "2026-12-02" });
  await expect(page.locator('[data-kpi="on-order"]')).toHaveText(/^発注済み（12\/1 に届く）\s*5\s*個$/);
  await expect(page.getByText("12/2 から", { exact: true })).toBeVisible();
  await word("不足数").hover();
  await expect(help).toHaveText("次回発注の入荷までに要る 81.9 個から、在庫 8 個と発注済み 5 個を引いた目安です。");

  await open(page, { ...TREND, stock: 90, below_reorder_point: false, shortfall: 0 });
  await word("不足数").hover();
  await expect(help).toHaveText("次回発注の入荷までに要る 81.9 個に、在庫 90 個で足りています。");
});

test("T-764: 在庫の線は、入荷のあった日の所で縦に上がり、増えた分だけが、入荷の色の棒になる", async ({ page }) => {
  await login(page);
  await open(page, TREND);
  const chart = chartOf(page);
  const path = (await chart.locator(".stock-line path.recharts-curve").getAttribute("d")) ?? "";
  const points = [...path.matchAll(/[ML]([\d.]+),([\d.]+)/g)].map(([, x, y]) => ({ x: Number(x), y: Number(y) }));
  const bars = await chart.locator(".received-bar line").evaluateAll((lines) =>
    lines.map((line) => ({ x: Number(line.getAttribute("x1")), from: Number(line.getAttribute("y1")), to: Number(line.getAttribute("y2")) })));
  expect(bars).toHaveLength(7);
  for (const bar of bars) {
    const rise = points.filter((point) => Math.abs(point.x - bar.x) < 0.5); // 入荷の直前と直後
    expect(rise).toHaveLength(2);
    expect(bar.from).toBeCloseTo(rise[0]?.y ?? 0, 0);
    expect(bar.to).toBeCloseTo(rise[1]?.y ?? 0, 0);
    expect(bar.to).toBeLessThan(bar.from);
  }
  // 棒の高さは、入荷の数に比例する（96 個と 127 個）
  const height = (i: number) => (bars[i]?.from ?? 0) - (bars[i]?.to ?? 0);
  expect(height(4) / height(0)).toBeCloseTo(127 / 96, 1);
  // 入荷の無い日は、縦に動かない
  expect(points).toHaveLength(DAYS.length + 1 + bars.length);
});

test("T-764: 発注の数が足りていたか（在庫 ＋ 発注済みが、次の発注が届くまでに要る数以上か）を、結論を先に、回数と一緒に上に出す", async ({ page }) => {
  await login(page);
  await open(page, TREND);
  // 不足のあるときは、不足の大きさ（各回の「不足数」と同じ切り上げの平均）と、次の一手を続ける
  await expect(page.getByText("発注量が不足した回があります（直近 28 日の 8 回中 3 回）。不足した回は、平均 50 個足りません。発注量を見直す目安にしてください。")).toBeVisible();
  // 何を不足と数えるかは、言葉の説明で出す
  const help = page.locator('[data-slot="popover-content"]');
  await page.getByRole("button", { name: "不足", exact: true }).hover();
  await expect(help).toHaveText("在庫と発注済みの合計が、次回発注の入荷までに要る数に届かなかった回です。");

  await open(page, { ...TREND, order_days: ORDER_DAYS.map((day) => ({ ...day, stock_with_on_order: 10 })) });
  await expect(page.getByText("発注量が毎回不足しています（直近 28 日の 8 回とも）。1 回あたり平均 146 個足りません。発注量を見直す目安にしてください。")).toBeVisible();

  await open(page, { ...TREND, order_days: ORDER_DAYS.map((day) => ({ ...day, stock_with_on_order: 300 })) });
  await expect(page.getByText("発注量は足りています（直近 28 日の 8 回とも）。")).toBeVisible();
  await expect(page.getByText("発注量を見直す目安にしてください")).toHaveCount(0); // 足りているときは、案内を出さない
  await page.getByRole("button", { name: "足りています", exact: true }).hover();
  await expect(help).toHaveText("在庫と発注済みの合計が、次回発注の入荷までに要る数に届いていました。");

  // ちょうど同じ数は、足りている
  await open(page, { ...TREND, order_days: ORDER_DAYS.map((day) => ({ ...day, reorder_point: 120, stock_with_on_order: 120 })) });
  await expect(page.getByText("発注量は足りています（直近 28 日の 8 回とも）。")).toBeVisible();
});

test("T-764: グラフにカーソルを当てると、その日の入荷・販売・終わりの在庫だけが、名前と数の行で出る。発注の日は、発注の数が足りていたかを足す", async ({ page }) => {
  await login(page);
  await open(page, TREND);
  const chart = chartOf(page);
  const plot = await chart.locator(".recharts-cartesian-grid").boundingBox();
  if (!plot) throw new Error("グラフの枠がありません");
  const note = chart.locator(".recharts-tooltip-wrapper");
  /** 11/3 から何日目かの所に、カーソルを当てる（横軸は 11/3〜12/3 の 30 日分）。出るのは、日付と、rows の行だけ */
  const expectNote = async (day: number, title: string, rows: [string, string][]) => {
    await page.mouse.move(plot.x + (plot.width * day) / 30, plot.y + plot.height / 2);
    await expect(note.locator("p")).toHaveText([title]);
    await expect(note.locator("dt")).toHaveText(rows.map(([name]) => name));
    await expect(note.locator("dd")).toHaveText(rows.map(([, value]) => value));
  };

  await expectNote(2, "11/5", [["入荷", "+96 個"], ["販売", "42 個"], ["終わりの在庫", "85 個"]]);
  // 11/4 は発注の日。足りない数は、カードの「不足数」と同じ切り上げ（182.1 − 127）
  await expectNote(1, "11/4（発注の日）", [["販売", "14 個"], ["終わりの在庫", "31 個"], ["発注の数", "56 個不足"]]);
  await expectNote(15, "11/18（発注の日）", [["販売", "16 個"], ["終わりの在庫", "0 個"], ["発注の数", "足りている"]]);
  await expectNote(27, "11/30", [["販売", "27 個"], ["終わりの在庫", "8 個"]]);
  await expectNote(28, "12/1", [["在庫の予測", "0 個"]]);
});

test("T-764: 予測の残っていない発注の日は、線の平均に入らず、文は、残っている回だけを数えたと分かる書き方になる", async ({ page }) => {
  await login(page);
  await open(page, { ...TREND, order_days: ORDER_DAYS.filter((day) => day.day !== "2026-11-11") });
  await expect(page.getByRole("img", { name: "名古屋栄店の歯ブラシ の在庫の推移。今 8 個、発注点 63、12/3 の入荷まで", exact: true })).toBeVisible();
  await expect(page.getByText("発注量が不足した回があります（記録がある 7 回中 2 回）。不足した回は、平均 42 個足りません。発注量を見直す目安にしてください。")).toBeVisible();
});

test("T-765: 写真のある商品は、題の横に写真が出る。無い商品は、枠も出ない", async ({ page }) => {
  await login(page);
  await open(page, TREND);
  await expect(page.getByRole("img", { name: "歯ブラシの写真" })).toHaveAttribute("src", /\/images\/products\/176\.jpg$/);

  // 容量やサイズだけが違う商品は、同じ写真を使う
  await open(page, { ...TREND, product_id: 193, product_name: "歯ブラシ（お徳用）" });
  await expect(page.getByRole("img", { name: "歯ブラシ（お徳用）の写真" })).toHaveAttribute("src", /\/images\/products\/176\.jpg$/);

  await open(page, { ...TREND, product_id: 999, product_name: "写真の無い商品" });
  await expect(page.getByRole("img", { name: /の写真$/ })).toHaveCount(0);
  await expect(page.locator("[data-product-photo]")).toHaveCount(0);
});

test("T-765: 206 の商品すべてに、写真のファイルがある", () => {
  const missing = Array.from({ length: 206 }, (_, index) => index + 1).filter((id) => {
    const photo = productPhoto(id);
    return photo === undefined || !existsSync(new URL(`../public${photo}`, import.meta.url));
  });
  expect(missing).toEqual([]);
});

test("T-774: 縦軸の目盛りは、切りのよい間隔で 4〜6 つに区切り、左右の本数がそろう", () => {
  expect(pairedAxes(127, 780)).toEqual({ left: [0, 25, 50, 75, 100, 125, 150], right: [0, 200, 400, 600, 800, 1000, 1200] });
  expect(pairedAxes(181, 1160)).toEqual({ left: [0, 50, 100, 150, 200], right: [0, 500, 1000, 1500, 2000] });
  expect(pairedAxes(9, 30)).toEqual({ left: [0, 2, 4, 6, 8, 10], right: [0, 10, 20, 30, 40, 50] });

  const steps = Array.from({ length: 7 }, (_, power) => [1, 2, 2.5, 5].map((n) => n * 10 ** power)).flat().filter(Number.isInteger);
  for (let left = 1; left <= 1200; left += 7) {
    for (const right of [0, 1, 40, left * 3, left * 6.5, left * 28]) {
      const axes = pairedAxes(left, right);
      expect(axes.left.length).toBe(axes.right.length);
      expect(axes.left.length).toBeGreaterThanOrEqual(5);
      expect(axes.left.length).toBeLessThanOrEqual(7);
      for (const [ticks, largest] of [[axes.left, left], [axes.right, right]] as const) {
        const step = ticks[1] ?? 0;
        expect(ticks.at(-1)).toBeGreaterThanOrEqual(largest);
        expect(steps).toContain(step);
        expect(ticks).toEqual(ticks.map((_, i) => i * step));
      }
    }
  }
});

test("T-774: 縦軸の数字は全部出て、左右で高さがそろい、線の名前と重ならない。軸の外側に、軸に沿わせて、軸の名前が出る", async ({ page }) => {
  await login(page);
  await open(page, TREND);
  const chart = chartOf(page);
  const axis = (i: number) => chart.locator(".recharts-yAxis-tick-labels").nth(i).locator("text");
  await expect(axis(0)).toHaveText(["0", "25", "50", "75", "100", "125", "150"]);
  await expect(axis(1)).toHaveText(["0", "200", "400", "600", "800", "1,000", "1,200"]);
  const boxesOf = (i: number) => axis(i).evaluateAll((texts) => texts.map((text) => { const { top, bottom, left, right } = text.getBoundingClientRect(); return { top, bottom, left, right }; }));
  const [numbers, soldNumbers] = [await boxesOf(0), await boxesOf(1)];
  numbers.forEach((box, i) => expect(Math.abs(box.top - (soldNumbers[i]?.top ?? 0))).toBeLessThanOrEqual(1));

  // 発注点と安全在庫の名前は、左右の数字の間（グラフの中）で、その線のすぐ上か下。軸の名前は、数字の外側
  const boxOf = async (text: string) => {
    const box = await chart.getByText(text, { exact: true }).boundingBox();
    if (!box) throw new Error(`${text} がありません`);
    return box;
  };
  for (const [name, line] of [["発注点", ".rop-line line"], ["安全在庫", ".safety-line line"]] as const) {
    const box = await boxOf(name);
    expect(box.x).toBeGreaterThan(Math.max(...numbers.map((number) => number.right)));
    expect(box.x + box.width).toBeLessThan(Math.min(...soldNumbers.map((number) => number.left)));
    const y = (await chart.locator(line).boundingBox())?.y ?? Number.NaN;
    expect(Math.abs(box.y + box.height / 2 - y)).toBeLessThanOrEqual(16);
  }
  const stockName = await boxOf("在庫（個）");
  expect(stockName.x + stockName.width).toBeLessThanOrEqual(Math.min(...numbers.map((box) => box.left)));
  expect((await boxOf("販売実績（累計・個）")).x).toBeGreaterThanOrEqual(Math.max(...soldNumbers.map((box) => box.right)));
  // 軸の名前は、軸に沿って縦に長く、目盛りの上の端と下の端の真ん中で、グラフの枠の中
  const middle = ((numbers.at(-1)?.top ?? 0) + (numbers[0]?.bottom ?? 0)) / 2;
  const frame = await chart.boundingBox();
  if (!frame) throw new Error("グラフがありません");
  for (const name of ["在庫（個）", "販売実績（累計・個）"]) {
    const box = await boxOf(name);
    expect(box.height).toBeGreaterThan(box.width * 2);
    expect(Math.abs(box.y + box.height / 2 - middle)).toBeLessThanOrEqual(3);
    expect(box.x).toBeGreaterThanOrEqual(frame.x);
    expect(box.x + box.width).toBeLessThanOrEqual(frame.x + frame.width + 1);
  }
});

test("T-774: 過去の発注の日が無いときも、縦軸は切りのよい数で、軸の名前は左の「在庫（個）」だけ", async ({ page }) => {
  await login(page);
  await open(page, { ...TREND, order_days: [] });
  const chart = page.getByRole("img", { name: /^名古屋栄店の歯ブラシ の在庫の推移。/ });
  await expect(chart.locator(".recharts-yAxis-tick-labels")).toHaveCount(1);
  await expect(chart.locator(".recharts-yAxis-tick-labels text")).toHaveText(["0", "20", "40", "60", "80", "100", "120"]); // 終わりの在庫は、多くて 110 個
  await expect(chart.getByText("在庫（個）", { exact: true })).toBeVisible();
  await expect(chart.getByText("販売実績（累計・個）", { exact: true })).toHaveCount(0);
});

test("T-764: 切れた次の朝に入荷が届くときは、「切れ」の名前を、点のそばに書く。「予測」とも、上の入荷の日とも重ならない", async ({ page }) => {
  await login(page);
  // 12/1 に切れ、12/2 の朝に 116 個が届く。次回発注の入荷は 12/5
  await open(page, { ...TREND, stock: 20, on_order: 116, next_orderable_delivery: "2026-12-05", forecast_daily: [30, 28, 30, 30], arrivals_daily: [0, 116, 0, 0], reorder_point_daily: [150, 120, 90, 60, 0] });
  const chart = page.getByRole("img", { name: /^名古屋栄店の歯ブラシ の在庫の推移。/ });
  const boxOf = async (text: string) => {
    const box = await chart.getByText(text, { exact: true }).boundingBox();
    if (!box) throw new Error(`${text} がありません`);
    return box;
  };
  const stockout = await boxOf("12/1 切れ");
  for (const name of ["予測", "12/5 入荷"]) {
    const other = await boxOf(name);
    const apart = stockout.x + stockout.width <= other.x || other.x + other.width <= stockout.x || stockout.y + stockout.height <= other.y || other.y + other.height <= stockout.y;
    expect(apart, name).toBe(true);
  }
  // 横軸の数字のすぐ上（グラフの下の 4 分の 1）
  const plot = await chart.locator(".recharts-cartesian-grid").boundingBox();
  expect(stockout.y).toBeGreaterThan((plot?.y ?? 0) + (plot?.height ?? 0) * 0.75);
});
