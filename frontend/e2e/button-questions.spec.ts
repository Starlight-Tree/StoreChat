// 画面のボタンの質問と、その答え（C-08・C-18・N-01。docs/adr/0084-verified-questions.md）。
// ボタンの質問と、答えの集計（道具と引数）の組は backend/internal/chat/testdata/button-questions.json。API のテスト（T-707）と同じ表を見る。
import { readFileSync } from "node:fs";
import { expect, test, type Page, type Response } from "@playwright/test";
import type { Catalog, ChatResponse, MonthlyReport, SalesResult } from "../lib/api";
import { formatGrowth, monthLabel } from "../lib/format";
import { digestAsks, reportQuestion, type ReportView } from "../lib/report-summary";
import { riskAsks, riskQuestions } from "../lib/stockout-risk";
import { EXAMPLES, suggest } from "../lib/suggestions";
import { loginWithGoogle } from "./helpers";

type Role = "hq" | "manager";
/** 表の 1 行。input は、登録した集計の引数（使う項目だけ） */
type Row = {
  role: Role;
  button: string;
  question: string;
  tool: string;
  input: { store?: string; report?: string; view?: string; month?: string; period?: string; from?: string; to?: string; group_by?: string[]; compare?: string };
};

const rows: Row[] = JSON.parse(readFileSync(new URL("../../backend/internal/chat/testdata/button-questions.json", import.meta.url), "utf8"));
const VIEWS: ReportView[] = ["sales", "products", "stock", "members"];

// ---------- T-709: 画面が送る文 ----------

/** 2026 年 11 月の集計。売上は、yoy を渡さなければ、前年より減った。scope があれば、その店舗だけ */
const report = (scope?: MonthlyReport["scope"], yoy = 0.967) => ({ month: "2026-11", total: { sales_yoy: yoy }, scope }) as unknown as MonthlyReport;
const SHINJUKU = { store_id: 1, store_name: "新宿店" };
const SHIBUYA = { store_id: 2, store_name: "渋谷店" };

/** ボタンの名前と、送る文の組。まとめの 2 つの行 */
function homeAsks(store?: typeof SHINJUKU) {
  const names = [...digestAsks(report(store), true), ...riskAsks(60, store?.store_name).map((ask) => ({ ...ask, name: `在庫: ${ask.name.replace("60 件", "n 件")}` }))];
  return names.map(({ name, question }) => `${name} → ${question}`);
}
const tableAsks = (role: Role, buttons: RegExp) => rows.filter((row) => row.role === role && buttons.test(row.button)).map((row) => `${row.button} → ${row.question}`);
const questionsOf = (role: Role) => new Set(rows.filter((row) => row.role === role).map((row) => row.question));

test("T-709: まとめのボタンの名前と送る文は、本部でも店長でも、API と共有する表のとおり", () => {
  const home = /^(?!レポート|質問の例|答えの下|増えた月)/;
  expect(homeAsks()).toEqual(tableAsks("hq", home));
  expect(homeAsks(SHINJUKU)).toEqual(tableAsks("manager", home));
});

test("T-709: 画面が送る文は、全部、API と共有する表にある。表に、画面が送らない文は残っていない", () => {
  const viewQuestions = (store?: typeof SHINJUKU) => VIEWS.map((view) => reportQuestion(view, report(store)));
  // 「なぜ？」は、売上が減った月と増えた月で、文が違う
  const asked = (store?: typeof SHINJUKU) => [...digestAsks(report(store), true), ...digestAsks(report(store, 1.05), true), ...riskAsks(60, store?.store_name)].map(({ question }) => question);
  // 本部: 全店舗の質問・渋谷店を選んだレポートの質問・質問の例・欠品リスクの答えの下
  const hq = [...asked(), ...riskQuestions(), ...viewQuestions(), ...viewQuestions(SHIBUYA), ...EXAMPLES];
  expect(new Set(hq)).toEqual(questionsOf("hq"));
  const manager = [...asked(SHINJUKU), ...riskQuestions(SHINJUKU.store_name), ...viewQuestions(SHINJUKU)];
  expect(new Set(manager)).toEqual(questionsOf("manager"));
});

