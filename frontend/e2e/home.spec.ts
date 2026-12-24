// 最初の画面のまとめ（C-18。docs/adr/0068-home-briefing.md）。月の集計は E2E の DB（backend/e2e/aggregates.sql。2026-11:
// 新宿店 売上 900・渋谷店 1,800。前の年は 600・1,500）から読む。E2E の DB には在庫がない（発注点の API は 404）ので、
// 発注点は返事を差し替える。文の組み立ての場合分けは、月の集計の返事の数を差し替えて確かめる。
import { expect, test, type Page } from "@playwright/test";
import { login, loginWithGoogle } from "./helpers";

async function loginAsManager(page: Page) {
  await page.goto("/login");
  await page.getByLabel("メールアドレス").fill(process.env.E2E_MANAGER_EMAIL ?? "");
  await page.getByLabel("パスワード").fill(process.env.E2E_PASSWORD ?? "");
  await page.getByRole("button", { name: "ログイン", exact: true }).click();
  await expect(page.getByLabel("質問を入力")).toBeVisible();
}

const row = {
  store_id: 1,
  store_name: "新宿店",
  product_id: 101,
  product_name: "洗濯洗剤",
  stock: 0,
  reorder_point: 9.5,
  shortfall: 10,
  next_delivery: "2026-12-03",
  next_orderable_delivery: "2026-12-03",
  on_order: 0,
  arrivals_daily: [] as number[],
  stockout_expected: true,
  lost_sales: 25600,
  stockout_risk: 1,
  risk_tier: "out",
  risk_from: null,
};

// 欠品中 1・切れるおそれ 高 2・中 5・低 9・それ以外 3（docs/adr/0069-stockout-terms.md）
const REORDER = { as_of: "2026-11-30", total: 20, out_of_stock: 1, high_risk: 2, medium_risk: 5, low_risk: 9, rows: [row] };

async function stubReorder(page: Page, result: object = REORDER) {
  await page.route("**/api/inventory/reorder-points**", (route) => route.fulfill({ json: result }));
}

test("T-504: 最初の画面の題に、だれの・いつまでのデータかが出る", async ({ page }) => {
  await stubReorder(page);
  await login(page);
  await expect(page.getByRole("heading", { level: 1, name: "全店舗のまとめ" })).toBeVisible();
  await expect(page.getByText("11/30 までのデータ")).toBeVisible();
});

test("T-504: 店長には、担当の店舗のまとめが出る", async ({ page }) => {
  await stubReorder(page);
  await loginAsManager(page);
  await expect(page.getByRole("heading", { level: 1, name: "新宿店のまとめ" })).toBeVisible();
});

test("T-504: 月の集計が読めないときは、まとめと指標を出さず、質問の欄と要対応は出す", async ({ page }) => {
  await stubReorder(page);
  await page.route("**/api/reports/monthly", (route) => route.fulfill({ status: 500, json: { code: "internal", message: "失敗" } }));
  await login(page);
  await expect(page.getByRole("heading", { name: "要対応" })).toBeVisible();
  await expect(page.getByLabel("質問を入力")).toBeVisible();
  await expect(page.getByRole("heading", { level: 1, name: "まとめ" })).toBeVisible();
  await expect(page.getByRole("heading", { name: /今日のまとめ/ })).toHaveCount(0);
  await expect(page.getByRole("heading", { name: "追っている指標" })).toHaveCount(0);
});

/** 月の集計の返事の、全体の数（前年比など）だけを差し替える（ほかは E2E の DB の 2026-11） */
async function stubTotals(page: Page, total: Record<string, number>) {
  await page.route("**/api/reports/monthly", async (route) => {
    const response = await route.fetch();
    const json = await response.json();
    json.total = { ...json.total, ...total };
    await route.fulfill({ response, json });
  });
}

/** 追っている指標の読み込みの返事を差し替える */
async function stubTracked(page: Page, metrics: string[]) {
  await page.route("**/api/home-metrics", (route) =>
    route.request().method() === "GET" ? route.fulfill({ json: { metrics } }) : route.fallback(),
  );
}

const digest = (page: Page) => page.getByRole("region", { name: /^今日のまとめ/ });
const NO_HIGH_RISK = { ...REORDER, high_risk: 0 };

