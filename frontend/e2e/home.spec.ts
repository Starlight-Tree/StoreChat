// 最初の画面のまとめ（C-18。docs/adr/0068-home-briefing.md、並びは docs/adr/0070-home-grid.md）。月の集計は E2E の DB（backend/e2e/aggregates.sql。2026-11:
// 新宿店 売上 900・渋谷店 1,800。前の年は 600・1,500）から読む。E2E の DB には在庫がない（発注点の API は 404）ので、
// 発注点は返事を差し替える。文の組み立ての場合分けは、月の集計の返事の数を差し替えて確かめる。
import { expect, test, type Page } from "@playwright/test";
import { ask, expectNoViolations, guideIcon, login, loginWithGoogle } from "./helpers";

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

// 欠品中 1・欠品リスク 高 2・中 5・低 9・それ以外 3（docs/adr/0069-stockout-terms.md）
/** 欠品リスクが高い組の行。発注の期限が付く（docs/adr/0082-home-priority-items.md） */
const risky = (productId: number, product: string, storeId: number, store: string, stock: number, lost: number, orderBy: string) => ({
  ...row, store_id: storeId, store_name: store, product_id: productId, product_name: product, stock, lost_sales: lost,
  stockout_risk: 0.9, risk_tier: "high", risk_from: "2026-12-01", order_by: orderBy,
});
const TOP = [
  risky(40, "歯ブラシ", 5, "名古屋栄店", 8, 9360, "2026-12-02"),
  risky(13, "クリームチーズ（プレミアム）", 6, "難波店", 4, 5544, "2026-12-01"),
  risky(12, "有塩バター（プレミアム）", 1, "新宿店", 20, 5292, "2026-12-03"),
];
const REORDER = { as_of: "2026-11-30", total: 20, out_of_stock: 1, high_risk: 2, medium_risk: 5, low_risk: 9, rows: [row], top_risk: TOP.slice(0, 2), top_out: [row] };
// 本番と同じ大きさの件数。「高」は 60 件で、返すのは上から 3 件
const SIXTY = { ...REORDER, total: 756, out_of_stock: 48, high_risk: 60, medium_risk: 201, low_risk: 447, top_risk: TOP };

async function stubReorder(page: Page, result: object = REORDER) {
  await page.route("**/api/inventory/reorder-points**", (route) => route.fulfill({ json: result }));
}

test("T-504: 最初の画面の題に、だれの・いつのデータかが出る。まとめのカードは、見出しを見せず、結論の文から始まる", async ({ page }) => {
  await stubReorder(page);
  await login(page);
  await expect(page.getByRole("heading", { level: 1, name: "ほしのきマート 全店舗", exact: true })).toBeVisible();
  await expect(page.locator(".home-title")).toHaveText(/^ほしのきマート 全店舗\s*食品スーパー 2 店舗\s*11\/30 時点$/);
  // 「まとめ 11 月」は、読み上げの見出しとしてだけ残す
  expect((await box(digest(page).getByRole("heading", { level: 2, name: "まとめ 11 月", exact: true }))).width).toBeLessThanOrEqual(1);
});

test("T-504: 店長には、担当の店舗のまとめが出る", async ({ page }) => {
  await stubReorder(page);
  await loginAsManager(page);
  await expect(page.getByRole("heading", { level: 1, name: "ほしのきマート 新宿店", exact: true })).toBeVisible();
  await expect(page.locator(".home-title")).toHaveText(/^ほしのきマート 新宿店\s*食品スーパー\s*11\/30 時点$/);
});

test("T-504: 月の集計が読めないときは、まとめと指標を出さず、質問の欄と要対応は出す", async ({ page }) => {
  await stubReorder(page);
  await page.route("**/api/reports/monthly", (route) => route.fulfill({ status: 500, json: { code: "internal", message: "失敗" } }));
  await login(page);
  await expect(page.getByRole("heading", { name: "要対応" })).toBeVisible();
  await expect(page.getByLabel("質問を入力")).toBeVisible();
  await expect(page.getByRole("heading", { level: 1, name: "まとめ" })).toBeVisible();
  await expect(page.getByRole("heading", { level: 2, name: /^まとめ/ })).toHaveCount(0);
  await expect(page.getByRole("heading", { name: "ホームの指標" })).toHaveCount(0);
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
    route.request().method() === "GET" ? route.fulfill({ json: { metrics } }) : route.fulfill({ status: 204 }),
  );
}

const digest = (page: Page) => page.getByRole("region", { name: "まとめ 11 月", exact: true });
/** 画面の色（枠の灰色・標準の文字色・リンクの青）を、今の配色の値で読む */
const tones = (page: Page) =>
  page.evaluate(() => {
    const read = (name: string) => {
      const probe = document.body.appendChild(document.createElement("i"));
      probe.style.color = `var(${name})`;
      const color = getComputedStyle(probe).color;
      probe.remove();
      return color;
    };
    return { gray: read("--border"), plain: read("--foreground"), blue: read("--primary") };
  });
/** まとめの行。在庫の行の中にも一覧（商品の行）があるので、外側の行だけを数える */
const lines = (page: Page) => digest(page).locator(":scope > ul > li");
const NO_HIGH_RISK = { ...REORDER, high_risk: 0, top_risk: [] };

test("T-505: 売上が 2% 以上動いたときは、客数と客単価の前年比を添えた 1 行にする", async ({ page }) => {
  await stubReorder(page, NO_HIGH_RISK);
  await stubTotals(page, { sales_yoy: 0.967, customers_yoy: 0.966, spend_yoy: 1.002 });
  await login(page);
  await expect(digest(page).getByRole("listitem")).toHaveText([
    /^11 月の売上は前年より 3\.3% 減\s*客数\s*3\.4% 減\s*客単価\s*0\.2% 増\s*なぜ？\s*どの店舗で？\s*どのカテゴリで？\s*どの時間帯で？\s*月別の推移は？\s*売れ筋と死に筋は？\s*欠品が多い商品は？\s*牛乳はこれからどのくらい売れる？$/,
  ]);
});

test("T-505: 売上が動かないときは、2% 以上動いた客数・客単価だけを、1 つずつの行にする（ちょうど 2% は動いた）", async ({ page }) => {
  await stubReorder(page, NO_HIGH_RISK);
  await stubTotals(page, { sales_yoy: 1.019, customers_yoy: 1.02, spend_yoy: 0.96 });
  await login(page);
  await expect(digest(page).getByRole("listitem")).toHaveText([
    /^11 月の客数は前年より 2\.0% 増\s*どの店舗で？\s*どのカテゴリで？\s*どの時間帯で？\s*月別の推移は？\s*売れ筋と死に筋は？\s*欠品が多い商品は？\s*牛乳はこれからどのくらい売れる？$/,
    /^11 月の客単価は前年より 4\.0% 減$/,
  ]);
});

test("T-505: 追っていない指標は、動いても文にしない。何もなければ「11 月は、大きく変わった指標がありません。」", async ({ page }) => {
  await stubReorder(page, NO_HIGH_RISK);
  await stubTracked(page, ["sales", "spend"]);
  await stubTotals(page, { sales_yoy: 1.01, customers_yoy: 1.3, spend_yoy: 0.99 });
  await login(page);
  await expect(digest(page).getByRole("listitem")).toHaveText(["11 月は、大きく変わった指標がありません。"]);
});

test("T-506: 線の無い指標を押すと、その条件の質問が入力欄に入り、送られない", async ({ page }) => {
  await stubReorder(page, NO_HIGH_RISK);
  await stubTracked(page, ["sales", "repeat"]);
  await stubTotals(page, { sales_yoy: 0.9 });
  const sent: string[] = [];
  page.on("request", (request) => {
    if (request.url().includes("/api/chat")) sent.push(request.url());
  });
  await login(page);
  const input = page.getByLabel("質問を入力");

  await cards(page).getByRole("button", { name: "リピート率について聞く" }).click();
  await expect(input).toHaveValue("2026 年 11 月のリピート客の割合は、地域ごとにどう違う？");
  expect(sent).toEqual([]);
});