/** 店舗を選べる本部と、担当の店舗が 1 つの店長の、ガイドの選択肢 */
const catalog = (assigned?: number) =>
  ({ data_period: { from: "2024-01-01", to: "2026-11-30" }, stores: [SHINJUKU, SHIBUYA], products: [], categories: [], ...(assigned ? { assigned_store_id: assigned } : {}) }) as unknown as Catalog;
const NOVEMBER = { from: "2026-11-01", to: "2026-11-30" };
/** 渋谷店だけの答え。kind ごと */
const STORE_ANSWERS = [
  { kind: "sales", period: NOVEMBER, group_by: ["store"], compare: "previous_year", rows: [] },
  { kind: "sales", period: { from: "2025-12-01", to: "2026-11-30" }, group_by: ["month"], rows: [] },
  { kind: "sales_change", period: NOVEMBER },
  { kind: "ranking", period: NOVEMBER, top: [], bottom: [] },
  { kind: "stockouts", month: "2026-11", rows: [] },
  { kind: "inventory", month: "2026-11", rows: [] },
  { kind: "spend", month: "2026-11", rows: [] },
];
const answered = (result: object, scope?: typeof SHINJUKU) => ({ outcome: "answered", message: "", conversation_id: "", result, store_scope: scope }) as unknown as ChatResponse;

test("T-709: 本部が 1 店舗だけの答えを見たあとの候補は、同じ店舗の、表にある質問 3 つ。ガイド（全店舗）の候補は出ない", () => {
  for (const result of STORE_ANSWERS) {
    const next = suggest(answered(result, SHIBUYA), catalog());
    expect(next.length, result.kind).toBe(3);
    for (const item of next) {
      expect(item.request, item.label).toBeUndefined();
      expect(item.question).toBe(item.label);
      expect(item.label).toContain("渋谷店");
      expect(questionsOf("hq")).toContain(item.label);
    }
  }
  // もう答えた質問は出さない。月は、結果の期間から取る
  expect(suggest(answered({ kind: "ranking", period: { from: "2026-10-01", to: "2026-10-31" }, top: [], bottom: [] }, SHIBUYA), catalog()).map(({ label }) => label)).toEqual([
    "2026 年 10 月の渋谷店の売上を、前年の同じ月と比べて",
    "2026 年 10 月に渋谷店で欠品が多い商品を教えて",
    "2026 年 10 月の渋谷店の客数と客単価を教えて",
  ]);
});

test("T-709: 全店舗の答えと、店長の答えの候補は、今までどおりガイドの条件", () => {
  const ranking = { kind: "ranking", period: NOVEMBER, top: [], bottom: [] };
  for (const next of [suggest(answered(ranking), catalog()), suggest(answered(ranking, SHINJUKU), catalog(1))]) {
    expect(next.length).toBeGreaterThan(0);
    expect(next.every(({ request }) => request !== undefined)).toBe(true);
  }
});

// ---------- T-710・T-712: 押して、本物の API の答えを見る ----------

async function loginAsManager(page: Page) {
  await page.goto("/login");
  await page.getByLabel("メールアドレス").fill(process.env.E2E_MANAGER_EMAIL ?? "");
  await page.getByLabel("パスワード").fill(process.env.E2E_PASSWORD ?? "");
  await page.getByRole("button", { name: "ログイン", exact: true }).click();
  await expect(page.getByLabel("質問を入力")).toBeVisible();
}

/** DB にあるデータ。E2E の DB には在庫が無く、売上も前年の同じ月が無いことがある。手元の DB には、どちらもある */
type Data = { stock: boolean; lastYear: boolean; from: string };

