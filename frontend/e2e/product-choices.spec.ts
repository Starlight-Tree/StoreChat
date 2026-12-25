// 商品を名指しした売上の候補（docs/adr/0071-product-sales.md）。候補を押すと、AI は呼ばず、ガイドの条件で答える。
// 質問の返事は、候補の数と並びを決めるために差し替える。データは backend/e2e/fixture.sql（101 牛乳 1L・102 緑茶 500ml）。
import { expect, test, type Page } from "@playwright/test";
import type { Catalog, ChatResponse, GuideRequest, ProductChoice, SalesResult } from "../lib/api";
import { ask, expectNoViolations, login } from "./helpers";

const card = (page: Page) => page.getByRole("group", { name: "商品の候補" });
const suggestions = (page: Page) => page.getByRole("group", { name: "次の質問の候補" });
const exchange = (page: Page, index: number) => page.locator(".exchange").nth(index);

const choice = (label: string, sales_amount: number, ids: number[], extra: Partial<ProductChoice> = {}): ProductChoice => ({
  label,
  sales_amount,
  question: `${label} の売上を、月別に見る（直近 3 か月）`,
  request: { topic: "sales", group_by: ["month"], period: "last_3_months", product_ids: ids, product_word: "牛乳" },
  ...extra,
});

/** 文章の質問の返事を、決めた内容にする。会話の番号は、画面が送ったものを返す */
async function replyWith(page: Page, reply: Omit<ChatResponse, "conversation_id">) {
  await page.route("**/api/chat", (route) =>
    route.fulfill({ json: { conversation_id: (route.request().postDataJSON() as { conversation_id: string }).conversation_id, ...reply } }),
  );
}

const clarify = (items: ProductChoice[], more = 0): Omit<ChatResponse, "conversation_id"> => ({
  outcome: "clarify",
  message: `「牛乳」に当てはまる商品が ${items.length + more} つあります。どれを見ますか？`,
  choices: { title: "売上の多い順", amount_label: "売上（直近 3 か月）", items, more },
});

const result = (extra: Partial<SalesResult> = {}): SalesResult => ({
  kind: "sales",
  metric: "sales_amount",
  group_by: ["month"],
  period: { from: "2026-09-01", to: "2026-11-30" },
  product_filter: { label: "牛乳 1L", word: "牛乳", products: [{ product_id: 101, product_name: "牛乳 1L" }] },
  rows: [
    { month: "2026-09", sales_amount: 3000 },
    { month: "2026-10", sales_amount: 1400 },
    { month: "2026-11", sales_amount: 2400 },
  ],
  ...extra,
});

test("T-561: 聞き返しの下の商品の候補を押すと、AI を呼ばずに、その商品の答えが同じ会話に出る", async ({ page }) => {
  await login(page);
  await replyWith(page, clarify([choice("牛乳 1L", 6800, [101]), choice("緑茶 500ml", 2100, [102])]));
  await ask(page, "牛乳の売上は？");
  await expect(card(page).getByRole("button")).toHaveText([/^牛乳 1L\s*6,800円$/, /^緑茶 500ml\s*2,100円$/, "ほかの商品名を入力"]);
  // 候補は、聞き返しの文の下で、次の質問の候補より上
  const order = await exchange(page, 0).evaluate((root) =>
    [...root.querySelectorAll('.answer, [aria-label="商品の候補"], [aria-label="次の質問の候補"]')].map((node) => node.getAttribute("aria-label") ?? "答え"),
  );
  expect(order).toEqual(["答え", "商品の候補", "次の質問の候補"]);

  const sent = page.waitForRequest("**/api/guide");
  await card(page).getByRole("button", { name: "牛乳 1L" }).click();
  expect((await sent).postDataJSON()).toMatchObject({ topic: "sales", group_by: ["month"], period: "last_3_months", product_ids: [101], product_word: "牛乳" });
  await expect(page.locator(".exchange")).toHaveCount(2);
  await expect(exchange(page, 1).locator(".question")).toHaveText("牛乳 1L の売上を、月別に見る（直近 3 か月）");
  await expect(exchange(page, 1).locator(".answer")).toHaveText("牛乳 1L の、月別の売上です。");

  // 候補は、いちばん新しい答えにだけ出る
  await expect(exchange(page, 0).getByRole("group", { name: "商品の候補" })).toHaveCount(0);
  await ask(page, "牛乳の売上は？");
  await expect(exchange(page, 2).getByRole("group", { name: "商品の候補" })).toBeVisible();
  await expect(card(page)).toHaveCount(1);
});

test("T-562: 商品の候補は、初めは 4 行で、「ほか n 商品を表示」で残りが開く", async ({ page }) => {
  await login(page);
  const total = choice("「牛乳」を含む 9 商品の合計", 21_834_000, [101, 102], { total: true });
  const items = [total, ...Array.from({ length: 8 }, (_, i) => choice(`牛乳 ${i + 1}`, 3_770_000 - i * 10_000, [101]))];
  await replyWith(page, clarify(items));
  await ask(page, "牛乳の売上は？");

  await expect(card(page)).toContainText("売上の多い順");
  await expect(card(page)).toContainText("売上（直近 3 か月）");
  await expect(card(page).getByRole("button")).toHaveText([
    /^「牛乳」を含む 9 商品の合計\s*2,183 万円$/,
    /^牛乳 1\s*377 万円$/,
    /^牛乳 2\s*376 万円$/,
    /^牛乳 3\s*375 万円$/,
    "ほか 5 商品を表示",
    "ほかの商品名を入力",
  ]);

  await expectNoViolations(page, "商品の候補");

  // キーボードで開いても、続きの行から選べる
  await card(page).getByRole("button", { name: "ほか 5 商品を表示" }).press("Enter");
  await expect(card(page).getByRole("button")).toHaveCount(10);
  await expect(card(page).getByRole("button", { name: /^牛乳 4/ })).toBeFocused();
  await expect(card(page).getByText(/名前を入力してください/)).toHaveCount(0);
});

