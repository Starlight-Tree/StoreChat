// ガイドモード（C-15。docs/adr/0019-guide-mode.md）。AI は呼ばない。
// 画面の形は MixSim のガイドと同じ: 入口は右上のアイコンと、空の画面の入力欄の下のボタン。空の画面では、最初の質問を見出しの下に丸いボタンで並べる。
// 2 問目からは、入力欄の上のパネルに質問を 1 つずつ出し、選択肢は 1 行ずつの丸の付いた行で、押すとすぐ次へ進む。
// データは backend/e2e/fixture.sql（最終日 2026-11-30。11 月の売上は 新宿店 900・渋谷店 1,800。カテゴリは飲料だけ、予測は牛乳 1L だけ）。
import { expect, test, type Page } from "@playwright/test";
import { expectNoViolations, login } from "./helpers";

const panel = (page: Page) => page.getByRole("region", { name: "ガイドで調べる" });
/** いまの質問の選択肢（質問の文が名前のグループ） */
const options = (page: Page, prompt: string) => panel(page).getByRole("group", { name: prompt }).getByRole("button");
/** パネルの見出し（質問の文。押すと畳める） */
const head = (page: Page, prompt: string) => panel(page).getByRole("button", { name: prompt, exact: true });
const trail = (page: Page) => page.getByRole("list", { name: "決めた内容" });
/** 右上の丸いアイコン（押すと、ガイドの入・切） */
const modeIcon = (page: Page) => page.getByRole("button", { name: "ガイドモード" });
/** 質問の入力欄（form） */
const composer = (page: Page) => page.locator("form").filter({ has: page.getByLabel("質問を入力") });

/** 空の画面の、入力欄の下の「ガイドで調べる」から入る */
async function openGuide(page: Page) {
  const start = page.getByRole("button", { name: "ガイドで調べる", exact: true });
  // 選択肢を読み終えるまでは、押せない
  await expect(start).toBeEnabled();
  await start.click();
  await expect(panel(page)).toBeVisible();
}

/** 縦に 1 行ずつ並んでいるか（パネルの選択肢） */
async function expectStacked(page: Page, prompt: string) {
  const [first, second] = await Promise.all([0, 1].map((i) => options(page, prompt).nth(i).boundingBox()));
  expect(second!.y).toBeGreaterThan(first!.y + first!.height - 1);
  expect(Math.abs(second!.x - first!.x)).toBeLessThan(1);
}

test("T-129: 空の画面の「ガイドで調べる」でガイドに入ると、見出しの下に知りたいことの選択肢が出て、選ぶとパネルに切り替わる", async ({ page }) => {
  await login(page);
  // 入力欄の中には、ガイドのボタンを置かない。空の画面では、入力欄の下に「ガイドで調べる」
  await expect(composer(page).getByRole("button", { name: /ガイド/ })).toHaveCount(0);
  const start = page.getByRole("button", { name: "ガイドで調べる", exact: true });
  const [form, below] = [await composer(page).boundingBox(), await start.boundingBox()];
  expect(below!.y).toBeGreaterThanOrEqual(form!.y + form!.height);
  await expect(modeIcon(page)).toHaveAttribute("aria-pressed", "false");

  await openGuide(page);
  await expect(modeIcon(page)).toHaveAttribute("aria-pressed", "true");
  // 最初の質問は、見出しの下に、丸いボタンで横に並ぶ（MixSim の最初の画面と同じ）。入力欄と質問の例は隠す
  await expect(page.getByRole("heading", { name: "何の数字を見ますか？" })).toBeVisible();
  const first = options(page, "知りたいことを選んでください");
  await expect(first).toHaveCount(8);
  const [a, b] = [await first.nth(0).boundingBox(), await first.nth(1).boundingBox()];
  expect(Math.abs(a!.y - b!.y)).toBeLessThan(1);
  expect(b!.x).toBeGreaterThan(a!.x + a!.width - 1);
  await expect(page.getByLabel("質問を入力")).toBeHidden();
  await expect(page.getByRole("group", { name: "質問の例" })).toBeHidden();

  // 1 つ選ぶと、入力欄の上のパネル（質問の見出しと、1 行ずつの選択肢）に切り替わる
  await first.getByText("売上", { exact: true }).click();
  await expect(head(page, "どう分けて見ますか？")).toHaveAttribute("aria-expanded", "true");
  await expectStacked(page, "どう分けて見ますか？");
  await expect(page.getByLabel("質問を入力")).toBeVisible();
  // 「次へ」「戻る」「やり直す」「閉じる」は置かない
  for (const name of ["次へ", "戻る", "やり直す", "閉じる"]) {
    await expect(panel(page).getByRole("button", { name, exact: true })).toHaveCount(0);
  }
  // 見出しを押すと畳め、もう一度押すと開く
  await head(page, "どう分けて見ますか？").click();
  await expect(head(page, "どう分けて見ますか？")).toHaveAttribute("aria-expanded", "false");
  await expect(options(page, "どう分けて見ますか？")).toHaveCount(0);
  await head(page, "どう分けて見ますか？").click();
  await expect(options(page, "どう分けて見ますか？")).toHaveCount(6);

  // 右上のアイコンで切ると、空の画面に戻る。もう一度押すと、最初の質問から
  await modeIcon(page).click();
  await expect(panel(page)).toBeHidden();
  await expect(modeIcon(page)).toHaveAttribute("aria-pressed", "false");
  await expect(page.getByRole("heading", { name: "何を知りたいですか？" })).toBeVisible();
  await modeIcon(page).click();
  await expect(page.getByRole("heading", { name: "何の数字を見ますか？" })).toBeVisible();
  await expect(options(page, "知りたいことを選んでください")).toHaveCount(8);
});