async function dataOf(page: Page): Promise<Data> {
  const stock = (await page.request.get("/api/inventory/reorder-points")).ok();
  const { data_period } = (await (await page.request.get("/api/catalog")).json()) as Catalog;
  return { stock, lastYear: data_period.from <= "2025-11-01", from: data_period.from };
}

/** 最初の画面のボタンをそろえる。売上は前年より減ったことにし（「なぜ？」の文の向き）、在庫が無い DB では、在庫の行を出す。答えは差し替えない */
async function stubHome(page: Page, data: Data, store?: string) {
  await page.route("**/api/reports/monthly", async (route) => {
    const response = await route.fetch();
    const json = await response.json();
    json.total.sales_yoy = 0.9;
    await route.fulfill({ response, json });
  });
  if (!data.stock) {
    const item = { store_id: 1, store_name: store ?? "渋谷店", product_id: 101, product_name: "牛乳 1L", stock: 1, lost_sales: 600, order_by: "2026-12-01" };
    await page.route("**/api/inventory/reorder-points**", (route) =>
      route.fulfill({ json: { as_of: "2026-11-30", total: 1, out_of_stock: 0, high_risk: 1, medium_risk: 0, low_risk: 0, rows: [], top_risk: [item], top_out: [] } }),
    );
  }
}

async function openHome(page: Page) {
  await page.goto("/");
  await expect(page.getByRole("group", { name: "欠品リスクの質問" })).toBeVisible();
}

const exchange = (page: Page) => page.getByRole("main").locator(".exchange").last();
const basis = (page: Page) => exchange(page).getByRole("group", { name: "根拠" });

/** 登録した道具と、答えの種類 */
const KIND: Record<string, string> = {
  get_sales: "sales", get_sales_change: "sales_change", get_ranking: "ranking", get_forecast: "forecast", get_stockout_risk: "stockout_risk",
  "get_inventory stockouts": "stockouts", "get_customers spend": "spend", "get_customers repeat": "repeat",
};
const isAnswer = (response: Response) => /\/api\/chat$/.test(new URL(response.url()).pathname) && response.request().method() === "POST";

/** 押して、API の答えを受け取る */
async function press(page: Page, click: () => Promise<void>) {
  const waiting = page.waitForResponse(isAnswer);
  await click();
  const response = await waiting;
  expect(response.status()).toBe(200);
  return { question: response.request().postDataJSON().question as string, reply: (await response.json()) as ChatResponse };
}

/** 比べた売上の、結論の文。店舗 1 つなら、売上と差。ほかは、全体が減っていればいちばん減った行、増えていればいちばん増えた行を、先に言う */
function expectHeadline(result: SalesResult, store: string | undefined, message: string) {
  if (store && result.group_by[0] === "store") {
    expect(message).toMatch(new RegExp(`^${store}の${monthLabel(result.period.from.slice(0, 7))}の売上は .+円で、前年の同じ月(より .+円（.+%）(減り|増え)ました。|とほぼ同じです（.+%）。)$`));
    return;
  }
  const rows = result.rows.flatMap((row) => {
    const name = row.store_name ?? row.category_name ?? `${row.hour} 時`;
    return row.compare_amount ? [{ name, diff: row.sales_amount - row.compare_amount, growth: formatGrowth(row.sales_amount / row.compare_amount) }] : [];
  });
  const down = rows.reduce((sum, { diff }) => sum + diff, 0) < 0;
  const most = rows.reduce((a, b) => ((down ? b.diff < a.diff : b.diff > a.diff) ? b : a));
  expect(message).toContain(`${store ? `${store}で、` : ""}いちばん${down ? "減った" : "増えた"}のは、${most.name}（`);
  expect(message).toContain(`、${most.growth}）です。`);
}

