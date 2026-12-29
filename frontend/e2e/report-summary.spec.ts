// レポートの要点（docs/adr/0044-report-summary-line.md）。文は、API が返した数から、画面が決まった型で組む。AI は呼ばない。
// 画面のテストのデータは backend/e2e/aggregates.sql（2026-11: 新宿店 売上 900・渋谷店 1,800。前の年は 600・1,500）。
import { expect, test, type Page } from "@playwright/test";
import type { MonthlyReport } from "../lib/api";
import { reportQuestion, reportSummary } from "../lib/report-summary";
import { login } from "./helpers";

type Figures = MonthlyReport["total"];

const figures = (given: Partial<Figures> = {}): Figures => ({
  sales: 0,
  units: 0,
  customers: 0,
  month_end_stock: 0,
  received: 0,
  stockout_item_days: 0,
  item_days: 0,
  visits: 0,
  visiting_members: 0,
  repeat_members: 0,
  member_amount: 0,
  ...given,
});

const store = (id: number, name: string, given: Partial<Figures> = {}) => ({ store_id: id, store_name: name, figures: figures(given) });

// 本部が全店舗を見ているときの返事。選べる店舗は 2 つ以上
const report = (given: Partial<MonthlyReport> = {}): MonthlyReport => ({
  month: "2026-11",
  months: ["2026-11"],
  period: { from: "2026-11-01", to: "2026-11-30" },
  compare_period: { from: "2025-11-01", to: "2025-11-30" },
  choices: [
    { store_id: 1, store_name: "新宿店" },
    { store_id: 2, store_name: "渋谷店" },
  ],
  total: figures(),
  stores: [],
  regions: [],
  trend: [],
  hours: [],
  product_count: 0,
  category_count: 0,
  classes: [],
  top_products: [],
  categories: [],
  stockouts: [],
  ...given,
});

// 渋谷店を選んだときの返事
const shibuya = report({
  scope: { store_id: 2, store_name: "渋谷店" },
  total: figures({ sales_yoy: 1.2, customers_yoy: 1.2, spend_yoy: 1, stockout_rate: 0.0264, repeat_rate: 0.5 }),
  stores: [store(2, "渋谷店", { sales_yoy: 1.2, stockout_rate: 0.0264, repeat_rate: 0.5 })],
});

test("T-298: 売上の要点は、前年比と、伸びがいちばん大きい店舗・小さい店舗", () => {
  const all = report({
    total: figures({ sales_yoy: 1.039 }),
    stores: [store(1, "新宿店", { sales_yoy: 1.026 }), store(5, "難波店", { sales_yoy: 1.074 }), store(10, "熊本店", { sales_yoy: 1.023 })],
  });
  expect(reportSummary("sales", all)).toBe("売上は前年より 3.9% 増。伸びが大きいのは難波店（+7.4%）、小さいのは熊本店（+2.3%）。");

  // 減ったときと、丸めて 0 のとき
  expect(reportSummary("sales", report({ total: figures({ sales_yoy: 0.95 }) }))).toBe("売上は前年より 5.0% 減。");
  expect(reportSummary("sales", report({ total: figures({ sales_yoy: 1.0001 }) }))).toBe("売上は前年と同じ（±0.0%）。");

  // 同じ値が並ぶときは、店舗の番号が小さい方
  const tie = report({
    total: figures({ sales_yoy: 1.035 }),
    stores: [store(1, "新宿店", { sales_yoy: 1.05 }), store(2, "渋谷店", { sales_yoy: 1.05 }), store(3, "梅田店", { sales_yoy: 1.02 }), store(4, "難波店", { sales_yoy: 1.02 })],
  });
  expect(reportSummary("sales", tie)).toBe("売上は前年より 3.5% 増。伸びが大きいのは新宿店（+5.0%）、小さいのは梅田店（+2.0%）。");

  // 前年比のある店舗が 1 つだけなら、比べる句は出さない
  const single = report({ total: figures({ sales_yoy: 1.5 }), stores: [store(1, "新宿店", { sales_yoy: 1.5 }), store(2, "渋谷店")] });
  expect(reportSummary("sales", single)).toBe("売上は前年より 50.0% 増。");

  // 店舗を 1 つ選んだとき（店長も同じ形）は、店舗を比べず、客数と客単価の前年比を出す
  expect(reportSummary("sales", shibuya)).toBe("売上は前年より 20.0% 増。客数は +20.0%、客単価は ±0.0%。");

  // 前の年のデータがない月は、要点を出さない
  expect(reportSummary("sales", report({ stores: [store(1, "新宿店"), store(2, "渋谷店")] }))).toBeNull();
});

