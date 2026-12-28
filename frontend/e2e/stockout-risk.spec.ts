// 欠品リスクが高い商品の答え（D-25。docs/adr/0081-ask-about-stockout-risk.md）。AI は呼ばず、API の返事を差し替える。
import { expect, test, type Page } from "@playwright/test";
import { ask, expectNoViolations, login } from "./helpers";

const item = (over: Record<string, unknown>) => ({
  store_id: 3, store_name: "名古屋栄店", product_id: 40, product_name: "歯ブラシ", stock: 8, on_order: 0, expected_units: 59.7, until: "2026-12-02",
  stockout_risk: 0.9989, risk_from: "2026-12-01", lost_sales: 9360, missed_units: 61, missed_on: "2026-11-30", week_units: 23, usual_units: 28.7, ...over,
});
const BUTTER = item({
  store_id: 1, store_name: "新宿店", product_id: 12, product_name: "有塩バター（プレミアム）", stock: 20, on_order: 116, arrives_on: "2026-12-02", expected_units: 119.5, until: "2026-12-04",
  stockout_risk: 0.7, lost_sales: 5292, missed_units: 0, missed_on: undefined, week_units: 34.3, usual_units: 36.1,
});
const PLASTER = item({ store_id: 4, store_name: "梅田店", product_name: "絆創膏", stock: 10, expected_units: 18.3, lost_sales: 2520, missed_units: 0, missed_on: undefined, week_units: 9.71, usual_units: 6.32 });
const base = { kind: "stockout_risk", as_of: "2026-11-30", total: 60 };
const PRODUCTS = { ...base, view: "products", items: [item({}), BUTTER] };
const REASONS = {
  ...base, view: "reasons",
  reasons: [
    { reason: "missed_delivery", count: 20, example: item({ runs_out_on: "2026-12-01" }) },
    { reason: "selling_fast", count: 9, example: { ...PLASTER, runs_out_on: "2026-12-02" } },
    { reason: "little_margin", count: 31, example: { ...BUTTER, runs_out_on: "2026-12-01" } },
  ],
};
const STORES = {
  ...base, view: "stores",
  stores: [{ store_id: 4, store_name: "梅田店", count: 15, lost_sales: 10827 }, { store_id: 3, store_name: "名古屋栄店", count: 13, lost_sales: 20325 }],
};
const DEADLINES = {
  ...base, view: "deadlines",
  deadlines: [
    { order_by: "2026-12-01", deliveries: ["2026-12-02", "2026-12-03"], count: 21, lost_sales: 14016, categories: [{ name: "菓子", count: 8 }, { name: "日用品", count: 7 }, { name: "青果", count: 4 }] },
    { order_by: "2026-12-02", deliveries: ["2026-12-03"], count: 32, lost_sales: 32506, categories: [{ name: "日用品", count: 23 }] },
  ],
};

const answerWith = (page: Page, result: unknown) =>
  page.route("**/api/chat", (route) =>
    route.fulfill({ json: { conversation_id: "3f2b8c1a-5d4e-4a7b-9c6d-1e2f3a4b5c6d", answer_id: 1, outcome: "answered", message: "答えの文です。", result } }),
  );
const exchange = (page: Page) => page.getByRole("main").locator(".exchange").last();
const rows = (page: Page) => exchange(page).getByRole("table").locator("tbody tr");
const basis = (page: Page) => exchange(page).getByRole("group", { name: "根拠" });
const next = (page: Page) => exchange(page).getByRole("group", { name: "次の質問の候補" });

test("T-690: 「どの商品が？」の答えに、在庫・届く予定・売れる見込み・確率・機会ロスの表が出る。商品の名前から、在庫の推移を開ける", async ({ page }) => {
  await answerWith(page, PRODUCTS);
  await login(page);
  await ask(page, "欠品リスクが高い商品は？");
  await expect(exchange(page).getByRole("columnheader")).toHaveText(["商品", "今の在庫", "売れる見込み", "欠品リスク", "機会ロス"]);
  await expect(rows(page)).toHaveText([
    /^歯ブラシ\s*名古屋栄店\s*8 個\s*60 個\s*12\/2 まで\s*高 99%\s*12\/1 から\s*9,360 円$/,
    /^有塩バター（プレミアム）\s*新宿店\s*20 個\s*12\/2 に 116 個届く\s*120 個\s*12\/4 まで\s*高 70%\s*12\/1 から\s*5,292 円$/,
  ]);
  await expect(exchange(page)).toContainText("60 件のうち、機会ロスの大きい順に 2 件");
  await expect(basis(page)).toContainText("在庫の日: 2026-11-30");
  await expect(basis(page)).toContainText("発注の数は決めません");
  await expect(rows(page).first().getByRole("link", { name: "歯ブラシ" })).toHaveAttribute("href", "/reports/stock/3/40");
});