/** 登録した集計の期間。言われていなければ undefined（どちらの DB も、データの最後の日は 2026-11-30） */
function periodOf({ month, from, to, period }: Row["input"]) {
  if (from && to) return { from, to };
  if (month || period === "this_month") return { from: `${month || "2026-11"}-01`, to: `${month || "2026-11"}-30` };
  return period === "last_month" ? { from: "2026-10-01", to: "2026-10-31" } : undefined;
}

/** 答えの種類・店舗・期間・文が、登録した集計のとおりで、画面にもそう出ているか。断りと聞き返しは通さない */
async function expectAnswer(page: Page, role: Role, { question, reply }: Awaited<ReturnType<typeof press>>, data: Data) {
  const found = rows.find((row) => row.role === role && row.question === question);
  expect(found, `表に無い質問: ${question}`).toBeDefined();
  const { tool, input } = found!;
  await expect(exchange(page).locator(".question")).toHaveText(question);
  await expect(exchange(page).locator(".answer")).toHaveText(reply.message);

  // データが無いときだけは、そのことを答える（聞き返しや「範囲の外」にはならない）
  if ((tool === "get_stockout_risk" && !data.stock) || (tool === "get_sales_change" && !data.lastYear)) {
    expect(reply.outcome, question).toBe("refused_no_data");
    expect(reply.message).toMatch(tool === "get_stockout_risk" ? /欠品リスクを出せません/ : /比べる期間のデータがない/);
    return;
  }
  expect(reply.outcome, `${question}: ${reply.message}`).toBe("answered");
  const result = reply.result!;
  expect(result.kind, question).toBe(KIND[tool] ?? KIND[`${tool} ${input.report}`]);

  // 店舗。店長は、質問に店舗の名前が無くても、担当の店舗だけ
  const store = input.store || (role === "manager" ? SHINJUKU.store_name : undefined);
  expect(reply.store_scope?.store_name, question).toBe(store);
  if (store) await expect(basis(page)).toContainText(`店舗: ${store}だけ`);
  else await expect(basis(page).getByText(/^店舗: .+だけ$/)).toHaveCount(0);

  // 期間
  if ("period" in result) {
    const period = periodOf(input) ?? result.period;
    // データの最初の日より前は、データのある日からになる
    if (period.from < data.from) period.from = data.from;
    expect(result.period, question).toEqual(period);
    await expect(basis(page)).toContainText(`期間: ${period.from} 〜 ${period.to}`);
  } else if ("month" in result) {
    const month = input.month || "2026-11";
    expect(result.month, question).toBe(month);
    await expect(basis(page)).toContainText(`月: ${monthLabel(month)}`);
    expect(reply.message).toContain(monthLabel(month));
  }

  switch (result.kind) {
    case "sales": {
      expect(result.group_by).toEqual(input.group_by);
      expect(result.compare ?? "none").toBe(input.compare);
      const line = result.group_by.length === 1 && result.group_by[0] === "month" && result.rows.length > 1;
      // E2E の DB には、時間帯別の売上が無い
      if (result.rows.length === 0) await expect(exchange(page)).toContainText("この期間のデータはありません。");
      else await expect(exchange(page).getByRole("img", { name: line ? "月別の売上の折れ線グラフ" : /売上の棒グラフ$/ })).toBeVisible();
      const compared = result.rows.some((row) => row.compare_amount);
      if (input.compare === "previous_year" && data.lastYear) expect(compared, question).toBe(true);
      if (compared) expectHeadline(result, input.store, reply.message);
      break;
    }
    case "stockout_risk":
      expect(result.view).toBe(input.view);
      break;
    case "forecast":
      expect(result.product.product_name).toContain("牛乳");
      expect(result.horizon_days).toBe(28);
      expect(reply.message).toContain("販売数の予測");
      break;
  }
}