const cards = (page: Page) => page.getByRole("region", { name: "ホームの指標", exact: true });
const cardNames = (page: Page) => cards(page).getByRole("listitem").locator("[data-metric-label]");

/** カードの鉛筆を押して、指標を入れ替える */
async function swap(page: Page, from: string, to: string) {
  await cards(page).getByRole("button", { name: `${from}を入れ替える` }).click();
  await page.getByRole("dialog", { name: `${from}と入れ替える指標` }).getByRole("button", { name: to, exact: true }).click();
}

test("T-507: ホームの指標は、初めは 4 つ。鉛筆で、その場所のまま入れ替えると、ログインし直しても残る", async ({ page }) => {
  await stubReorder(page, NO_HIGH_RISK);
  const email = await loginWithGoogle(page);
  await expect(cardNames(page)).toHaveText(["売上", "客数", "客単価", "欠品リスク"]);
  // いつの数字かは、カードの名前に書く。まとめの見出しは、画面に出さない
  for (const name of ["11 月の売上", "11 月の客数", "11 月の客単価"]) await expect(cards(page).getByText(name, { exact: true })).toBeVisible();
  await expect(page.getByText("追っている指標")).toHaveCount(0);
  // 4 つのときは、足すボタンも、外すボタンも無い
  await expect(cards(page).getByRole("button", { name: /指標を足す|を外す/ })).toHaveCount(0);

  // 鉛筆は、グラフに出している指標にいつも見える。カードを押すと、そのカードに移る
  const pencil = (name: string) => cards(page).getByRole("button", { name: `${name}を入れ替える` });
  await expect(pencil("売上")).toHaveCSS("opacity", "1");
  await expect(pencil("客数")).toHaveCSS("opacity", "0");
  await cards(page).getByRole("button", { name: "客数をグラフに出す" }).click();
  await page.mouse.move(0, 0);
  await expect(pencil("客数")).toHaveCSS("opacity", "1");
  await expect(pencil("売上")).toHaveCSS("opacity", "0");

  // 出していない指標から選ぶ。Escape で、替えずに閉じる
  await pencil("客単価").click();
  const choices = page.getByRole("dialog", { name: "客単価と入れ替える指標" });
  await expect(choices.getByRole("button")).toHaveText(["欠品率", "リピート率"]);
  await page.keyboard.press("Escape");
  await expect(choices).toHaveCount(0);
  await swap(page, "客単価", "リピート率");
  await expect(cardNames(page)).toHaveText(["売上", "客数", "リピート率", "欠品リスク"]);
  await expect(cards(page).getByText("11 月のリピート率", { exact: true })).toBeVisible();
  // 押した鉛筆が消えても、キーボードの位置を見失わない
  await expect(cards(page).getByRole("button", { name: "リピート率について聞く" })).toBeFocused();

  // ログインし直しても残る（この端末に覚えるのではなく、その人ごとに API が覚える）
  await page.context().clearCookies();
  await loginWithGoogle(page, email);
  await expect(cardNames(page)).toHaveText(["売上", "客数", "リピート率", "欠品リスク"]);
});

test("T-507: 前に外して 4 つより少ない人には、空いた枠に「＋ 指標を足す」が出る。4 つになると消える", async ({ page }) => {
  await stubReorder(page, NO_HIGH_RISK);
  await stubTracked(page, ["sales", "customers", "risk"]);
  await login(page);
  const add = cards(page).getByRole("button", { name: "＋ 指標を足す" });
  await add.click();
  await page.getByRole("dialog", { name: "足す指標" }).getByRole("button", { name: "リピート率", exact: true }).click();
  await expect(cardNames(page)).toHaveText(["売上", "客数", "欠品リスク", "リピート率"]);
  await expect(add).toHaveCount(0);
});

test("T-525: 指標の読み直しの返事より先に指標を入れ替えると、あとから届いた返事で元に戻らない", async ({ page }) => {
  await stubReorder(page, NO_HIGH_RISK);
  let hold = false;
  let release = () => {};
  const released = new Promise<void>((resolve) => (release = resolve));
  await page.route("**/api/home-metrics", async (route) => {
    if (route.request().method() !== "GET") return route.fulfill({ status: 204 });
    if (hold) await released;
    // 画面が読み込みを中断していれば、返事は渡せない
    await route.fulfill({ json: { metrics: ["sales", "customers", "spend", "risk"] } }).catch(() => {});
  });
  await login(page);
  await expect(cardNames(page)).toHaveText(["売上", "客数", "客単価", "欠品リスク"]);
  await ask(page, "月別の店舗売上を見せて");
  await expect(page.locator(".exchange .answer")).toBeVisible();

  hold = true;
  const reading = page.waitForRequest((request) => request.url().endsWith("/api/home-metrics") && request.method() === "GET");
  await page.getByRole("button", { name: "新しいセッション" }).click();
  const request = await reading;
  await swap(page, "客数", "リピート率");
  await expect(cardNames(page)).toHaveText(["売上", "リピート率", "客単価", "欠品リスク"]);

  release();
  await request.response().catch(() => null);
  // 返事が画面に反映されるだけの間をおいて、変わらないことを見る
  await page.waitForTimeout(300);
  await expect(cardNames(page)).toHaveText(["売上", "リピート率", "客単価", "欠品リスク"]);
});

