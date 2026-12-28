// ガイド（C-15。docs/adr/0019-guide-mode.md）。AI は呼ばない。
// 画面の形は MixSim のガイドと同じ: 入口は右上のアイコンと、空の画面の入力欄の下のボタン。空の画面では、最初の質問を見出しの下に丸いボタンで並べる。
// 2 問目からは、入力欄の上のパネルに質問を 1 つずつ出し、選択肢は 1 行ずつの丸の付いた行で、押すとすぐ次へ進む。
// 選んだ質問と答えは、1 つずつ会話に残る（質問の文は答えと同じ見た目、選んだものは自分の吹き出し）。
// データは backend/e2e/fixture.sql（最終日 2026-11-30。11 月の売上は 新宿店 900・渋谷店 1,800。カテゴリは飲料だけ、予測は牛乳 1L だけ）。
import { expect, test, type Page } from "@playwright/test";
import { expectNoViolations, login } from "./helpers";

const panel = (page: Page) => page.getByRole("region", { name: "ガイドモード" });
/** いまの質問の選択肢（質問の文が名前のグループ） */
const options = (page: Page, prompt: string) => panel(page).getByRole("group", { name: prompt }).getByRole("button");
/** パネルの見出し（質問の文。押すと畳める） */
const head = (page: Page, prompt: string) => panel(page).getByRole("button", { name: prompt, exact: true });
const trail = (page: Page) => page.getByRole("list", { name: "決めた内容" });
/** 右上の丸いアイコン（押すと、ガイドの入・切） */
const modeIcon = (page: Page) => page.getByRole("button", { name: "ガイド", exact: true });
/** 質問の入力欄（form） */
const composer = (page: Page) => page.locator("form").filter({ has: page.getByLabel("質問を入力") });
/** 会話に残ったガイドの行。上から順に、質問の文は「Q:」、自分の吹き出しは「A:」を付ける */
const lines = (page: Page) =>
  page
    .getByRole("main")
    .evaluate((main) => [...main.querySelectorAll(".guide-said, .question")].map((line) => `${line.classList.contains("question") ? "A" : "Q"}:${line.textContent}`));

