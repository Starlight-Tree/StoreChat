import AxeBuilder from "@axe-core/playwright";
import { expect, type Page } from "@playwright/test";

export async function login(page: Page) {
  await page.goto("/login");
  await page.getByLabel("メールアドレス").fill(process.env.E2E_EMAIL ?? "");
  await page.getByLabel("パスワード").fill(process.env.E2E_PASSWORD ?? "");
  await page.getByRole("button", { name: "ログイン" }).click();
  await expect(page.getByLabel("質問を入力")).toBeVisible();
}

export async function ask(page: Page, question: string) {
  await page.getByLabel("質問を入力").fill(question);
  await page.getByRole("button", { name: "送信" }).click();
}

/** 自動検査（axe。WCAG 2.2 の A・AA）。違反を「決まりの名前: 場所」の一覧にして、空であることを確かめる（失敗したとき、どこかが読める）。 */
export async function expectNoViolations(page: Page, state: string) {
  const { violations, passes } = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
    .analyze();
  // 検査が空振りしていない（決まりが 1 つ以上、当てはまって通っている）
  expect(passes.length, state).toBeGreaterThan(0);
  const found = violations.flatMap((violation) => violation.nodes.map((node) => `${violation.id}: ${node.target.join(" ")}`));
  expect(found, state).toEqual([]);
}