test("T-505: 売上が 2% 以上動いたときは、客数・客単価のどちらが動いたかを添えた 1 行にする", async ({ page }) => {
  await stubReorder(page, NO_HIGH_RISK);
  await stubTotals(page, { sales_yoy: 0.967, customers_yoy: 0.966, spend_yoy: 1.002 });
  await login(page);
  await expect(digest(page).getByRole("listitem")).toHaveText([/^売上が前の年より 3\.3% 少ない。客数が減った。\s*なぜ？$/]);
  await expect(digest(page)).toContainText("11 月 の数を、前の年の 11 月 と比べています。");
});

test("T-505: 売上が動かないときは、2% 以上動いた客数・客単価だけを、1 つずつの行にする（ちょうど 2% は動いた）", async ({ page }) => {
  await stubReorder(page, NO_HIGH_RISK);
  await stubTotals(page, { sales_yoy: 1.019, customers_yoy: 1.02, spend_yoy: 0.96 });
  await login(page);
  await expect(digest(page).getByRole("listitem")).toHaveText([
    /^客数が前の年より 2\.0% 多い。\s*なぜ？$/,
    /^客単価が前の年より 4\.0% 少ない。\s*なぜ？$/,
  ]);
});

test("T-505: 追っていない指標は、動いても文にしない。何もなければ「大きく変わった指標は、ありません。」", async ({ page }) => {
  await stubReorder(page, NO_HIGH_RISK);
  await stubTracked(page, ["sales", "spend"]);
  await stubTotals(page, { sales_yoy: 1.01, customers_yoy: 1.3, spend_yoy: 0.99 });
  await login(page);
  await expect(digest(page).getByRole("listitem")).toHaveText(["大きく変わった指標は、ありません。"]);
});

test("T-506: まとめの「なぜ？」と指標を押すと、その条件の質問が入力欄に入り、送られない", async ({ page }) => {
  await stubReorder(page, NO_HIGH_RISK);
  await stubTracked(page, ["sales", "repeat"]);
  await stubTotals(page, { sales_yoy: 0.9 });
  const sent: string[] = [];
  page.on("request", (request) => {
    if (request.url().includes("/api/chat")) sent.push(request.url());
  });
  await login(page);
  const input = page.getByLabel("質問を入力");

  await digest(page).getByRole("button", { name: "なぜ？" }).click();
  await expect(input).toHaveValue("2026 年 11 月の店舗別の売上を、前年の同じ月と比べて");
  await expect(input).toBeFocused();

  await cards(page).getByRole("button", { name: "リピート率について聞く" }).click();
  await expect(input).toHaveValue("2026 年 11 月のリピート客の割合は、地域ごとにどう違う？");
  expect(sent).toEqual([]);
});

const cards = (page: Page) => page.getByRole("region", { name: "追っている指標" });
const cardNames = (page: Page) => cards(page).getByRole("listitem").locator("[data-metric-label]");

test("T-507: 追っている指標は、初めは 4 つ。足す・外すと、ログインし直しても残る。4 つのときは足せず、1 つのときは外せない", async ({ page }) => {
  await stubReorder(page, NO_HIGH_RISK);
  const email = await loginWithGoogle(page);
  await expect(cardNames(page)).toHaveText(["売上", "客数", "客単価", "切れるおそれ"]);
  const add = cards(page).getByRole("button", { name: "＋ 指標を足す" });
  await expect(add).toBeDisabled();

  // 外して、足す（足したものは後ろに並ぶ）
  await cards(page).getByRole("button", { name: "客単価を外す" }).click();
  await expect(cardNames(page)).toHaveText(["売上", "客数", "切れるおそれ"]);
  await add.click();
  await expect(page.getByRole("menuitem")).toHaveText(["客単価", "欠品率", "リピート率"]);
  await page.getByRole("menuitem", { name: "リピート率" }).click();
  await expect(cardNames(page)).toHaveText(["売上", "客数", "切れるおそれ", "リピート率"]);

  // ログインし直しても残る（この端末に覚えるのではなく、その人ごとに API が覚える）
  await page.context().clearCookies();
  await loginWithGoogle(page, email);
  await expect(cardNames(page)).toHaveText(["売上", "客数", "切れるおそれ", "リピート率"]);

  // 1 つになったら、外せない
  for (const name of ["客数", "切れるおそれ", "リピート率"]) await cards(page).getByRole("button", { name: `${name}を外す` }).click();
  await expect(cardNames(page)).toHaveText(["売上"]);
  await expect(cards(page).getByRole("button", { name: "売上を外す" })).toHaveCount(0);
});