/** 空の画面の、入力欄の下の「ガイドモード」から入る */
async function openGuide(page: Page) {
  const start = page.getByRole("button", { name: "ガイドモード", exact: true });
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

test("T-129: 空の画面の「ガイドモード」でガイドに入ると、見出しの下に知りたいことの選択肢が出て、選ぶとパネルに切り替わる", async ({ page }) => {
  await login(page);
  // 入力欄の中には、ガイドのボタンを置かない。空の画面では、入力欄の下に「ガイドモード」
  await expect(composer(page).getByRole("button", { name: /ガイド/ })).toHaveCount(0);
  const start = page.getByRole("button", { name: "ガイドモード", exact: true });
  const [form, below] = [await composer(page).boundingBox(), await start.boundingBox()];
  expect(below!.y).toBeGreaterThanOrEqual(form!.y + form!.height);
  await expect(modeIcon(page)).toHaveAttribute("aria-pressed", "false");

  await openGuide(page);
  await expect(modeIcon(page)).toHaveAttribute("aria-pressed", "true");
  // 最初の質問は、見出しの下に、丸いボタンで横に並ぶ（MixSim の最初の画面と同じ）。入力欄と質問の例は隠す
  await expect(page.getByRole("heading", { name: "何の数字を見ますか？" })).toBeVisible();
  const first = options(page, "何の数字を見ますか？");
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

  // 右上のアイコンで切ると、空の画面（最初の画面のまとめ。docs/adr/0068-home-briefing.md）に戻る。もう一度押すと、最初の質問から
  await modeIcon(page).click();
  await expect(panel(page)).toBeHidden();
  await expect(modeIcon(page)).toHaveAttribute("aria-pressed", "false");
  await expect(page.getByRole("heading", { level: 1, name: "ほしのきマート 全店舗", exact: true })).toBeVisible();
  await modeIcon(page).click();
  await expect(page.getByRole("heading", { name: "何の数字を見ますか？" })).toBeVisible();
  await expect(options(page, "何の数字を見ますか？")).toHaveCount(8);
});

test("T-129: 会話の途中でも、右上のアイコンでガイドを入・切でき、最初の質問は入力欄の上のパネルに出る", async ({ page }) => {
  await login(page);
  await page.getByLabel("質問を入力").fill("月別の店舗売上を見せて");
  await page.keyboard.press("Enter");
  await expect(page.locator(".exchange .answer")).toBeVisible();
  // 会話が始まったら、入力欄の下の「ガイドモード」は出さない（入口は右上のアイコン）
  await expect(page.getByRole("button", { name: "ガイドモード", exact: true })).toHaveCount(0);

  await modeIcon(page).click();
  await expect(modeIcon(page)).toHaveAttribute("aria-pressed", "true");
  await expect(head(page, "何の数字を見ますか？")).toHaveAttribute("aria-expanded", "true");
  await expectStacked(page, "何の数字を見ますか？");
  await expect(page.getByLabel("質問を入力")).toBeVisible();

  await modeIcon(page).click();
  await expect(panel(page)).toBeHidden();
  await expect(modeIcon(page)).toHaveAttribute("aria-pressed", "false");
});

// T-169: 最初の選択肢を押すと、パネルが出る描画と、会話の幅になる描画が、別になっていた（1 描画だけ、空の画面の幅で出た）
test("T-169: 最初の選択肢を押した直後も、パネルが空の画面の幅で出る描画はない", async ({ page }) => {
  type Watch = { bad: number; stop: boolean };
  await login(page);
  await openGuide(page);
  // 描画のたびに、パネルが出ているのに、空の画面の印（data-empty）が付いたままの描画がないかを数える
  await page.evaluate(() => {
    const watch: Watch = { bad: 0, stop: false };
    (window as unknown as { watch: Watch }).watch = watch;
    const tick = () => {
      if (document.querySelector("#guide-options") && document.querySelector(".column")?.hasAttribute("data-empty")) watch.bad++;
      if (!watch.stop) requestAnimationFrame(tick);
    };
    requestAnimationFrame(tick);
  });
  await options(page, "何の数字を見ますか？").getByText("売上", { exact: true }).click();
  await expect(head(page, "どう分けて見ますか？")).toHaveAttribute("aria-expanded", "true");
  // 描画を何回か進める
  await page.evaluate(() => new Promise<void>((done) => requestAnimationFrame(() => requestAnimationFrame(() => requestAnimationFrame(() => done())))));
  const bad = await page.evaluate(() => {
    const watch = (window as unknown as { watch: Watch }).watch;
    watch.stop = true;
    return watch.bad;
  });
  expect(bad).toBe(0);
  // 入力欄も、同じ描画で出る
  await expect(page.getByLabel("質問を入力")).toBeVisible();
});

test("T-130: 選ぶたびに次の質問が出て、最後に、結果が会話に出る", async ({ page }) => {
  await login(page);
  await openGuide(page);
  await options(page, "何の数字を見ますか？").getByText("売上", { exact: true }).click();
  // 切り口は 1 つずつ聞く。押すとすぐ次へ進む
  await options(page, "どう分けて見ますか？").getByText("店舗別").click();
  const second = options(page, "もう 1 つ分けますか？");
  await expect(second).toHaveText(["分けない", "月別", "時間帯別", "地域別", "カテゴリ別", "商品別"]);
  await second.getByText("時間帯別").click();
  await expect(options(page, "いつの数字ですか？")).toHaveText(["今月", "先月", "直近 3 か月", "直近 4 週"]);
  await options(page, "いつの数字ですか？").getByText("今月", { exact: true }).click();
  await options(page, "ほかの月と比べますか？").getByText("比べない").click();

  const exchange = page.locator(".exchange").first();
  await expect(exchange.locator(".answer")).toHaveText("店舗別・時間帯別の売上です。");
  // 結果は、最後に選んだものの下に出る。条件から作った質問の文は、会話には出さない（履歴の題にだけ使う）
  await expect(exchange.locator(".question").last()).toHaveText("比べない");
  await expect(page.getByRole("main").getByText("売上を、店舗別・時間帯別に見る（今月）")).toHaveCount(0);
  await expect(page.locator(".history-item", { hasText: "売上を、店舗別・時間帯別に見る（今月）" }).first()).toBeVisible();
  await expect(exchange.getByRole("group", { name: "根拠" })).toContainText("2026-11-01");
  // 答えが出たら、ガイドは閉じる
  await expect(panel(page)).toBeHidden();
  await expect(trail(page)).toBeHidden();
});

test("T-130: 時間帯で分けたら、2 つ目の切り口に、組み合わせられないカテゴリ・商品を出さない", async ({ page }) => {
  await login(page);
  await openGuide(page);
  await options(page, "何の数字を見ますか？").getByText("売上", { exact: true }).click();
  await options(page, "どう分けて見ますか？").getByText("時間帯別").click();
  await expect(options(page, "もう 1 つ分けますか？")).toHaveText(["分けない", "月別", "店舗別", "地域別"]);
  await options(page, "もう 1 つ分けますか？").getByText("分けない").click();
  await expect(head(page, "いつの数字ですか？")).toBeVisible();
});

test("T-131: 決めた内容が、パネルと入力欄のあいだに「›」でつないで出て、押すと、そこから選び直せる", async ({ page }) => {
  await login(page);
  await openGuide(page);
  await options(page, "何の数字を見ますか？").getByText("売れ筋・死に筋").click();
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

  // 最初を押すと、最初から（会話に行が残っているので、入力欄の上のパネルに出る）
  await trail(page).getByRole("button", { name: "売れ筋・死に筋（選び直す）" }).click();
  await expect(options(page, "何の数字を見ますか？")).toHaveCount(8);
  await expect(trail(page)).toHaveCount(0);

  // Escape で閉じる
  await page.keyboard.press("Escape");
  await expect(panel(page)).toBeHidden();
});

test("T-132: 店長の画面では、店舗の選択肢とリピート率の選択肢が出ない", async ({ page }) => {
  await page.goto("/login");
  await page.getByLabel("メールアドレス").fill(process.env.E2E_MANAGER_EMAIL ?? "");
  await page.getByLabel("パスワード").fill(process.env.E2E_PASSWORD ?? "");
  await page.getByRole("button", { name: "ログイン", exact: true }).click();
  await expect(page.getByLabel("質問を入力")).toBeVisible();

  await openGuide(page);
  await expect(options(page, "何の数字を見ますか？")).toHaveCount(7);
  await expect(options(page, "何の数字を見ますか？").getByText("リピート率")).toHaveCount(0);

  // 予測は、店舗を聞かずに、担当の店舗になる
  await options(page, "何の数字を見ますか？").getByText("販売数の予測").click();
  await options(page, "どのカテゴリですか？").getByText("飲料").click();
  await options(page, "どの商品ですか？").getByText("牛乳 1L").click();
  await options(page, "何日先まで見ますか？").getByText("7 日先まで").click();

  const exchange = page.locator(".exchange").first();
  await expect(exchange.locator(".answer")).toHaveText("新宿店の牛乳 1L の、7 日先までの販売数の予測です。");
  await expect(exchange.locator(".question")).toHaveText(["販売数の予測", "飲料", "牛乳 1L", "7 日先まで"]);
  await expect(page.locator(".history-item", { hasText: "新宿店の牛乳 1L の販売数の予測を見る（7 日先まで）" }).first()).toBeVisible();
});

test("T-133: ガイドで出した結果が、会話の履歴に残り、開き直せる", async ({ page }) => {
  await login(page);
  await openGuide(page);
  await options(page, "何の数字を見ますか？").getByText("欠品が多い商品").click();
  await options(page, "いつの月ですか？").getByText("先月", { exact: true }).click();
  // 履歴の題は、条件から作った質問の文
  const question = "欠品が多い商品を見る（先月）";
  await expect(page.locator(".exchange .answer")).toBeVisible();
  const answer = await page.locator(".exchange .answer").textContent();

  await page.reload();
  await page.locator(".history-item", { hasText: question }).first().click();
  await expect(page.locator(".exchange .answer")).toHaveText(answer!);
});

test("T-145: 選ぶたびに、質問の文と選んだものが、会話に 1 つずつ残る。選び直すと足され、結果の前に閉じると消える", async ({ page }) => {
  await login(page);
  await openGuide(page);
  // 空の画面では、最初の質問は見出しに出す（会話の行はまだない）
  expect(await lines(page)).toEqual([]);

  // 選ぶと、質問の文と、選んだもの（自分の吹き出し）が残り、今の質問も会話の最後に出る（パネルの見出しと同じ文）
  await options(page, "何の数字を見ますか？").getByText("売れ筋・死に筋").click();
  await expect(head(page, "いつの数字ですか？")).toBeVisible();
  await expect.poll(() => lines(page)).toEqual(["Q:何の数字を見ますか？", "A:売れ筋・死に筋", "Q:いつの数字ですか？"]);
  await options(page, "いつの数字ですか？").getByText("今月", { exact: true }).click();
  await expect.poll(() => lines(page)).toEqual(["Q:何の数字を見ますか？", "A:売れ筋・死に筋", "Q:いつの数字ですか？", "A:今月", "Q:何件ずつ見ますか？"]);

  // 選び直すと、前の行は消さずに、「〜を選び直す」と、その質問を足す
  await trail(page).getByRole("button", { name: "今月（選び直す）" }).click();
  await options(page, "いつの数字ですか？").getByText("先月", { exact: true }).click();
  await options(page, "何件ずつ見ますか？").getByText("上位・下位 5 件").click();
  await expect(page.locator(".exchange .answer")).toBeVisible();
  const done = [
    "Q:何の数字を見ますか？",
    "A:売れ筋・死に筋",
    "Q:いつの数字ですか？",
    "A:今月",
    "Q:何件ずつ見ますか？",
    "A:今月を選び直す",
    "Q:いつの数字ですか？",
    "A:先月",
    "Q:何件ずつ見ますか？",
    "A:上位・下位 5 件",
  ];
  // 結果は、最後に選んだものの下に出る
  expect(await lines(page)).toEqual(done);

  // 質問の文は、答えと同じ見た目
  const look = (selector: string) =>
    page.locator(selector).first().evaluate((line) => {
      const style = getComputedStyle(line);
      return [style.fontSize, style.lineHeight, style.color, style.backgroundColor].join(" ");
    });
  expect(await look("main .guide-said")).toBe(await look("main .answer"));

  // 結果を出す前に閉じると、途中の行は消える
  await modeIcon(page).click();
  await expect.poll(() => lines(page)).toEqual([...done, "Q:何の数字を見ますか？"]);
  await options(page, "何の数字を見ますか？").getByText("売上", { exact: true }).click();
  await expect.poll(() => lines(page)).toEqual([...done, "Q:何の数字を見ますか？", "A:売上", "Q:どう分けて見ますか？"]);
  await page.keyboard.press("Escape");
  await expect(panel(page)).toBeHidden();
  await expect.poll(() => lines(page)).toEqual(done);
});

test("T-147: ガイドで出した会話を開き直すと、質問と答えの行も、同じに出る", async ({ page }) => {
  await login(page);
  await openGuide(page);
  await options(page, "何の数字を見ますか？").getByText("欠品が多い商品").click();
  await options(page, "いつの月ですか？").getByText("先月", { exact: true }).click();
  await expect(page.locator(".exchange .answer")).toBeVisible();
  const before = ["Q:何の数字を見ますか？", "A:欠品が多い商品", "Q:いつの月ですか？", "A:先月"];
  expect(await lines(page)).toEqual(before);

  // 開き直しても、条件から作った題の吹き出しは出さず、そのときの行がそのまま出る
  await page.reload();
  await page.locator(".history-item", { hasText: "欠品が多い商品を見る（先月）" }).first().click();
  await expect(page.locator(".exchange .answer")).toBeVisible();
  expect(await lines(page)).toEqual(before);
  await expect(page.getByRole("main").getByText("欠品が多い商品を見る（先月）")).toHaveCount(0);
});

test("T-148: 選び直しをくり返して 30 組を超えても、結果が出て、開き直すと、新しいほうの 30 組の行が出る", async ({ page }) => {
  await login(page);
  await openGuide(page);
  await options(page, "何の数字を見ますか？").getByText("欠品が多い商品").click();
  // 最初の質問から選び直すたびに、「〜を選び直す」と、選び直した答えの 2 組が増える。15 回で、結果の前に 31 組
  for (let i = 0; i < 15; i++) {
    await trail(page).getByRole("button", { name: "欠品が多い商品（選び直す）" }).click();
    await options(page, "何の数字を見ますか？").getByText("欠品が多い商品").click();
  }
  await options(page, "いつの月ですか？").getByText("先月", { exact: true }).click();
  await expect(page.locator(".exchange .answer")).toBeVisible();
  // その場の会話には、全部の行（32 組）が出たまま
  const all = await lines(page);
  expect(all).toHaveLength(64);
  expect(all.slice(-2)).toEqual(["Q:いつの月ですか？", "A:先月"]);

  // 開き直すと、新しいほうの 30 組（古いほうの 2 組を除いた行）が出る
  await page.reload();
  await page.locator(".history-item", { hasText: "欠品が多い商品を見る（先月）" }).first().click();
  await expect(page.locator(".exchange .answer")).toBeVisible();
  expect(await lines(page)).toEqual(all.slice(4));
});

test("T-153: 本部の選択肢の店舗が 1 つだけでも、画面は店長と見なさず、リピート率と店舗の選択肢を出す", async ({ page }) => {
  // 本部の選択肢を、店舗 1 つに差し替える（担当の店舗の番号は付かないまま）
  await page.route("**/api/catalog", async (route) => {
    const response = await route.fetch();
    const catalog = await response.json();
    await route.fulfill({ response, json: { ...catalog, stores: catalog.stores.slice(0, 1) } });
  });
  await login(page);
  await openGuide(page);
  await expect(options(page, "何の数字を見ますか？")).toHaveCount(8);
  await expect(options(page, "何の数字を見ますか？").getByText("リピート率")).toHaveCount(1);

  await options(page, "何の数字を見ますか？").getByText("販売数の予測").click();
  await options(page, "どのカテゴリですか？").getByText("飲料").click();
  await options(page, "どの商品ですか？").getByText("牛乳 1L").click();
  await expect(options(page, "どの店舗ですか？")).toHaveText(["全店舗の合計", "新宿店"]);
});

for (const scheme of ["light", "dark"] as const) {
  const name = scheme === "light" ? "ライト" : "ダーク";

  test.describe(name, () => {
    test.use({ colorScheme: scheme });

    test(`T-134: ガイドの画面は、キーボードだけで最後まで操作でき、自動検査の違反がない（${name}）`, async ({ page }) => {
      await login(page);
      const toggle = page.getByRole("button", { name: "ガイドモード" });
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
      await expect(page.locator(".exchange .question")).toHaveText(["売上", "月別", "分けない", "今月"]);
      await expect(page.locator(".exchange .answer")).toHaveText("月別の売上です。");
    });
  });
}

/** パネルの質問に、順に答える */
async function choose(page: Page, pairs: [string, string][]) {
  for (const [prompt, choice] of pairs) {
    await panel(page).getByRole("group", { name: prompt }).getByRole("button", { name: choice, exact: true }).click();
  }
}

const freeQuestion = "月別の店舗売上を見せて";

test("T-226: ガイドの途中で文章の質問をすると、そこまでの行の下に出て、今の質問はその下に続く", async ({ page }) => {
  await login(page);
  await openGuide(page);
  await choose(page, [["何の数字を見ますか？", "売上"]]);
  await page.getByLabel("質問を入力").fill(freeQuestion);
  await page.keyboard.press("Enter");
  await expect(page.locator(".exchange .answer")).toBeVisible();
  await expect.poll(() => lines(page)).toEqual(["Q:何の数字を見ますか？", "A:売上", `A:${freeQuestion}`, "Q:どう分けて見ますか？"]);

  // 結果を出しても、順番は変わらない
  await choose(page, [
    ["どう分けて見ますか？", "店舗別"],
    ["もう 1 つ分けますか？", "分けない"],
    ["いつの数字ですか？", "今月"],
    ["ほかの月と比べますか？", "比べない"],
  ]);
  await expect(page.locator(".exchange .answer")).toHaveCount(2);
  await expect.poll(() => lines(page)).toEqual([
    "Q:何の数字を見ますか？",
    "A:売上",
    `A:${freeQuestion}`,
    "Q:どう分けて見ますか？",
    "A:店舗別",
    "Q:もう 1 つ分けますか？",
    "A:分けない",
    "Q:いつの数字ですか？",
    "A:今月",
    "Q:ほかの月と比べますか？",
    "A:比べない",
  ]);
});

test("T-226: 途中で文章の質問をしたあと、結果の前に閉じると、途中の行は消える", async ({ page }) => {
  await login(page);
  await openGuide(page);
  await choose(page, [["何の数字を見ますか？", "売上"]]);
  await page.getByLabel("質問を入力").fill(freeQuestion);
  await page.keyboard.press("Enter");
  await expect(page.locator(".exchange .answer")).toBeVisible();
  await expect.poll(() => lines(page)).toEqual(["Q:何の数字を見ますか？", "A:売上", `A:${freeQuestion}`, "Q:どう分けて見ますか？"]);

  await modeIcon(page).click();
  await expect.poll(() => lines(page)).toEqual([`A:${freeQuestion}`]);
});

test("T-229: 答えを待つ間は、ガイドの選択肢を押せない", async ({ page }) => {
  // 答えを返さずに止めておき、待っている状態を作る
  let release = () => {};
  const held = new Promise<void>((resolve) => (release = resolve));
  await page.route("**/api/chat", async (route) => {
    await held;
    await route.continue();
  });
  await login(page);
  await openGuide(page);
  await choose(page, [["何の数字を見ますか？", "売上"]]);
  await page.getByLabel("質問を入力").fill(freeQuestion);
  await page.keyboard.press("Enter");
  const option = panel(page).getByRole("group", { name: "どう分けて見ますか？" }).getByRole("button", { name: "店舗別", exact: true });
  await expect(option).toBeDisabled();
  release();
  await expect(page.locator(".exchange .answer")).toBeVisible();
  await expect(option).toBeEnabled();
});
