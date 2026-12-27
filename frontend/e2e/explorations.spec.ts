// 調べた質問の採用（docs/adr/0075-adopted-queries.md）。採用できる人は、E2E の本部のアカウント（scripts/e2e.sh の EXPLORATION_REVIEWERS）。
// Claude と調べる AI は、backend/e2e/fakeai の決まった返事。質問の後ろに番号を付けて、ほかのテストの採用と混ざらないようにする
import { randomUUID } from "node:crypto";
import { expect, test, type Page } from "@playwright/test";
import { ask, expectNoViolations, login, loginWithGoogle } from "./helpers";

const NAME = process.env.E2E_NAME ?? "";
const MANAGER_EMAIL = process.env.E2E_MANAGER_EMAIL ?? "";
const DENIED = "調べた質問を見られるのは、決められたアカウントだけです。";
const VERIFIED = "人が確かめた SQL で調べました。";
const UNVERIFIED = "確かめていない答えです。用意した集計に無いので、AI が SQL を書いて調べました。";

const unique = (question: string) => `${question}（${randomUUID().slice(0, 8)}）`;
const answer = (page: Page) => page.locator(".exchange").last().locator(".answer");
const reviewLink = (page: Page) => page.getByRole("link", { name: "調べた質問" });
const card = (page: Page, question: string) => page.getByRole("region", { name: question, exact: true });
const tab = (page: Page, name: string) => page.getByRole("group", { name: "見たかどうか" }).getByRole("button", { name: new RegExp(`^${name}`) });

/** 質問して、調べた答えが返るのを待つ */
async function explore(page: Page, question: string, message = UNVERIFIED) {
  await page.goto("/");
  await ask(page, question);
  await expect(answer(page)).toHaveText(message);
}

async function openReviews(page: Page) {
  await page.goto("/explorations");
  await expect(page.getByRole("heading", { name: "調べた質問", level: 1 })).toBeVisible();
}

test("T-599: 採用・使わない・取り消す・戻すを選ぶと、その並びに移る", async ({ page }) => {
  const question = unique("カテゴリごとの、今月の欠品率は？");
  await login(page);
  await explore(page, question);
  await openReviews(page);

  // まだ見ていない: 答えの表と、使った SQL が、開いたまま並ぶ
  await expect(tab(page, "まだ見ていない")).toHaveAttribute("aria-pressed", "true");
  const item = card(page, question);
  await expect(item.getByRole("table")).toContainText("日用品");
  await expect(item).toContainText("期間 2026-11-01 〜 2026-11-30");
  await expect(item).toContainText("BETWEEN '2026-11-01' AND '2026-11-30'");
  await expect(item.locator("mark")).toHaveText(["'2026-11-01'", "'2026-11-30'"]);

  await item.getByRole("button", { name: "採用", exact: true }).click();
  await expect(card(page, question)).toHaveCount(0);
  await tab(page, "採用した").click();
  await expect(card(page, question)).toBeVisible();

  await card(page, question).getByRole("button", { name: "取り消す" }).click();
  await expect(card(page, question)).toHaveCount(0);
  await tab(page, "まだ見ていない").click();
  await card(page, question).getByRole("button", { name: "使わない" }).click();
  await expect(card(page, question)).toHaveCount(0);
  await tab(page, "使わない").click();
  await card(page, question).getByRole("button", { name: "戻す" }).click();
  await tab(page, "まだ見ていない").click();
  await expect(card(page, question)).toBeVisible();

  // 開き直しても、同じ並び
  await page.reload();
  await expect(card(page, question)).toBeVisible();
});

test("T-599: 採用できない SQL は、理由が出て「採用」を押せない。変えられなかったときは、そのことが出て、並びは変わらない", async ({ page }) => {
  const byYear = unique("2025 年と 2026 年の、売上の合計を比べて");
  const question = unique("カテゴリごとの、今月の欠品率は？");
  await login(page);
  await explore(page, byYear);
  await explore(page, question);
  await openReviews(page);
  await expect(card(page, byYear).getByRole("button", { name: "採用", exact: true })).toBeDisabled();
  await expect(card(page, byYear)).toContainText("行ごとに期間が違うので、採用できません。");

  await page.route("**/api/explorations/**", (route) =>
    route.fulfill({ status: 409, json: { code: "conflict", message: "採用できるのは 50 件までです。使わないものを取り消してください。" } }),
  );
  await card(page, question).getByRole("button", { name: "採用", exact: true }).click();
  await expect(card(page, question).getByRole("alert")).toHaveText("採用できるのは 50 件までです。使わないものを取り消してください。");
  await expect(card(page, question).getByRole("button", { name: "採用", exact: true })).toBeEnabled();
});

test("T-600: メニューの「調べた質問」は、採用できる人にだけ出る。ほかの本部と店長には、断りの文が出る", async ({ page, browser }) => {
  await login(page);
  await page.getByRole("button", { name: NAME, exact: true }).click();
  await reviewLink(page).click();
  await expect(page.getByRole("heading", { name: "調べた質問", level: 1 })).toBeVisible();

  const denied = async (other: Page) => {
    await other.goto("/explorations");
    await expect(other.getByText(DENIED)).toBeVisible();
    await expect(other.getByRole("table")).toHaveCount(0);
  };
  const google = await browser.newPage();
  const email = await loginWithGoogle(google);
  await google.getByRole("button", { name: email.split("@")[0] ?? "", exact: true }).click();
  await expect(google.getByRole("link", { name: "利用状況" })).toBeVisible();
  await expect(reviewLink(google)).toHaveCount(0);
  await denied(google);
  await google.close();

  const manager = await browser.newPage();
  await manager.goto("/login");
  await manager.getByLabel("メールアドレス").fill(MANAGER_EMAIL);
  await manager.getByLabel("パスワード").fill(process.env.E2E_PASSWORD ?? "");
  await manager.getByRole("button", { name: "ログイン", exact: true }).click();
  await expect(manager.getByLabel("質問を入力")).toBeVisible();
  await denied(manager);
  await manager.close();
});

for (const scheme of ["light", "dark"] as const) {
  test(`T-601: 採用した SQL で答えると、確かめ済みの印と、確かめた質問が出る（${scheme === "light" ? "ライト" : "ダーク"}）`, async ({ page }) => {
    const question = unique("カテゴリごとの、今月の欠品率は？");
    await page.emulateMedia({ colorScheme: scheme });
    await login(page);
    await explore(page, question);
    await openReviews(page);
    await expect(card(page, question)).toBeVisible();
    await expectNoViolations(page, `${scheme}・調べた質問`);
    await card(page, question).getByRole("button", { name: "採用", exact: true }).click();
    await expect(card(page, question)).toHaveCount(0);

    await explore(page, question, VERIFIED);
    const exchange = page.locator(".exchange").last();
    await expect(exchange.getByText("確かめ済み", { exact: true })).toBeVisible();
    await expect(exchange.getByText("確かめていない答え", { exact: true })).toHaveCount(0);
    await expect(exchange.getByRole("group", { name: "根拠" })).toContainText(`確かめた質問: ${question}`);
    await expectNoViolations(page, `${scheme}・確かめ済みの答え`);

    // 見本は 50 件までなので、片付ける
    await openReviews(page);
    await tab(page, "採用した").click();
    await card(page, question).getByRole("button", { name: "取り消す" }).click();
    await expect(card(page, question)).toHaveCount(0);
  });
}