test("T-562: 10 行を超える分は、名前の入力を勧める文になる", async ({ page }) => {
  await login(page);
  await replyWith(page, clarify(Array.from({ length: 10 }, (_, i) => choice(`お徳用 ${i + 1}`, 90_000 - i, [101])), 18));
  await ask(page, "お徳用の売上は？");
  await expect(card(page).getByText(/名前を入力してください/)).toHaveCount(0);
  await card(page).getByRole("button", { name: "ほか 24 商品を表示" }).click();
  // 10 商品と、「ほかの商品名を入力」
  await expect(card(page).getByRole("button")).toHaveCount(11);
  await expect(card(page)).toContainText("ほか 18 商品は、名前を入力してください。");
});

test("T-563: 「ほかの商品名を入力」を押すと、質問の入力欄に移る", async ({ page }) => {
  await login(page);
  await replyWith(page, clarify([choice("牛乳 1L", 6800, [101]), choice("緑茶 500ml", 2100, [102])]));
  await ask(page, "牛乳の売上は？");
  await expect(card(page)).toBeVisible();
  await expect(page.getByLabel("質問を入力")).toHaveAttribute("placeholder", "続けて質問する…");

  await card(page).getByRole("button", { name: "ほかの商品名を入力" }).click();
  await expect(page.getByLabel("質問を入力")).toBeFocused();
  await expect(page.getByLabel("質問を入力")).toHaveAttribute("placeholder", "商品名を入力…");
  await expect(page.locator(".exchange")).toHaveCount(1);

  // 送ると、入力欄の案内は元に戻る
  await ask(page, "緑茶 500ml");
  await expect(page.locator(".exchange")).toHaveCount(2);
  await expect(page.getByLabel("質問を入力")).toHaveAttribute("placeholder", "続けて質問する…");
});

test("T-564: 商品で絞った答えに、決め方の 1 行と根拠の商品が出て、次の質問の候補は商品を引き継ぐ", async ({ page }) => {
  await login(page);
  const note = "名前がちょうど「牛乳 1L」の商品で答えました。";
  await replyWith(page, { outcome: "answered", message: "牛乳 1L の、月別の売上です。", note, result: result() });
  await ask(page, "牛乳の売上は？");
  await expect(exchange(page, 0).getByRole("status")).toContainText(note);
  await expect(exchange(page, 0).locator(".answer")).toHaveText("牛乳 1L の、月別の売上です。");
  await expect(exchange(page, 0).getByRole("group", { name: "根拠" }).locator("span").first()).toHaveText("商品: 牛乳 1L");
  await expect(suggestions(page).getByRole("button")).toHaveText(["牛乳 1L の売上を、店舗別に見る（直近 3 か月）", "売れ筋・死に筋を見る（直近 3 か月・上位 10 件）"]);

  // 押すと、商品の番号と言葉が、ガイドの条件に付く
  const sent = page.waitForRequest("**/api/guide");
  await suggestions(page).getByRole("button", { name: "牛乳 1L の売上を、店舗別に見る（直近 3 か月）" }).click();
  const request = (await sent).postDataJSON() as GuideRequest;
  expect(request).toMatchObject({ topic: "sales", group_by: ["store"], period: "last_3_months", product_ids: [101], product_word: "牛乳" });
});

test("T-564: 今月の商品の売上でも、時間帯別でなく店舗別の候補が出る。合計なら、質問の文も合計になる", async ({ page }) => {
  await login(page);
  const month = { from: "2026-11-01", to: "2026-11-30" };
  const both = {
    label: "「牛乳」を含む 2 商品",
    word: "牛乳",
    products: [
      { product_id: 101, product_name: "牛乳 1L" },
      { product_id: 102, product_name: "緑茶 500ml" },
    ],
  };
  await replyWith(page, { outcome: "answered", message: "答えです。", result: result({ period: month, product_filter: both }) });
  await ask(page, "今月の牛乳の売上は？");
  await expect(suggestions(page).getByRole("button")).toHaveText(["「牛乳」を含む 2 商品の売上の合計を、店舗別に見る（今月）", "売れ筋・死に筋を見る（今月・上位 10 件）"]);
});

test("T-564: カテゴリが混ざる商品を並べた答えには、合計になる候補を出さない", async ({ page }) => {
  await page.route("**/api/catalog", async (route) => {
    const response = await route.fetch();
    const catalog = (await response.json()) as Catalog;
    catalog.products = catalog.products.map((product) => (product.product_id === 102 ? { ...product, category_id: 2 } : product));
    await route.fulfill({ response, json: catalog });
  });
  await login(page);
  const products = [
    { product_id: 101, product_name: "牛乳 1L" },
    { product_id: 102, product_name: "緑茶 500ml" },
  ];
  await replyWith(page, {
    outcome: "answered",
    message: "答えです。",
    result: result({
      group_by: ["product"],
      period: { from: "2026-11-01", to: "2026-11-30" },
      product_filter: { label: "「牛乳」を含む 2 商品", word: "牛乳", products },
      rows: products.map((product) => ({ ...product, sales_amount: 1000 })),
    }),
  });
  await ask(page, "今月の牛乳の商品別の売上は？");
  await expect(suggestions(page).getByRole("button")).toHaveText([
    "「牛乳」を含む 2 商品の売上を、商品別に見る（今月・前月比）",
    "売れ筋・死に筋を見る（今月・上位 10 件）",
  ]);
});