test("T-129: 会話の途中でも、右上のアイコンでガイドを入・切でき、最初の質問は入力欄の上のパネルに出る", async ({ page }) => {
  await login(page);
  await page.getByLabel("質問を入力").fill("月別の店舗売上を見せて");
  await page.keyboard.press("Enter");
  await expect(page.locator(".exchange .answer")).toBeVisible();
  // 会話が始まったら、入力欄の下の「ガイドで調べる」は出さない（入口は右上のアイコン）
  await expect(page.getByRole("button", { name: "ガイドで調べる", exact: true })).toHaveCount(0);

  await modeIcon(page).click();
  await expect(modeIcon(page)).toHaveAttribute("aria-pressed", "true");
  await expect(head(page, "知りたいことを選んでください")).toHaveAttribute("aria-expanded", "true");
  await expectStacked(page, "知りたいことを選んでください");
  await expect(page.getByLabel("質問を入力")).toBeVisible();

  await modeIcon(page).click();
  await expect(panel(page)).toBeHidden();
  await expect(modeIcon(page)).toHaveAttribute("aria-pressed", "false");
});

test("T-130: 選ぶたびに次の質問が出て、最後に、結果が会話に出る", async ({ page }) => {
  await login(page);
  await openGuide(page);
  await options(page, "知りたいことを選んでください").getByText("売上", { exact: true }).click();
  // 切り口は 1 つずつ聞く。押すとすぐ次へ進む
  await options(page, "どう分けて見ますか？").getByText("店舗別").click();
  const second = options(page, "もう 1 つ分けますか？");
  await expect(second).toHaveText(["分けない", "月別", "時間帯別", "地域別", "カテゴリ別", "商品別"]);
  await second.getByText("時間帯別").click();
  await expect(options(page, "いつの数字ですか？")).toHaveText(["今月", "先月", "直近 3 か月", "直近 4 週"]);
  await options(page, "いつの数字ですか？").getByText("今月", { exact: true }).click();
  await options(page, "ほかの月と比べますか？").getByText("比べない").click();

  const exchange = page.locator(".exchange").first();
  await expect(exchange.locator(".question")).toHaveText("売上を、店舗別・時間帯別に見る（今月）");
  await expect(exchange.locator(".answer")).toHaveText("店舗別・時間帯別の売上です。");
  await expect(exchange.getByRole("group", { name: "根拠" })).toContainText("2026-11-01");
  // 答えが出たら、ガイドは閉じる
  await expect(panel(page)).toBeHidden();
  await expect(trail(page)).toBeHidden();
});

test("T-130: 時間帯で分けたら、2 つ目の切り口に、組み合わせられないカテゴリ・商品を出さない", async ({ page }) => {
  await login(page);
  await openGuide(page);
  await options(page, "知りたいことを選んでください").getByText("売上", { exact: true }).click();
  await options(page, "どう分けて見ますか？").getByText("時間帯別").click();
  await expect(options(page, "もう 1 つ分けますか？")).toHaveText(["分けない", "月別", "店舗別", "地域別"]);
  await options(page, "もう 1 つ分けますか？").getByText("分けない").click();
  await expect(head(page, "いつの数字ですか？")).toBeVisible();
});