test("T-517: 切れるおそれのカードに高・中の件数と、帯の下に高・中・低の件数が出て、高の組があれば、まとめに行が出る。どちらも押すと発注点の一覧へ", async ({ page }) => {
  await stubReorder(page); // 欠品中 1・高 2・中 5・低 9
  await stubTotals(page, { sales_yoy: 1, customers_yoy: 1, spend_yoy: 1 });
  await login(page);
  const risk = cards(page).getByRole("link", { name: "切れるおそれ（高 2・中 5・低 9）。発注点の一覧を開く" });
  await expect(risk).toContainText("高 2");
  await expect(risk).toContainText("中 5");
  await expect(risk).toContainText("高 2・中 5・低 9");
  await expect(digest(page).getByRole("listitem")).toHaveText([/^切れるおそれが高い商品が 2 件ある。\s*一覧を見る$/]);
  // 要対応にも、同じ高の数が出る（docs/adr/0069-stockout-terms.md）
  await expect(page.getByRole("region", { name: "要対応" })).toContainText("切れるおそれが高い 2 件");

  await digest(page).getByRole("link", { name: "一覧を見る" }).click();
  await expect(page).toHaveURL(/\/reports#stock-reorder$/);
  await page.goto("/");
  await risk.click();
  await expect(page).toHaveURL(/\/reports#stock-reorder$/);
});

test("T-517: 足す指標の一覧でも、名前は「切れるおそれ」", async ({ page }) => {
  await stubReorder(page, NO_HIGH_RISK);
  await stubTracked(page, ["sales"]);
  await login(page);
  await cards(page).getByRole("button", { name: "＋ 指標を足す" }).click();
  await expect(page.getByRole("menuitem")).toHaveText(["客数", "客単価", "切れるおそれ", "欠品率", "リピート率"]);
});

test("T-511: 本文の欄が 1600px 以上のときは、左右 48px を残した全幅の 3 列（左に質問の欄とまとめ、中に追っている指標、右に要対応）", async ({ page }) => {
  await page.setViewportSize({ width: 1920, height: 1080 }); // 左の欄を開いたままで、本文の欄は 1600px を超える
  await stubReorder(page);
  await login(page);
  const tracked = page.getByRole("region", { name: "追っている指標", exact: true });
  await expect(tracked.getByRole("listitem")).toHaveCount(4);
  await expect(page.getByRole("heading", { name: "要対応" })).toBeVisible();
  const box = async (locator: ReturnType<Page["locator"]>) => (await locator.boundingBox())!;
  const [column, title, form, metrics, aside, summary] = [
    await box(page.locator(".column")),
    await box(page.getByRole("heading", { level: 1 })),
    await box(page.locator("form.composer")),
    await box(tracked),
    await box(page.locator("aside.home-aside")),
    await box(digest(page)),
  ];
  // 左・中・右の順に並び、中と右は、質問の欄と同じ高さから始まる
  expect(form.x + form.width).toBeLessThanOrEqual(metrics.x);
  expect(summary.x + summary.width).toBeLessThanOrEqual(metrics.x);
  expect(metrics.x + metrics.width).toBeLessThanOrEqual(aside.x);
  expect(Math.abs(metrics.y - form.y)).toBeLessThan(40);
  expect(Math.abs(aside.y - form.y)).toBeLessThan(40);
  // 全幅: 左右の端は、本文の欄から 48px（左の端は、題の文字の前の余白の分だけ内側）
  expect(Math.round(column.x + column.width - (aside.x + aside.width))).toBe(48);
  expect(form.x - column.x).toBeLessThanOrEqual(52);
  // 題の上の空きを詰める（2 列のときは約 110px）
  expect(title.y).toBeLessThan(70);
  // 指標は縦に並ぶ
  const lefts = await tracked.getByRole("listitem").evaluateAll((items) => new Set(items.map((item) => Math.round(item.getBoundingClientRect().left))).size);
  expect(lefts).toBe(1);
});