test("T-299: 商品・在庫・会員の来店の要点は、決まった型で、要る数がない句は省く", () => {
  const products = report({
    classes: [
      { class: "A", products: 46, sales: 700, sales_share: 0.7 },
      { class: "B", products: 44, sales: 200, sales_share: 0.2 },
      { class: "C", products: 110, sales: 100, sales_share: 0.1 },
    ],
    stockouts: [
      { product_id: 101, product_name: "牛乳 1L", category_name: "飲料", stockout_days: 12, item_days: 300 },
      { product_id: 102, product_name: "緑茶 500ml", category_name: "飲料", stockout_days: 3, item_days: 300 },
    ],
  });
  expect(reportSummary("products", products)).toBe("売上の 70.0% を、A ランクの 46 商品が占める。欠品が多いのは牛乳 1L（12 日）。");
  // 欠品がなければ、その句を省く。商品の集計がなければ、要点を出さない
  expect(reportSummary("products", report({ classes: products.classes }))).toBe("売上の 70.0% を、A ランクの 46 商品が占める。");
  expect(reportSummary("products", report())).toBeNull();

  const stock = report({
    total: figures({ stockout_rate: 0.0237 }),
    stores: [store(1, "新宿店", { stockout_rate: 0.0291 }), store(2, "渋谷店", { stockout_rate: 0.02 }), store(3, "梅田店", { stockout_rate: 0.0291 })],
  });
  expect(reportSummary("stock", stock)).toBe("欠品率は 2.37%。高いのは新宿店（2.91%）。");
  expect(reportSummary("stock", shibuya)).toBe("欠品率は 2.64%。");
  expect(reportSummary("stock", report())).toBeNull();

  const members = report({
    total: figures({ repeat_rate: 0.623 }),
    stores: [store(1, "新宿店", { repeat_rate: 0.65 }), store(2, "渋谷店", { repeat_rate: 0.6 }), store(8, "豊田店", { repeat_rate: 0.581 })],
  });
  expect(reportSummary("members", members)).toBe("リピート率は 62.3%。高いのは新宿店（65.0%）、低いのは豊田店（58.1%）。");
  expect(reportSummary("members", shibuya)).toBe("リピート率は 50.0%。");
});

test("T-300: 「くわしく質問する」の質問文は、ページと月で決まる（店舗を選んでいれば、店舗も入る）", () => {
  expect(reportQuestion("sales", report())).toBe("2026 年 11 月の店舗別の売上を、前年の同じ月と比べて");
  expect(reportQuestion("sales", shibuya)).toBe("2026 年 11 月の渋谷店の売上を、前年の同じ月と比べて");
  expect(reportQuestion("products", report())).toBe("2026 年 11 月の売れ筋と死に筋の上位 10 件を教えて");
  expect(reportQuestion("stock", report())).toBe("2026 年 11 月に欠品が多い商品を教えて");
  expect(reportQuestion("members", report())).toBe("2026 年 11 月のリピート客の割合は、地域ごとにどう違う？");
  // 1 店舗だけのとき（店長も同じ形）は、4 つとも店舗の名前が入る。地域ごとのリピート率は出せないので、客数と客単価にする（docs/adr/0084-verified-questions.md）
  expect(reportQuestion("products", shibuya)).toBe("2026 年 11 月の渋谷店の売れ筋と死に筋の上位 10 件を教えて");
  expect(reportQuestion("stock", shibuya)).toBe("2026 年 11 月に渋谷店で欠品が多い商品を教えて");
  expect(reportQuestion("members", shibuya)).toBe("2026 年 11 月の渋谷店の客数と客単価を教えて");
});

async function loginAsManager(page: Page) {
  await page.goto("/login");
  await page.getByLabel("メールアドレス").fill(process.env.E2E_MANAGER_EMAIL ?? "");
  await page.getByLabel("パスワード").fill(process.env.E2E_PASSWORD ?? "");
  await page.getByRole("button", { name: "ログイン", exact: true }).click();
  await expect(page.getByLabel("質問を入力")).toBeVisible();
}