test("T-131: 決めた内容が、パネルと入力欄のあいだに「›」でつないで出て、押すと、そこから選び直せる", async ({ page }) => {
  await login(page);
  await openGuide(page);
  await options(page, "知りたいことを選んでください").getByText("売れ筋・死に筋").click();
  await options(page, "いつの数字ですか？").getByText("今月", { exact: true }).click();
  await expect(head(page, "何件ずつ見ますか？")).toBeVisible();
  await expect(trail(page).getByRole("button")).toHaveText(["売れ筋・死に筋", "今月"]);

  // パネルの下、入力欄の上にある
  const card = await panel(page).locator(".guide-card").boundingBox();
  const list = await trail(page).boundingBox();
  const composer = await page.getByLabel("質問を入力").boundingBox();
  expect(list!.y).toBeGreaterThanOrEqual(card!.y + card!.height);
  expect(list!.y + list!.height).toBeLessThanOrEqual(composer!.y);
  // 2 つ目からは、前に「›」が付く
  const separator = await trail(page).getByRole("listitem").nth(1).evaluate((li) => getComputedStyle(li, "::before").content);
  expect(separator).toContain("›");

  // 2 つ目を押すと、その質問から選び直す
  await trail(page).getByRole("button", { name: "今月（選び直す）" }).click();
  await expect(head(page, "いつの数字ですか？")).toBeVisible();
  await expect(trail(page).getByRole("button")).toHaveText(["売れ筋・死に筋"]);

  // 最初を押すと、最初から（空の画面なので、見出しの下の丸いボタンに戻る）
  await trail(page).getByRole("button", { name: "売れ筋・死に筋（選び直す）" }).click();
  await expect(options(page, "知りたいことを選んでください")).toHaveCount(8);
  await expect(trail(page)).toHaveCount(0);

  // Escape で閉じる
  await page.keyboard.press("Escape");
  await expect(panel(page)).toBeHidden();
});

test("T-132: 店長の画面では、店舗の選択肢とリピート率の選択肢が出ない", async ({ page }) => {
  await page.goto("/login");
  await page.getByLabel("メールアドレス").fill(process.env.E2E_MANAGER_EMAIL ?? "");
  await page.getByLabel("パスワード").fill(process.env.E2E_PASSWORD ?? "");
  await page.getByRole("button", { name: "ログイン" }).click();
  await expect(page.getByLabel("質問を入力")).toBeVisible();

  await openGuide(page);
  await expect(options(page, "知りたいことを選んでください")).toHaveCount(7);
  await expect(options(page, "知りたいことを選んでください").getByText("リピート率")).toHaveCount(0);

  // 予測は、店舗を聞かずに、担当の店舗になる
  await options(page, "知りたいことを選んでください").getByText("販売数の予測").click();
  await options(page, "どのカテゴリですか？").getByText("飲料").click();
  await options(page, "どの商品ですか？").getByText("牛乳 1L").click();
  await options(page, "何日先まで見ますか？").getByText("7 日先まで").click();

  const exchange = page.locator(".exchange").first();
  await expect(exchange.locator(".question")).toHaveText("新宿店の牛乳 1L の販売数の予測を見る（7 日先まで）");
  await expect(exchange.locator(".answer")).toHaveText("新宿店の牛乳 1L の、7 日先までの販売数の予測です。");
});

test("T-133: ガイドで出した結果が、会話の履歴に残り、開き直せる", async ({ page }) => {
  await login(page);
  await openGuide(page);
  await options(page, "知りたいことを選んでください").getByText("欠品が多い商品").click();
  await options(page, "いつの月ですか？").getByText("先月", { exact: true }).click();
  const question = "欠品が多い商品を見る（先月）";
  await expect(page.locator(".exchange .question")).toHaveText(question);
  await expect(page.locator(".exchange .answer")).toBeVisible();

  await page.reload();
  await page.locator(".history-item", { hasText: question }).first().click();
  await expect(page.locator(".exchange .question")).toHaveText(question);
  await expect(page.locator(".exchange .answer")).toBeVisible();
});

for (const scheme of ["light", "dark"] as const) {
  const name = scheme === "light" ? "ライト" : "ダーク";

  test.describe(name, () => {
    test.use({ colorScheme: scheme });

    test(`T-134: ガイドの画面は、キーボードだけで最後まで操作でき、自動検査の違反がない（${name}）`, async ({ page }) => {
      await login(page);
      const toggle = page.getByRole("button", { name: "ガイドで調べる" });
      await expect(toggle).toBeEnabled();
      await toggle.focus();
      await page.keyboard.press("Enter");
      await expect(panel(page)).toBeVisible();
      // 開くと、最初の選択肢にフォーカスが移る。質問が変わるたびに、また最初の選択肢へ
      await expect(page.locator(":focus")).toHaveText("売上");
      await expectNoViolations(page, "ガイドを開いたとき");

      await page.keyboard.press("Enter");
      await expect(page.locator(":focus")).toHaveText("月別");
      await page.keyboard.press("Enter");
      await expect(page.locator(":focus")).toHaveText("分けない");
      await expectNoViolations(page, "決めた内容が出ているとき");
      await page.keyboard.press("Enter");
      await expect(page.locator(":focus")).toHaveText("今月");
      // 月の切り口があるので、比べる質問は出ずに、答えになる
      await page.keyboard.press("Enter");
      await expect(page.locator(".exchange .question")).toHaveText("売上を、月別に見る（今月）");
      await expect(page.locator(".exchange .answer")).toHaveText("月別の売上です。");
    });
  });
}
