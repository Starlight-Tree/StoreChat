import AxeBuilder from "@axe-core/playwright";
import { expect, type Page } from "@playwright/test";

export async function login(page: Page) {
  await page.goto("/login");
  await page.getByLabel("メールアドレス").fill(process.env.E2E_EMAIL ?? "");
  await page.getByLabel("パスワード").fill(process.env.E2E_PASSWORD ?? "");
  await page.getByRole("button", { name: "ログイン", exact: true }).click();
  await expect(page.getByLabel("質問を入力")).toBeVisible();
}

export async function ask(page: Page, question: string) {
  await page.getByLabel("質問を入力").fill(question);
  await page.getByRole("button", { name: "送信" }).click();
}

/**
 * 画面の送り（答えのあとの smooth スクロール）が止まるまで待つ。
 * 送りの途中は、候補のボタンなどが入力欄の帯に半分隠れるので、大きさの検査（target-size）が、たまに違反を出す。
 * スクロールの位置が、続けて 6 回の描画で変わらなければ、止まったと見なす。
 */
export async function waitForScrollToSettle(page: Page) {
  await page.evaluate(
    () =>
      new Promise<void>((resolve) => {
        let last = -1;
        let still = 0;
        const tick = () => {
          const y = window.scrollY;
          still = y === last ? still + 1 : 0;
          last = y;
          if (still >= 6) resolve();
          else requestAnimationFrame(tick);
        };
        requestAnimationFrame(tick);
      }),
  );
}

/** 自動検査（axe。WCAG 2.2 の A・AA）。違反を「決まりの名前: 場所」の一覧にして、空であることを確かめる（失敗したとき、どこかが読める）。 */
export async function expectNoViolations(page: Page, state: string) {
  await waitForScrollToSettle(page);
  const { violations, passes } = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
    .analyze();
  // 検査が空振りしていない（決まりが 1 つ以上、当てはまって通っている）
  expect(passes.length, state).toBeGreaterThan(0);
  const found = violations.flatMap((violation) => violation.nodes.map((node) => `${violation.id}: ${node.target.join(" ")}`));
  expect(found, state).toEqual([]);
}