test("T-690: 「なぜ？」の答えに、理由ごとの件数と例が出て、原因の証明ではないと書く", async ({ page }) => {
  await answerWith(page, REASONS);
  await login(page);
  await ask(page, "欠品リスクが高いのはなぜ？");
  await expect(exchange(page).getByRole("region", { name: "理由ごとの件数" }).getByRole("listitem")).toHaveText([
    /^入庫が届かなかった\s*20 件\s*直近 7 日に、届くはずの入庫が無かった\s*例: 名古屋栄店の歯ブラシ。11\/30 までに届くはずの 61 個が届かず、残り 8 個で、12\/1 に切れる見込み$/,
    /^いつもより速く売れた\s*9 件\s*直近 7 日の販売数が、その前の 4 週間の 1\.2 倍以上\s*例: 梅田店の絆創膏。1 日 6\.3 個 → 9\.7 個。残り 10 個で、12\/2 に切れる見込み$/,
    /^在庫に余裕がない\s*31 件\s*入庫も売れ方も、いつもどおり\s*例: 新宿店の有塩バター（プレミアム）。残り 20 個で、12\/1 に切れる見込み（次の入庫は 12\/2 に 116 個）$/,
  ]);
  await expect(basis(page)).toContainText("原因の証明ではありません");
});

const CHEESE = item({
  store_id: 6, store_name: "難波店", product_id: 13, product_name: "クリームチーズ（プレミアム）", stock: 40, expected_units: 38.2, lost_sales: 5544, missed_units: 0, missed_on: undefined, week_units: 9.71, usual_units: 6.32,
});
const TOP_REASONS = [
  { reason: "missed_delivery", item: item({ runs_out_on: "2026-12-01" }) },
  { reason: "selling_fast", item: CHEESE },
  { reason: "little_margin", item: { ...BUTTER, runs_out_on: "2026-12-01" } },
];
const topReasons = (page: Page, count: number) => exchange(page).getByRole("region", { name: `機会ロスの大きい ${count} 件`, exact: true });

test("T-719: 「なぜ？」の答えに、機会ロスの大きい 3 件の理由と切れる日が 1 件ずつ出て、その下に全体の内訳が出る", async ({ page }) => {
  await answerWith(page, { ...REASONS, top_reasons: TOP_REASONS });
  await login(page);
  await ask(page, "欠品リスクが高いのはなぜ？");
  await expect(topReasons(page, 3).getByRole("listitem")).toHaveText([
    /^歯ブラシ\s*名古屋栄店\s*機会ロス 9,360 円\s*入庫が届かなかった\s*11\/30 までに届くはずの 61 個が届かず、残り 8 個で、12\/1 に切れる見込み$/,
    // 予測どおりなら切れない組には、切れる日が無い
    /^クリームチーズ（プレミアム）\s*難波店\s*機会ロス 5,544 円\s*いつもより速く売れた\s*1 日 6\.3 個 → 9\.7 個。残り 40 個。予測どおりなら足りるが、多めに売れると切れる$/,
    /^有塩バター（プレミアム）\s*新宿店\s*機会ロス 5,292 円\s*在庫に余裕がない\s*残り 20 個で、12\/1 に切れる見込み（次の入庫は 12\/2 に 116 個）$/,
  ]);
  await expect(topReasons(page, 3).getByRole("link", { name: "歯ブラシ" })).toHaveAttribute("href", "/reports/stock/3/40");

  // 全体の内訳は、3 件の下。上の 3 件と同じ組は、例に出さない
  const all = exchange(page).getByRole("region", { name: "60 件の、理由ごとの件数", exact: true });
  await expect(all.getByRole("listitem")).toHaveText([
    /^入庫が届かなかった\s*20 件\s*直近 7 日に、届くはずの入庫が無かった\s*$/,
    /^いつもより速く売れた\s*9 件\s*直近 7 日の販売数が、その前の 4 週間の 1\.2 倍以上\s*例: 梅田店の絆創膏。1 日 6\.3 個 → 9\.7 個。残り 10 個で、12\/2 に切れる見込み$/,
    /^在庫に余裕がない\s*31 件\s*入庫も売れ方も、いつもどおり\s*$/,
  ]);
  const [top, below] = [await topReasons(page, 3).boundingBox(), await all.boundingBox()];
  expect(top!.y + top!.height).toBeLessThanOrEqual(below!.y);
});