for (const role of ["hq", "manager"] as const) {
  const who = role === "hq" ? "本部" : "店長";
  const enter = async (page: Page) => {
    // 1 人の 1 日の質問の上限があるので、本部は、ほかのテストと違う人にする
    if (role === "hq") await loginWithGoogle(page);
    else await loginAsManager(page);
    return dataOf(page);
  };

  test(`T-710: 最初の画面のボタンを全部押すと、${who}の答えの種類・店舗・期間・文が、ボタンの質問と合う`, async ({ page }) => {
    test.setTimeout(180_000);
    const data = await enter(page);
    await stubHome(page, data, role === "manager" ? SHINJUKU.store_name : undefined);
    const seen: string[] = [];
    for (const name of ["質問の例", "欠品リスクの質問"]) {
      await openHome(page);
      const buttons = page.getByRole("group", { name }).getByRole("button");
      const count = await buttons.count();
      for (let i = 0; i < count; i++) {
        await openHome(page);
        const answer = await press(page, () => buttons.nth(i).click());
        await expectAnswer(page, role, answer, data);
        seen.push(answer.question);
      }
    }
    // 売上のグラフの上の「なぜ？」
    await openHome(page);
    const why = await press(page, () => page.locator(".home-trend").getByRole("button", { name: "なぜ？" }).click());
    await expectAnswer(page, role, why, data);
    // まとめのボタンを、残らず押した（答えの下にだけ出る「どの商品が？」と、レポート・質問の例・売上が増えた月の「なぜ？」は除く）
    expect(new Set([...seen, why.question])).toEqual(new Set(rows.filter((row) => row.role === role && !/^(レポート|質問の例|答えの下|増えた月)/.test(row.button)).map((row) => row.question)));
  });

  test(`T-710: レポートの 4 つのページの「くわしく質問する」を送ると、${who}の答えが、質問と合う`, async ({ page }) => {
    test.setTimeout(90_000);
    const data = await enter(page);
    for (const view of VIEWS) {
      await expectAnswer(page, role, await askFromReport(page, `/reports#${view}`), data);
    }
  });
}

test("T-710: まとめに売上の行が無いときの、質問の例を全部押すと、答えが質問と合う", async ({ page }) => {
  test.setTimeout(90_000);
  await loginWithGoogle(page);
  const data = await dataOf(page);
  await page.route("**/api/reports/monthly", async (route) => {
    const response = await route.fetch();
    const json = await response.json();
    json.total = { ...json.total, sales_yoy: 1, customers_yoy: 1, spend_yoy: 1 };
    await route.fulfill({ response, json });
  });
  for (const example of EXAMPLES) {
    await page.goto("/");
    const answer = await press(page, () => page.getByRole("group", { name: "質問の例" }).getByRole("button", { name: example, exact: true }).click());
    expect(answer.question).toBe(example);
    await expectAnswer(page, "hq", answer, data);
  }
});

/** レポートの「くわしく質問する」を押し、入力欄に入った質問をそのまま送る */
async function askFromReport(page: Page, path: string) {
  // # だけの違いでは読み直さないので、いったん離れる
  await page.goto("about:blank");
  await page.goto(path);
  await page.getByRole("link", { name: "くわしく質問する" }).click();
  await expect(page.getByLabel("質問を入力")).not.toHaveValue("");
  return press(page, () => page.getByRole("button", { name: "送信" }).click());
}

test("T-712: レポートで店舗を選んで「くわしく質問する」を押すと、4 つのページとも、その店舗だけの答えになる。候補も同じ店舗", async ({ page }) => {
  test.setTimeout(90_000);
  await loginWithGoogle(page);
  const data = await dataOf(page);
  for (const view of VIEWS) {
    const answer = await askFromReport(page, `/reports?month=2026-11&store_id=2#${view}`);
    expect(answer.question).toContain("渋谷店");
    await expectAnswer(page, "hq", answer, data);
    await expect(exchange(page)).not.toContainText("新宿店");
    const next = exchange(page).getByRole("group", { name: "次の質問の候補" }).getByRole("button");
    await expect(next).toHaveCount(3);
    for (const text of await next.allInnerTexts()) expect(text).toContain("渋谷店");
  }
});