test("T-517: 欠品リスクのカードに高・中の件数と、帯の下に高・中・低の件数が出る。押すと発注点の一覧へ", async ({ page }) => {
  await stubReorder(page); // 欠品中 1・高 2・中 5・低 9
  await stubTotals(page, { sales_yoy: 1, customers_yoy: 1, spend_yoy: 1 });
  await login(page);
  const risk = cards(page).getByRole("link", { name: "欠品リスク 11/30 の在庫から 高 2・中 5・低 9。発注点の一覧を開く" });
  await expect(risk).toContainText("高 2");
  await expect(risk).toContainText("中 5");
  await expect(risk).toContainText("高 2・中 5・低 9");
  await risk.click();
  await expect(page).toHaveURL(/\/reports#stock-reorder$/);
});

test("T-517: 足す指標の一覧でも、名前は「欠品リスク」", async ({ page }) => {
  await stubReorder(page, NO_HIGH_RISK);
  await stubTracked(page, ["sales"]);
  await login(page);
  await cards(page).getByRole("button", { name: "＋ 指標を足す" }).click();
  await expect(page.getByRole("dialog", { name: "足す指標" }).getByRole("button")).toHaveText(["客数", "客単価", "欠品リスク", "欠品率", "リピート率"]);
});

const trend = (page: Page, metric: string) => page.getByRole("region", { name: `${metric}の推移`, exact: true });
const lead = (page: Page) => cards(page).locator(".home-metric-lead");
const box = async (locator: ReturnType<Page["locator"]>) => (await locator.boundingBox())!;

test("T-511: 本文の欄が 1280px 以上のときは、左右 48px を残した全幅（中身は 1920px まで）で、題は右上のガイドのアイコンと同じ高さに出る", async ({ page }) => {
  await page.setViewportSize({ width: 1920, height: 1080 });
  await stubReorder(page);
  await login(page);
  await expect(page.getByRole("heading", { name: "要対応" })).toBeVisible();
  const [column, title, card, aside] = [
    await box(page.locator(".column")),
    await box(page.getByRole("heading", { level: 1 })),
    await box(page.locator(".home-card")),
    await box(page.locator("aside.home-aside")),
  ];
  expect(Math.round(card.x - column.x)).toBe(48);
  expect(Math.round(column.x + column.width - (aside.x + aside.width))).toBe(48);
  const icon = await box(guideIcon(page));
  expect(Math.abs(title.y + title.height / 2 - (icon.y + icon.height / 2))).toBeLessThan(4);

  await page.setViewportSize({ width: 2560, height: 1080 });
  const [wideCard, wideAside] = [await box(page.locator(".home-card")), await box(page.locator("aside.home-aside"))];
  expect(wideAside.x + wideAside.width - wideCard.x).toBeLessThanOrEqual(1920);
});

test("T-518: 区画の並びは、本文の欄の幅で替わる（1280px 以上は格子、880px 以上はカードが全幅、それより狭いと 1 列）", async ({ page }) => {
  await stubReorder(page);
  await page.setViewportSize({ width: 1920, height: 1080 });
  await login(page);
  await expect(page.getByRole("heading", { name: "要対応" })).toBeVisible();
  type Box = Awaited<ReturnType<typeof box>>;
  const metrics = async () => (await Promise.all((await cards(page).getByRole("listitem").all()).map(box))) as [Box, Box, Box, ...Box[]]; // 見えている指標だけ
  const areas = async () => ({
    column: await box(page.locator(".column")),
    card: await box(page.locator(".home-card")),
    chart: await box(trend(page, "売上")),
    aside: await box(page.locator("aside.home-aside")),
    ranking: await box(page.getByRole("region", { name: "店舗別の売上", exact: true })),
  });
  const rightOf = (a: Box, b: Box) => expect(a.x).toBeGreaterThanOrEqual(b.x + b.width);
  const below = (a: Box, b: Box) => expect(a.y).toBeGreaterThanOrEqual(b.y + b.height);
  const near = (a: number, b: number) => expect(Math.abs(a - b)).toBeLessThan(4);

  // 格子: カードの右に大きい指標（推移のグラフ。同じ幅で、上の端もそろう）、その下に残りの指標 3 つが横に並ぶ
  const wide = await areas();
  expect(wide.column.width).toBeGreaterThanOrEqual(1280);
  const small = await metrics();
  expect(small).toHaveLength(3);
  rightOf(wide.chart, wide.card);
  near(wide.chart.width, wide.card.width);
  near(wide.chart.y, wide.card.y);
  for (const item of small) {
    rightOf(item, wide.card);
    below(item, wide.chart);
    near(item.y, small[0].y);
    near(item.width, small[0].width);
  }
  near(small[0].y + small[0].height, wide.card.y + wide.card.height);
  below(wide.ranking, wide.card);
  rightOf(wide.aside, wide.ranking);
  near(wide.aside.y, wide.ranking.y);
  expect(wide.ranking.width).toBeGreaterThan(wide.aside.width * 1.8);

  // カードが全幅で、指標は同じ大きさで横 1 列。その下は同じ
  await page.setViewportSize({ width: 1440, height: 900 });
  const middle = await areas();
  expect(middle.column.width).toBeGreaterThanOrEqual(880);
  expect(middle.column.width).toBeLessThan(1280);
  near(middle.card.x + middle.card.width, middle.aside.x + middle.aside.width);
  const row = await metrics();
  expect(row).toHaveLength(4);
  for (const item of row) {
    below(item, middle.card);
    near(item.y, row[0].y);
    near(item.width, row[0].width);
  }
  below(middle.chart, row[0]);
  rightOf(middle.aside, middle.chart);
  below(middle.ranking, middle.chart);
  near(middle.ranking.width, middle.card.width);

  // 1 列。指標は 2 列
  await page.setViewportSize({ width: 1100, height: 900 });
  const narrow = await areas();
  expect(narrow.column.width).toBeLessThan(880);
  const two = await metrics();
  expect(two).toHaveLength(4);
  below(two[0], narrow.card);
  near(two[1].y, two[0].y);
  below(two[2], two[0]);
  below(narrow.chart, two[2]);
  below(narrow.aside, narrow.chart);
  below(narrow.ranking, narrow.aside);
});

/** 区画が重ならない（縦か横のどちらかで離れている） */
const apart = async (a: ReturnType<Page["locator"]>, b: ReturnType<Page["locator"]>) => {
  const [one, other] = [await box(a), await box(b)];
  expect(one.x >= other.x + other.width || other.x >= one.x + one.width || one.y >= other.y + other.height || other.y >= one.y + one.height).toBe(true);
};

test("T-745: 要対応が無いとき、推移のグラフは、1280px 以上ではカードの右のまま、880px 以上では全幅になり、カードに重ならない", async ({ page }) => {
  await stubReorder(page, { ...REORDER, total: 0, out_of_stock: 0, high_risk: 0, medium_risk: 0, low_risk: 0, rows: [], top_risk: [], top_out: [] });
  await page.setViewportSize({ width: 1920, height: 1080 });
  await login(page);
  const [card, chart, ranking] = [page.locator(".home-card"), trend(page, "売上"), page.getByRole("region", { name: "店舗別の売上", exact: true })];
  await expect(chart).toBeVisible();
  await expect(page.locator("aside.home-aside")).toHaveCount(0);
  await apart(chart, card);
  await apart(chart, ranking);
  const wide = { card: await box(card), chart: await box(chart) };
  expect(wide.chart.x).toBeGreaterThanOrEqual(wide.card.x + wide.card.width);
  expect(Math.abs(wide.chart.width - wide.card.width)).toBeLessThan(4);
  expect(Math.abs(wide.chart.y - wide.card.y)).toBeLessThan(4);

  await page.setViewportSize({ width: 1440, height: 900 });
  await apart(chart, card);
  expect(Math.abs((await box(chart)).width - (await box(card)).width)).toBeLessThan(4);
});

test("T-746: 推移のグラフが無いとき、要対応は、1280px 以上では店舗別の売上の右のまま、880px 以上では全幅になり、店舗別の売上に重ならない", async ({ page }) => {
  await stubReorder(page);
  await stubTracked(page, ["risk", "repeat"]);
  await page.setViewportSize({ width: 1920, height: 1080 });
  await login(page);
  const [card, aside, ranking] = [page.locator(".home-card"), page.locator("aside.home-aside"), page.getByRole("region", { name: "店舗別の売上", exact: true })];
  await expect(aside).toBeVisible();
  await expect(ranking).toBeVisible();
  await expect(page.locator(".home-trend")).toHaveCount(0);
  await apart(aside, ranking);
  const wide = { aside: await box(aside), ranking: await box(ranking) };
  expect(wide.aside.x).toBeGreaterThanOrEqual(wide.ranking.x + wide.ranking.width);
  expect(Math.abs(wide.aside.y - wide.ranking.y)).toBeLessThan(4);

  await page.setViewportSize({ width: 1440, height: 900 });
  await apart(aside, ranking);
  expect(Math.abs((await box(aside)).width - (await box(card)).width)).toBeLessThan(4);
});

test("T-746: 月の集計が読めないときは、1280px 以上でも、要対応は全幅", async ({ page }) => {
  await stubReorder(page);
  await page.route("**/api/reports/monthly", (route) => route.fulfill({ status: 500, json: { code: "internal", message: "失敗" } }));
  await page.setViewportSize({ width: 1920, height: 1080 });
  await login(page);
  const [card, aside] = [page.locator(".home-card"), page.locator("aside.home-aside")];
  await expect(aside).toBeVisible();
  await apart(aside, card);
  expect(Math.abs((await box(aside)).width - (await box(card)).width)).toBeLessThan(4);
});

// 前の年の値は、前年比と同じ範囲の、全体の数から出す。推移（trend）の前の年の数は、閉店した店舗も入るので使わない（ここでは E2E の DB の 2,100 のまま）
const TOTAL = { sales: 128620000, customers: 92577, spend: 1389, sales_last_year: 132990000, customers_last_year: 95880, spend_last_year: 1387 };

test("T-519: まとめの売上の行に、客数と客単価の前年比が出る。金額と人数は出ない。在庫の行に、欠品中の件数は出ない", async ({ page }) => {
  await stubReorder(page); // 欠品中 1・高 2・中 5・低 9
  await stubTotals(page, { ...TOTAL, sales_yoy: 0.967, customers_yoy: 0.966, spend_yoy: 1.002 });
  await login(page);
  await expect(lines(page)).toHaveCount(2);
  await expect(lines(page).nth(0)).toContainText(/客数\s*3\.4% 減\s*客単価\s*0\.2% 増/);
  await expect(lines(page).nth(0)).not.toContainText(/万円|人/);
  await expect(lines(page).nth(1)).not.toContainText("欠品中");
});

test("T-700: まとめの在庫の行に、先に発注したい 3 件が、機会ロス・残り・発注の期限つきで出る。行を押すと、在庫の推移のページが開く", async ({ page }) => {
  await stubReorder(page, SIXTY);
  await stubTotals(page, { ...TOTAL, sales_yoy: 1, customers_yoy: 1, spend_yoy: 1 });
  await login(page);
  await expect(lines(page)).toHaveText([/^先に発注したい商品が 3 件\s*歯ブラシ/]);
  const items = lines(page).getByRole("list", { name: "機会ロスの大きい商品" }).getByRole("listitem");
  await expect(items).toHaveText([
    /^歯ブラシ\s*名古屋栄店\s*機会ロス 9,360 円\s*残り 8 個・発注の期限 12\/2$/,
    /^クリームチーズ（プレミアム）\s*難波店\s*機会ロス 5,544 円\s*残り 4 個・発注の期限 12\/1$/,
    /^有塩バター（プレミアム）\s*新宿店\s*機会ロス 5,292 円\s*残り 20 個・発注の期限 12\/3$/,
  ]);
  await items.first().getByRole("link").click();
  await expect(page).toHaveURL(/\/reports\/stock\/5\/40$/);
});

test("T-701: 欠品リスクが高い商品が 3 件より少なければ、ある分だけ出す。0 件なら行を出さない", async ({ page }) => {
  await stubReorder(page); // 高 2
  await stubTotals(page, { ...TOTAL, sales_yoy: 1, customers_yoy: 1, spend_yoy: 1 });
  await login(page);
  await expect(lines(page)).toHaveText([/^先に発注したい商品が 2 件/]);
  await expect(lines(page)).not.toContainText("すべて");
  await expect(lines(page).getByRole("listitem")).toHaveCount(2);
  await expect(lines(page).getByRole("link", { name: "欠品リスクが高い 2 件を見る", exact: true })).toBeVisible();

  await page.unroute("**/api/inventory/reorder-points**");
  await stubReorder(page, NO_HIGH_RISK);
  await page.goto("/");
  await expect(lines(page)).toHaveText(["11 月は、大きく変わった指標がありません。"]);
});

const chips = (page: Page) => page.getByRole("group", { name: "質問の例" });

test("T-520: 質問の列は、売上の行の下に 1 つだけ出る。欠品リスクの行の下には、別の列が出る", async ({ page }) => {
  await stubReorder(page);
  await stubTotals(page, { sales_yoy: 0.9 });
  await login(page);
  await expect(lines(page)).toHaveCount(2);
  await expect(chips(page)).toHaveCount(1);
  await expect(lines(page).nth(0).getByRole("group", { name: "質問の例" })).toBeVisible();
  await expect(lines(page).nth(0).getByRole("group", { name: "欠品リスクの質問" })).toHaveCount(0);
  await expect(lines(page).nth(1).getByRole("group", { name: "欠品リスクの質問" })).toBeVisible();
  // 前の質問の例は、カードの中に残さない（左の履歴には、同じ名前のボタンが出る）
  await expect(page.locator(".home-card").getByRole("button", { name: "月別の店舗売上を見せて" })).toHaveCount(0);
});

/** 質問の列のボタンを 1 つずつ押し、送られた質問を集める（答えは返さない） */
async function sentByChips(page: Page) {
  await page.route("**/api/chat", (route) => route.fulfill({ status: 500, json: { code: "internal", message: "失敗" } }));
  await expect(chips(page)).toBeVisible();
  const sent: Record<string, string> = {};
  for (const name of await chips(page).getByRole("button").allTextContents()) {
    await page.goto("/");
    const request = page.waitForRequest("**/api/chat");
    await chips(page).getByRole("button", { name, exact: true }).click();
    sent[name] = (await request).postDataJSON().question;
  }
  return sent;
}

test("T-668: 質問の列の短いボタンを押すと、最新の月を入れた質問が、すぐ送られる", async ({ page }) => {
  await stubReorder(page, NO_HIGH_RISK);
  await stubTotals(page, { sales_yoy: 0.9 });
  await login(page);
  expect(await sentByChips(page)).toEqual({
    "なぜ？": "2026 年 11 月の売上が、前年の同じ月より減ったのはなぜ？",
    "どの店舗で？": "2026 年 11 月の店舗別の売上を、前年の同じ月と比べて",
    "どのカテゴリで？": "2026 年 11 月のカテゴリ別の売上を、前年の同じ月と比べて",
    "どの時間帯で？": "2026 年 11 月の時間帯別の売上を、前年の同じ月と比べて",
    "月別の推移は？": "直近 12 か月の、月別の売上を見せて",
    "売れ筋と死に筋は？": "2026 年 11 月の売れ筋と死に筋の上位 10 件を教えて",
    "欠品が多い商品は？": "2026 年 11 月に欠品が多い商品を教えて",
    "牛乳はこれからどのくらい売れる？": "牛乳の、これから 4 週間の販売数の予測を見せて",
  });
});

test("T-668: 店長の質問の列には「どの店舗で？」が無く、質問に担当の店舗の名前が入る", async ({ page }) => {
  await stubReorder(page, NO_HIGH_RISK);
  await stubTotals(page, { sales_yoy: 0.9 });
  await loginAsManager(page);
  const sent = await sentByChips(page);
  expect(Object.keys(sent)).toHaveLength(7);
  expect(sent).toMatchObject({
    "なぜ？": "2026 年 11 月の新宿店の売上が、前年の同じ月より減ったのはなぜ？",
    "どのカテゴリで？": "2026 年 11 月の新宿店のカテゴリ別の売上を、前年の同じ月と比べて",
    "どの時間帯で？": "2026 年 11 月の新宿店の時間帯別の売上を、前年の同じ月と比べて",
  });
});

/** 欠品リスクの行の下のボタンを 1 つずつ押し、送られた質問を集める */
async function sentByRiskChips(page: Page) {
  await page.route("**/api/chat", (route) => route.fulfill({ status: 500, json: { code: "internal", message: "失敗" } }));
  const row = digest(page).getByRole("group", { name: "欠品リスクの質問" });
  await expect(row).toBeVisible();
  await expect(row.getByRole("link")).toHaveText("欠品リスクが高い 60 件を見る");
  const sent: Record<string, string> = {};
  for (const name of await row.getByRole("button").allTextContents()) {
    await page.goto("/");
    const request = page.waitForRequest("**/api/chat");
    await row.getByRole("button", { name, exact: true }).click();
    sent[name] = (await request).postDataJSON().question;
  }
  return sent;
}

test("T-702: 在庫の行の下のボタンを押すと、質問がすぐ送られる。「欠品リスクが高い n 件を見る」を押すと、発注点の一覧が開く", async ({ page }) => {
  await stubReorder(page, SIXTY);
  await login(page);
  expect(await sentByRiskChips(page)).toEqual({
    "なぜ？": "欠品リスクが高いのはなぜ？",
    "どの店舗に多い？": "欠品リスクが高い商品は、どの店舗に多い？",
    "いつまでに発注？": "欠品リスクが高い商品は、いつまでに発注すればいい？",
  });
  await page.goto("/");
  await digest(page).getByRole("link", { name: "欠品リスクが高い 60 件を見る", exact: true }).click();
  await expect(page).toHaveURL(/\/reports#stock-reorder$/);
});

test("T-702: 店長には「どの店舗に多い？」が出ず、質問に担当の店舗の名前が入る", async ({ page }) => {
  await stubReorder(page, SIXTY);
  await loginAsManager(page);
  expect(await sentByRiskChips(page)).toEqual({
    "なぜ？": "新宿店で、欠品リスクが高いのはなぜ？",
    "いつまでに発注？": "新宿店で、欠品リスクが高い商品は、いつまでに発注すればいい？",
  });
});

test("T-716: 在庫の行の下のボタンは、何の件数かを書いたリンクが「なぜ？」の次に並ぶ。店長には、店舗のボタンが無い", async ({ page }) => {
  await stubReorder(page, SIXTY);
  await login(page);
  const buttons = digest(page).getByRole("group", { name: "欠品リスクの質問" }).locator("button, a");
  await expect(buttons).toHaveText(["なぜ？", "欠品リスクが高い 60 件を見る", "どの店舗に多い？", "いつまでに発注？"]);
  // 質問のボタンは標準の文字色、ページへのリンクだけ青
  const { plain, blue } = await tones(page);
  for (const index of [0, 2, 3]) await expect(buttons.nth(index)).toHaveCSS("color", plain);
  await expect(buttons.nth(1)).toHaveCSS("color", blue);
  // 店長の画面と同じ形の返事（店舗が決まっている）
  await page.route("**/api/reports/monthly", async (route) => {
    const response = await route.fetch();
    await route.fulfill({ response, json: { ...(await response.json()), scope: { store_id: 1, store_name: "新宿店" } } });
  });
  await page.goto("/");
  await expect(buttons).toHaveText(["なぜ？", "欠品リスクが高い 60 件を見る", "いつまでに発注？"]);
});

test("T-681: 売上のグラフの上の「なぜ？」を押すと、まとめと同じ質問が、すぐ送られる。客数・客単価のグラフには出ない", async ({ page }) => {
  await stubReorder(page, NO_HIGH_RISK);
  await stubTotals(page, { sales_yoy: 1.05 });
  await page.route("**/api/chat", (route) => route.fulfill({ status: 500, json: { code: "internal", message: "失敗" } }));
  await login(page);
  const why = page.locator(".home-trend").getByRole("button", { name: "なぜ？" });
  for (const metric of ["客数", "客単価"]) {
    await cards(page).getByRole("button", { name: `${metric}をグラフに出す` }).click();
    await expect(trend(page, metric)).toBeVisible();
    await expect(why).toHaveCount(0);
  }
  await cards(page).getByRole("button", { name: "売上をグラフに出す" }).click();
  // 枠は灰色、文字は標準の文字色（まとめの質問のボタンと同じ）
  const { gray, plain } = await tones(page);
  await expect(why).toHaveCSS("border-top-color", gray);
  await expect(why).toHaveCSS("color", plain);
  const request = page.waitForRequest("**/api/chat");
  await why.click();
  expect((await request).postDataJSON().question).toBe("2026 年 11 月の売上が、前年の同じ月より増えたのはなぜ？");
});

test("T-681: 前の年と比べられないときは、「なぜ？」を出さない", async ({ page }) => {
  await stubReorder(page, NO_HIGH_RISK);
  await page.route("**/api/reports/monthly", async (route) => {
    const response = await route.fetch();
    const json = await response.json();
    delete json.total.sales_yoy;
    await route.fulfill({ response, json });
  });
  await login(page);
  await expect(trend(page, "売上")).toBeVisible();
  await expect(page.getByRole("button", { name: "なぜ？" })).toHaveCount(0);
});

const EXAMPLES = ["月別の店舗売上を見せて", "今月の時間帯別の売上は、先月と比べてどう？", "先月の売れ筋と死に筋の上位 10 件を教えて", "欠品が多い商品を教えて", "牛乳の、これから 4 週間の販売数の予測を見せて"];

test("T-669: 売上・客数・客単価の行が無いときは、まとめの中に、質問の例を文のまま出す", async ({ page }) => {
  await stubReorder(page);
  await stubTotals(page, { sales_yoy: 1, customers_yoy: 1, spend_yoy: 1 });
  await login(page);
  await expect(lines(page)).toHaveText([/^先に発注したい商品が 2 件/]);
  await expect(digest(page).getByRole("group", { name: "質問の例" }).getByRole("button")).toHaveText(EXAMPLES);
});

test("T-669: 月の集計が読めないときも、質問の例を文のまま出す", async ({ page }) => {
  await stubReorder(page);
  await page.route("**/api/reports/monthly", (route) => route.fulfill({ status: 500, json: { code: "internal", message: "失敗" } }));
  await login(page);
  await expect(chips(page).getByRole("button")).toHaveText(EXAMPLES);
});

test("T-521: 線のある指標を押すと、推移のグラフがその指標に替わり、選んだ印が付く。入力欄は変わらない", async ({ page }) => {
  await stubReorder(page, NO_HIGH_RISK);
  await login(page);
  const pick = (metric: string) => cards(page).getByRole("button", { name: `${metric}をグラフに出す` });
  await expect(trend(page, "売上")).toBeVisible();
  await expect(pick("売上")).toHaveAttribute("aria-pressed", "true");
  await expect(pick("客数")).toHaveAttribute("aria-pressed", "false");

  for (const metric of ["客数", "客単価"]) {
    await pick(metric).click();
    await expect(trend(page, metric)).toBeVisible();
    await expect(trend(page, "売上")).toHaveCount(0);
    await expect(pick(metric)).toHaveAttribute("aria-pressed", "true");
    await expect(pick("売上")).toHaveAttribute("aria-pressed", "false");
  }
  await expect(page.getByLabel("質問を入力")).toHaveValue("");
});

test("T-522: 大きい指標は、追っている指標のうち、線のある最初の 1 つ", async ({ page }) => {
  await stubReorder(page, NO_HIGH_RISK);
  await stubTracked(page, ["repeat", "customers", "sales"]);
  await login(page);
  await expect(lead(page)).toHaveCount(1);
  await expect(lead(page).locator("[data-metric-label]")).toHaveText("客数");
  await expect(trend(page, "客数")).toBeVisible();
});

test("T-522: 線のある指標を追っていなければ、大きい指標とグラフは出ない", async ({ page }) => {
  await stubReorder(page, NO_HIGH_RISK);
  await stubTracked(page, ["risk", "repeat"]);
  await login(page);
  await expect(cardNames(page)).toHaveText(["欠品リスク", "リピート率"]);
  await expect(page.getByRole("region", { name: "店舗別の売上", exact: true })).toBeVisible();
  await expect(lead(page)).toHaveCount(0);
  await expect(page.getByRole("region", { name: /の推移$/ })).toHaveCount(0);
});

test("T-664: 本文の欄が 1280px 以上のとき、推移のグラフが大きい指標を兼ね、線のある指標を押すと入れ替わる", async ({ page }) => {
  await page.setViewportSize({ width: 1920, height: 1080 });
  await stubReorder(page, NO_HIGH_RISK);
  await stubTotals(page, { ...TOTAL, sales_yoy: 0.967, customers_yoy: 0.966, spend_yoy: 1.002 });
  await page.route("**/api/home-metrics", (route) => (route.request().method() === "PUT" ? route.fulfill({ status: 204 }) : route.fallback()));
  await login(page);
  await expect(trend(page, "売上")).toContainText(/12,862\s*万円\s*前年比\s*-3\.3%/);
  await expect(trend(page, "売上")).toContainText("前年 11 月 13,299 万円");
  await expect(trend(page, "売上").getByText("11 月の売上", { exact: true })).toBeVisible();
  const small = cards(page).getByRole("listitem").getByText(/^(売上|客数|客単価|欠品リスク)$/);
  await expect(small).toHaveText(["客数", "客単価", "欠品リスク"]);

  await cards(page).getByRole("button", { name: "客数をグラフに出す" }).click();
  await expect(trend(page, "客数")).toContainText(/92,577\s*人\s*前年比\s*-3\.4%/);
  await expect(page.getByRole("region", { name: /の推移$/ })).toHaveCount(1);
  await expect(small).toHaveText(["売上", "客単価", "欠品リスク"]);
  await expect(trend(page, "客数")).toBeFocused(); // 押した指標が並びから消えても、キーボードの位置を見失わない

  // 大きい指標も入れ替えられる。線の無い指標に替えると、線のある最初の指標が大きくなる
  await trend(page, "客数").getByRole("button", { name: "客数を入れ替える" }).click();
  await page.getByRole("dialog", { name: "客数と入れ替える指標" }).getByRole("button", { name: "リピート率", exact: true }).click();
  await expect(trend(page, "売上")).toBeVisible();
  await expect(small).toHaveText(["客単価", "欠品リスク"]);
});

test("T-664: 最初の画面の売上のグラフの目盛りは、値と同じ万円", async ({ page }) => {
  await stubReorder(page, NO_HIGH_RISK);
  await changeMonthly(page, (json) => {
    json.trend = json.trend.map((point) => ({ ...point, sales: 128620000, sales_last_year: 132990000 }));
  });
  await login(page);
  await expect(trend(page, "売上").getByRole("img", { name: "月別の売上の折れ線グラフ" })).toContainText("単位: 万円");
  await expect(trend(page, "売上").locator(".recharts-yAxis-tick-labels text").filter({ hasText: /^13,000$/ })).toBeVisible();
});

/** 横棒の名前（data-bar は「名前 値」） */
const barNames = (page: Page, region: string) =>
  page
    .getByRole("region", { name: region, exact: true })
    .locator("[data-bar]")
    .evaluateAll((bars) => bars.map((bar) => (bar.getAttribute("data-bar") ?? "").split(" ")[0]));

test("T-523: 店舗別の売上の横棒が、大きい順に 10 店舗まで出る", async ({ page }) => {
  await stubReorder(page, NO_HIGH_RISK);
  await page.route("**/api/reports/monthly", async (route) => {
    const response = await route.fetch();
    const json = await response.json();
    // 店舗 1〜12。番号が大きいほど、売上が大きい
    json.stores = Array.from({ length: 12 }, (_, i) => ({
      ...json.stores[0],
      store_id: i + 1,
      store_name: `店舗${i + 1}`,
      figures: { ...json.stores[0].figures, sales: (i + 1) * 10000000 },
    }));
    await route.fulfill({ response, json });
  });
  await login(page);
  await expect.poll(() => barNames(page, "店舗別の売上")).toEqual([12, 11, 10, 9, 8, 7, 6, 5, 4, 3].map((n) => `店舗${n}`));
});

test("T-523: 店長には、店舗別でなく、カテゴリ別の売上が出る", async ({ page }) => {
  await stubReorder(page, NO_HIGH_RISK);
  await loginAsManager(page);
  await expect.poll(() => barNames(page, "カテゴリ別の売上")).toEqual(["飲料"]);
  await expect(page.getByRole("region", { name: "店舗別の売上", exact: true })).toHaveCount(0);
});

test("T-523: 月の集計が読めないときは、カードに質問の欄だけを出し、グラフも横棒も出さない", async ({ page }) => {
  await stubReorder(page);
  await page.route("**/api/reports/monthly", (route) => route.fulfill({ status: 500, json: { code: "internal", message: "失敗" } }));
  await login(page);
  await expect(page.getByRole("heading", { name: "要対応" })).toBeVisible();
  await expect(page.locator(".home-card form.composer")).toBeVisible();
  await expect(page.getByRole("region", { name: /の推移$/ })).toHaveCount(0);
  await expect(page.getByRole("region", { name: /別の売上$/ })).toHaveCount(0);
});

/** 月の集計の返事を、change で書き換える */
async function changeMonthly(page: Page, change: (json: { total: Record<string, unknown>; trend: Record<string, unknown>[] }) => void) {
  await page.route("**/api/reports/monthly", async (route) => {
    const response = await route.fetch();
    const json = await response.json();
    change(json);
    await route.fulfill({ response, json });
  });
}

test("T-532: ホームの指標を読めなかったときは、初めの 4 つを出すが、入れ替えはできない", async ({ page }) => {
  await stubReorder(page, NO_HIGH_RISK);
  await page.route("**/api/home-metrics", (route) => route.fulfill({ status: 500, json: { code: "internal", message: "失敗" } }));
  await login(page);
  await expect(cardNames(page)).toHaveText(["売上", "客数", "客単価", "欠品リスク"]);
  await expect(cards(page).getByRole("button", { name: /を入れ替える$|指標を足す/ })).toHaveCount(0);
});

test("T-533: 指標を続けて入れ替えると、覚える要求は順に送る。前の要求が失敗しても、最後に選んだ並びのまま", async ({ page }) => {
  await stubReorder(page, NO_HIGH_RISK);
  const saved: string[][] = [];
  let release = () => {};
  const released = new Promise<void>((resolve) => (release = resolve));
  await page.route("**/api/home-metrics", async (route) => {
    if (route.request().method() === "GET") return route.fulfill({ json: { metrics: ["sales", "customers", "spend", "risk"] } });
    saved.push((route.request().postDataJSON() as { metrics: string[] }).metrics);
    if (saved.length > 1) return route.fulfill({ status: 204 });
    await released;
    await route.fulfill({ status: 500, json: { code: "internal", message: "失敗" } });
  });
  await login(page);
  await swap(page, "客数", "欠品率");
  await swap(page, "客単価", "リピート率");
  await expect(cardNames(page)).toHaveText(["売上", "欠品率", "リピート率", "欠品リスク"]);
  await page.waitForTimeout(200);
  expect(saved).toEqual([["sales", "stockout", "spend", "risk"]]);

  release();
  await expect.poll(() => saved.length).toBe(2);
  expect(saved[1]).toEqual(["sales", "stockout", "repeat", "risk"]);
  await page.waitForTimeout(200);
  await expect(cardNames(page)).toHaveText(["売上", "欠品率", "リピート率", "欠品リスク"]);
});

test("T-533: 最後の要求が失敗したら、覚えてある並びに戻す", async ({ page }) => {
  await stubReorder(page, NO_HIGH_RISK);
  let puts = 0;
  await page.route("**/api/home-metrics", (route) => {
    if (route.request().method() === "GET") return route.fulfill({ json: { metrics: ["sales", "customers", "spend", "risk"] } });
    return ++puts === 1 ? route.fulfill({ status: 204 }) : route.fulfill({ status: 500, json: { code: "internal", message: "失敗" } });
  });
  await login(page);
  await swap(page, "客数", "欠品率");
  await swap(page, "客単価", "リピート率");
  await expect.poll(() => puts).toBe(2);
  await expect(cardNames(page)).toHaveText(["売上", "欠品率", "客単価", "欠品リスク"]);
});

test("T-534: 前の年のデータがなくて比べられないときは、そのことを出す", async ({ page }) => {
  await stubReorder(page, NO_HIGH_RISK);
  await changeMonthly(page, ({ total }) => {
    for (const name of ["sales", "customers", "spend"]) {
      delete total[`${name}_yoy`];
      delete total[`${name}_last_year`];
    }
  });
  await login(page);
  await expect(digest(page).getByRole("listitem")).toHaveText(["前年 11 月のデータがないので、比べられません。"]);
});

test("T-535: 発注点を読めないときの「欠品リスク」のカードは、読み上げの名前でも 0 件と言わない", async ({ page }) => {
  await login(page); // E2E の DB には在庫がない（発注点の API は 404）
  await expect(cards(page).getByRole("link", { name: "欠品リスク。件数は出せません。発注点の一覧を開く" })).toBeVisible();
});

test("T-536: 指標の小さな線は、データのない月に点を置かず、線を切る", async ({ page }) => {
  await stubReorder(page, NO_HIGH_RISK);
  await changeMonthly(page, (json) => {
    json.trend = json.trend.map((point, i) => {
      const { spend: _, ...rest } = point;
      return i === 4 || i === 5 ? { ...rest, sales: 0, customers: 0 } : { ...rest, sales: 1000 + i, customers: 10, spend: 100 + i };
    });
  });
  await login(page);
  for (const name of ["売上", "客数", "客単価"]) {
    const lines = cards(page).getByRole("listitem").filter({ has: page.locator("[data-metric-label]", { hasText: new RegExp(`^${name}$`) }) }).locator('polyline[stroke="var(--primary)"]');
    await expect(lines).toHaveCount(2);
    const points = await lines.evaluateAll((all) => all.map((line) => (line.getAttribute("points") ?? "").split(" ").length));
    expect(points).toEqual([4, 6]);
  }
});

for (const [name, count, reorder] of [["1 行", 1, NO_HIGH_RISK], ["2 行。商品 2 件", 2, REORDER], ["2 行。商品 3 件", 2, SIXTY]] as const) {
  test(`T-539: まとめ（${name}）を読み込んでも、質問の欄の位置が動かない`, async ({ page }) => {
    let release = () => {};
    const released = new Promise<void>((resolve) => (release = resolve));
    await stubReorder(page, reorder);
    await page.route("**/api/reports/monthly", async (route) => {
      await released;
      await route.continue();
    });
    await login(page);
    const form = page.locator("form").filter({ has: page.getByLabel("質問を入力") });
    const before = await box(form);
    release();
    await expect(lines(page)).toHaveCount(count);
    expect((await box(form)).y).toBe(before.y);
  });
}

for (const [name, width] of [["狭い並び", 1279], ["広い並び", 1710]] as const) {
  test(`T-785: 欠品リスクを入れ替えて、先に発注したい商品が出ないときは、質問の列のすぐ下に入力欄が来る（${name}）`, async ({ page }) => {
    await page.setViewportSize({ width, height: 1000 });
    await stubReorder(page, SIXTY);
    await stubTracked(page, ["sales", "customers", "spend", "risk"]);
    await login(page);
    const form = page.locator("form").filter({ has: page.getByLabel("質問を入力") });
    const asks = digest(page).getByRole("group", { name: "質問の例" });
    await expect(page.getByRole("list", { name: "機会ロスの大きい商品" })).toBeVisible();
    await swap(page, "欠品リスク", "リピート率");
    await expect(page.getByRole("list", { name: "機会ロスの大きい商品" })).toHaveCount(0);
    const [row, below] = [await box(asks), await box(form)];
    expect(below.y - (row.y + row.height)).toBeLessThan(40);
  });
}

test("T-665: 空の入力欄は、中身がはみ出さない高さにする（はみ出すと、スクロールバーが出る）", async ({ page }) => {
  await stubReorder(page);
  await login(page);
  // 行の高さ 26.4px と上の余白 14px で 40.4px。整数に切り捨てると、0.4px はみ出す
  const { shown, needed } = await page.getByLabel("質問を入力").evaluate((input: HTMLTextAreaElement) => {
    const shown = input.getBoundingClientRect().height;
    const kept = input.style.height;
    input.style.height = "auto";
    const needed = input.getBoundingClientRect().height;
    input.style.height = kept;
    return { shown, needed };
  });
  expect(shown).toBeGreaterThanOrEqual(needed);
});

test("T-666: 店舗別の売上の棒を押すと、その月・その店舗を選んだ売上のレポートが開く", async ({ page }) => {
  await stubReorder(page, NO_HIGH_RISK);
  await login(page);
  const ranking = page.getByRole("region", { name: "店舗別の売上", exact: true });
  const links = ranking.getByRole("link", { name: /のレポートを開く$/ });
  await expect(links).toHaveCount(2); // 渋谷店 1,800・新宿店 900
  // 押せる所は、同じ店舗の棒に重なる
  const [bar, link] = [await box(ranking.locator('[data-bar^="新宿店 "]')), await box(links.nth(1))];
  expect(link.y).toBeLessThanOrEqual(bar.y);
  expect(link.y + link.height).toBeGreaterThanOrEqual(bar.y + bar.height);

  await ranking.getByRole("link", { name: "新宿店の売上のレポートを開く" }).focus();
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(/\/reports\?month=2026-11&store_id=1#sales$/);
  await expect(page.getByRole("combobox", { name: "店舗", exact: true })).toHaveValue("1");
});

test("T-666: 店長のカテゴリ別の棒は押せない", async ({ page }) => {
  await stubReorder(page, NO_HIGH_RISK);
  await loginAsManager(page);
  await expect.poll(() => barNames(page, "カテゴリ別の売上")).toEqual(["飲料"]);
  await expect(page.getByRole("region", { name: "カテゴリ別の売上", exact: true }).getByRole("link", { name: /のレポートを開く$/ })).toHaveCount(0);
});

for (const [name, height] of [["中身が画面より長い", 700], ["中身が画面より短い", 2400]] as const) {
  test(`T-667: ${name}ときも、注記を、画面のいちばん下に出す`, async ({ page }) => {
    await page.setViewportSize({ width: 1710, height });
    await stubReorder(page);
    await login(page);
    await expect(page.getByRole("heading", { name: "要対応" })).toBeVisible();
    const note = page.locator(".dock .note");
    const fromBottom = async () => {
      const { y, height: tall } = await box(note);
      return Math.round(height - (y + tall));
    };
    expect(await fromBottom()).toBe(0);
    await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight));
    expect(await fromBottom()).toBe(0);
  });
}

const SIX = [[6, "日用品", 37015967], [2, "乳製品", 27053416], [3, "青果", 18523071], [5, "菓子", 16634358], [4, "惣菜", 16626018], [1, "飲料", 12765771]] as const;
const COMPARED = [["新宿店", 16623461, 17006560], ["渋谷店", 13607089, 14491185], ["熊本店", 10160285, 10081314]] as const;

/** 月の集計の返事に、6 つのカテゴリと、前の年の値がある 3 店舗を入れる */
async function stubCharts(page: Page, change: (json: { categories: unknown[]; stores: { figures: Record<string, unknown> }[] }) => void = () => {}) {
  await page.route("**/api/reports/monthly", async (route) => {
    const response = await route.fetch();
    const json = await response.json();
    json.categories = SIX.map(([category_id, category_name, sales]) => ({ category_id, category_name, sales, share: sales / 128618601 }));
    json.stores = COMPARED.map(([store_name, sales, sales_last_year], i) => ({
      ...json.stores[0], store_id: i + 1, store_name, figures: { ...json.stores[0].figures, sales, sales_last_year, sales_yoy: sales / sales_last_year },
    }));
    change(json);
    await route.fulfill({ response, json });
  });
}
const shareCard = (page: Page) => page.getByRole("region", { name: "カテゴリ別の構成", exact: true });
const rankingCard = (page: Page) => page.getByRole("region", { name: "店舗別の売上", exact: true });

test("T-693: 店舗別の売上の横棒に、前年比と、前の年の位置の印が出る。いちばん落ちた店舗の前年比だけ、地を敷く", async ({ page }) => {
  await stubReorder(page, NO_HIGH_RISK);
  await stubCharts(page);
  await login(page);
  const bar = (name: string) => rankingCard(page).locator(`[data-bar^="${name} "]`);
  await expect(bar("新宿店")).toHaveText(/1,662 万円\s*-2\.3%/);
  await expect(bar("渋谷店")).toHaveText(/1,361 万円\s*-6\.1%/);
  await expect(bar("熊本店")).toHaveText(/1,016 万円\s*\+0\.8%/);
  await expect(rankingCard(page).locator("[data-last]")).toHaveCount(3);
  await expect(rankingCard(page).locator("[data-worst]")).toHaveCount(1);
  await expect(bar("渋谷店").locator("[data-worst]")).toHaveCount(1);
  // 落ちた店舗の印は、棒の右の端より右。伸びた店舗の印は、棒の中
  const ends = async (name: string) => {
    const [filled, last] = [await box(bar(name).locator('[fill="url(#ranking-fill)"]')), await box(bar(name).locator("[data-last]"))];
    return last.x - (filled.x + filled.width);
  };
  expect(await ends("渋谷店")).toBeGreaterThan(0);
  expect(await ends("熊本店")).toBeLessThan(0);
});

test("T-693: 前の年の値がないときは、前年比と印を出さない", async ({ page }) => {
  await stubReorder(page, NO_HIGH_RISK);
  await stubCharts(page, (json) => {
    for (const store of json.stores) {
      delete store.figures.sales_yoy;
      delete store.figures.sales_last_year;
    }
  });
  await login(page);
  await expect(rankingCard(page).locator('[data-bar^="新宿店 "]')).toHaveText("1,662 万円");
  await expect(rankingCard(page).locator("[data-last]")).toHaveCount(0);
  await expect(rankingCard(page).getByText("前年比")).toHaveCount(0);
});

test("T-694: 本部には、カテゴリ別の売上の構成が、ドーナツと一覧で出る。並びはカテゴリの番号の順", async ({ page }) => {
  await stubReorder(page, NO_HIGH_RISK);
  await stubCharts(page);
  await login(page);
  await expect(shareCard(page).getByRole("listitem")).toHaveText([
    /^飲料\s*1,277 万円\s*9\.9%$/, /^乳製品\s*2,705 万円\s*21\.0%$/, /^青果\s*1,852 万円\s*14\.4%$/,
    /^惣菜\s*1,663 万円\s*12\.9%$/, /^菓子\s*1,663 万円\s*12\.9%$/, /^日用品\s*3,702 万円\s*28\.8%$/,
  ]);
  const slices = shareCard(page).locator("[data-slice]");
  expect(await slices.evaluateAll((all) => all.map((slice) => slice.getAttribute("data-slice")))).toEqual(["飲料", "乳製品", "青果", "惣菜", "菓子", "日用品"]);
  await expect(shareCard(page).getByRole("img", { name: "カテゴリ別の売上の構成の円グラフ" })).toBeVisible();
});

test("T-694: 店長と、カテゴリが 1 つだけのときは、カテゴリ別の構成を出さない", async ({ page }) => {
  await stubReorder(page, NO_HIGH_RISK);
  await login(page); // E2E の DB のカテゴリは、飲料の 1 つ
  await expect(rankingCard(page)).toBeVisible();
  await expect(shareCard(page)).toHaveCount(0);
  await page.context().clearCookies();
  await stubCharts(page);
  await loginAsManager(page);
  await expect(page.getByRole("region", { name: "カテゴリ別の売上", exact: true })).toBeVisible();
  await expect(shareCard(page)).toHaveCount(0);
});

test("T-695: カテゴリ別の構成は、1280px 以上では店舗別の売上と要対応の間、880px 以上では店舗別の売上の右、それより狭いとその下に出る", async ({ page }) => {
  await stubReorder(page);
  await stubCharts(page);
  await page.setViewportSize({ width: 1920, height: 1080 });
  await login(page);
  await expect(page.getByRole("heading", { name: "要対応" })).toBeVisible();
  const areas = async () => ({ ranking: await box(rankingCard(page)), share: await box(shareCard(page)), aside: await box(page.locator("aside.home-aside")), card: await box(page.locator(".home-card")) });
  const near = (a: number, b: number) => expect(Math.abs(a - b)).toBeLessThan(4);

  const wide = await areas();
  expect(wide.share.x).toBeGreaterThanOrEqual(wide.ranking.x + wide.ranking.width);
  expect(wide.aside.x).toBeGreaterThanOrEqual(wide.share.x + wide.share.width);
  near(wide.share.y, wide.ranking.y);
  near(wide.share.y, wide.aside.y);
  near(wide.share.height, wide.ranking.height);

  await page.setViewportSize({ width: 1440, height: 900 });
  const middle = await areas();
  near(middle.share.y, middle.ranking.y);
  expect(middle.share.x).toBeGreaterThanOrEqual(middle.ranking.x + middle.ranking.width);
  near(middle.share.x + middle.share.width, middle.card.x + middle.card.width);

  await page.setViewportSize({ width: 1100, height: 900 });
  const narrow = await areas();
  expect(narrow.share.y).toBeGreaterThanOrEqual(narrow.ranking.y + narrow.ranking.height);
  near(narrow.share.width, narrow.ranking.width);
});

test("T-696: 推移のグラフの線の端に、1280px 以上では「今年」「前年」が重ならずに出る。それより狭いと、上の凡例だけにする", async ({ page }) => {
  await stubReorder(page, NO_HIGH_RISK);
  // 最新の月の、今年と前の年の値が同じ
  await changeMonthly(page, (json) => {
    json.trend = json.trend.map((point) => ({ ...point, sales: 1000, sales_last_year: 1000 }));
  });
  await page.setViewportSize({ width: 1920, height: 1080 });
  await login(page);
  const label = (text: string) => trend(page, "売上").locator("svg text").filter({ hasText: new RegExp(`^${text}$`) });
  await expect(label("今年")).toBeVisible();
  await expect(label("前年")).toBeVisible();
  const [now, before] = [await box(label("今年")), await box(label("前年"))];
  expect(now.y >= before.y + before.height - 4 || before.y >= now.y + now.height - 4).toBe(true);
  const chart = await box(trend(page, "売上"));
  expect(now.x + now.width).toBeLessThanOrEqual(chart.x + chart.width);

  await page.setViewportSize({ width: 1440, height: 900 });
  await expect(label("今年")).toBeHidden();
  await expect(trend(page, "売上").getByText("前年の同じ月")).toBeVisible();
});

test("T-696: 上の凡例の「前年の同じ月」の印は、グラフの前年の線と同じ色", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await login(page);
  await expect(trend(page, "売上").getByText("前年の同じ月")).toBeVisible();
  const [mark, line] = await trend(page, "売上").evaluate((section) => {
    const legend = [...section.querySelectorAll(".chart-legend span")].find((item) => item.textContent === "前年の同じ月")!;
    const curve = section.querySelector('path.recharts-curve[stroke="var(--color-before)"]')!;
    return [getComputedStyle(legend, "::before").borderTopColor, getComputedStyle(curve).stroke];
  });
  expect(mark).toBe(line);
});

for (const scheme of ["light", "dark"] as const) {
  test(`T-697: 新しい棒とドーナツのある最初の画面は、${scheme === "light" ? "ライト" : "ダーク"}で自動検査（axe）の違反がない`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await page.setViewportSize({ width: 1920, height: 1080 });
    await stubReorder(page);
    await stubCharts(page);
    await login(page);
    await expect(shareCard(page)).toBeVisible();
    await expectNoViolations(page, `${scheme}・最初の画面のグラフ`);
  });
}