test("T-719: 3 件に満たないときは、見出しの数も合わせる。届いても足りない組は、届いたあとに切れる日を書く", async ({ page }) => {
  const late = { ...BUTTER, runs_out_on: "2026-12-04" };
  await answerWith(page, { ...REASONS, total: 1, top_reasons: [{ reason: "little_margin", item: late }], reasons: [{ reason: "little_margin", count: 1, example: late }] });
  await login(page);
  await ask(page, "欠品リスクが高いのはなぜ？");
  await expect(topReasons(page, 1).getByRole("listitem")).toHaveText([/残り 20 個。12\/2 に 116 個届いても、12\/4 に切れる見込み$/]);
});

test("T-719: 「どの商品が？」の表に、切れる見込みの日が出る。予測どおりなら切れない組は、おそれが出る日のまま", async ({ page }) => {
  await answerWith(page, { ...PRODUCTS, items: [item({ runs_out_on: "2026-12-02" }), CHEESE] });
  await login(page);
  await ask(page, "欠品リスクが高い商品は？");
  await expect(rows(page).nth(0)).toContainText(/高 99%\s*12\/2 に切れる見込み/);
  await expect(rows(page).nth(1)).toContainText(/高 99%\s*12\/1 から/);
});

test("T-690: 「どの店舗で？」と「いつまでに発注？」の答えに、件数の表が出る", async ({ page }) => {
  await answerWith(page, STORES);
  await login(page);
  await ask(page, "欠品リスクが高い商品は、どの店舗に多い？");
  await expect(rows(page)).toHaveText([/^梅田店\s*15 件\s*10,827 円$/, /^名古屋栄店\s*13 件\s*20,325 円$/]);

  await page.unroute("**/api/chat");
  await answerWith(page, DEADLINES);
  await ask(page, "欠品リスクが高い商品は、いつまでに発注すればいい？");
  await expect(rows(page)).toHaveText([
    /^12\/1\s*12\/2・12\/3\s*21 件\s*14,016 円\s*菓子 8 件・日用品 7 件$/,
    /^12\/2\s*12\/3\s*32 件\s*32,506 円\s*日用品 23 件$/,
  ]);
  await expect(basis(page)).toContainText("期限までに発注しても、届く前に切れることがあります");
});

for (const scheme of ["light", "dark"] as const) {
  test(`T-690: 欠品リスクの答えは、${scheme === "light" ? "ライト" : "ダーク"}で自動検査（axe）の違反がない`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await login(page);
    for (const result of [PRODUCTS, { ...REASONS, top_reasons: TOP_REASONS }, STORES, DEADLINES]) {
      await page.unroute("**/api/chat");
      await answerWith(page, result);
      await ask(page, `質問 ${result.view}`);
      await expect(basis(page)).toBeVisible();
    }
    await expectNoViolations(page, `${scheme}・欠品リスク`);
  });
}

test("T-691: 答えの下に、残りの質問と「発注点の一覧を見る」が出る。A3 レポートのアイコンは出ない", async ({ page }) => {
  await answerWith(page, PRODUCTS);
  await login(page);
  await ask(page, "欠品リスクが高い商品は？");
  await expect(next(page).getByRole("button")).toHaveText(["欠品リスクが高いのはなぜ？", "欠品リスクが高い商品は、どの店舗に多い？", "欠品リスクが高い商品は、いつまでに発注すればいい？"]);
  await expect(exchange(page).getByRole("button", { name: "A3 レポートにする" })).toHaveCount(0);
  const request = page.waitForRequest("**/api/chat");
  await next(page).getByRole("button", { name: "欠品リスクが高いのはなぜ？" }).click();
  expect((await request).postDataJSON().question).toBe("欠品リスクが高いのはなぜ？");
  await next(page).getByRole("link", { name: "発注点の一覧を見る" }).click();
  await expect(page).toHaveURL(/\/reports#stock-reorder$/);
});

test("T-691: 1 店舗だけの答えには、店舗の名前を入れた質問が出て、「どの店舗に多い？」は出ない", async ({ page }) => {
  await answerWith(page, { ...REASONS, store_name: "新宿店" });
  await login(page);
  await ask(page, "新宿店で、欠品リスクが高いのはなぜ？");
  await expect(next(page).getByRole("button")).toHaveText(["新宿店で、欠品リスクが高い商品は？", "新宿店で、欠品リスクが高い商品は、いつまでに発注すればいい？"]);
  await expect(basis(page)).toContainText("店舗: 新宿店だけ");
});