async function openView(page: Page, view: string) {
  await page.getByRole("navigation", { name: "レポート" }).getByRole("link", { name: view }).click();
  await expect(page.getByRole("heading", { level: 1, name: `月次レポート › ${view}`, exact: true })).toBeVisible();
}

const summary = (page: Page) => page.locator("[data-summary]");

test("T-301: 各ページの指標の上に、要点が 1 行出る", async ({ page }) => {
  await login(page);
  await openView(page, "売上");
  await expect(summary(page)).toContainText("売上は前年より 28.6% 増。伸びが大きいのは新宿店（+50.0%）、小さいのは渋谷店（+20.0%）。");
  // 要点は、指標より上にある
  const line = await summary(page).boundingBox();
  const kpi = await page.locator('[data-kpi="sales"]').boundingBox();
  expect(line!.y + line!.height).toBeLessThanOrEqual(kpi!.y);

  await openView(page, "商品");
  await expect(summary(page)).toContainText("売上の 55.6% を、A ランクの 1 商品が占める。欠品が多いのは牛乳 1L（2 日）。");
  await openView(page, "在庫");
  await expect(summary(page)).toContainText("欠品率は 37.50%。高いのは渋谷店（50.00%）。");
  await openView(page, "会員の来店");
  await expect(summary(page)).toContainText("リピート率は 60.0%。高いのは新宿店（66.7%）、低いのは渋谷店（50.0%）。");

  // 店舗を選ぶと、ほかの店舗と比べる句は出ない
  await openView(page, "売上");
  await page.getByRole("combobox", { name: "店舗", exact: true }).selectOption({ label: "渋谷店" });
  await expect(summary(page)).toContainText("売上は前年より 20.0% 増。客数は +20.0%、客単価は ±0.0%。");
  await expect(summary(page)).not.toContainText("新宿店");

  // 前の年のデータがない月は、売上の要点を出さない
  await page.getByRole("combobox", { name: "店舗", exact: true }).selectOption({ label: "全店舗" });
  await page.getByRole("combobox", { name: "月", exact: true }).selectOption({ label: "2026 年 10 月" });
  await expect(page.getByText("2026 年 10 月・全店舗（2 店舗）")).toBeVisible();
  await expect(summary(page)).toHaveCount(0);
});

test("T-301: 店長の要点に、ほかの店舗の名前は出ない", async ({ page }) => {
  await loginAsManager(page);
  await openView(page, "売上");
  await expect(summary(page)).toContainText("売上は前年より 50.0% 増。客数は +50.0%、客単価は ±0.0%。");
  await expect(summary(page)).not.toContainText("渋谷店");
  await openView(page, "在庫");
  await expect(summary(page)).toContainText("欠品率は 25.00%。");
  await expect(summary(page)).not.toContainText("渋谷店");
  await openView(page, "会員の来店");
  await expect(summary(page)).toContainText("リピート率は 66.7%。");
  await expect(summary(page)).not.toContainText("渋谷店");
});

test("T-302: 「くわしく質問する」を押すと、質問文が入力欄に入り、送られない", async ({ page }) => {
  const question = "2026 年 11 月の店舗別の売上を、前年の同じ月と比べて";
  await login(page);
  await openView(page, "売上");
  // 質問を送る要求（文章の質問とガイド）を数える
  let sent = 0;
  page.on("request", (request) => {
    if (request.method() === "POST" && /\/api\/(chat|guide)$/.test(new URL(request.url()).pathname)) sent += 1;
  });
  await summary(page).getByRole("link", { name: "くわしく質問する" }).click();
  await expect(page.getByLabel("質問を入力")).toHaveValue(question);
  await expect(page.getByRole("button", { name: "送信" })).toBeEnabled();
  // 入力欄に入っただけで、送られていない
  await page.waitForLoadState("networkidle");
  expect(sent).toBe(0);
  // 利用者が送ると、要求が 1 回出る（数え方が効いていることの確かめ）
  await page.getByRole("button", { name: "送信" }).click();
  await expect.poll(() => sent).toBe(1);

  // 入力欄の上限（500 字）を超える分は、切る
  await page.goto(`/?q=${encodeURIComponent("あ".repeat(600))}`);
  await expect(page.getByLabel("質問を入力")).toHaveValue("あ".repeat(500));
});
