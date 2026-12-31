import AxeBuilder from "@axe-core/playwright";
import { randomUUID } from "node:crypto";
import { expect, type Page } from "@playwright/test";

export async function login(page: Page) {
  await page.goto("/login");
  await page.getByLabel("メールアドレス").fill(process.env.E2E_EMAIL ?? "");
  await page.getByLabel("パスワード").fill(process.env.E2E_PASSWORD ?? "");
  await page.getByRole("button", { name: "ログイン", exact: true }).click();
  await expect(page.getByLabel("質問を入力")).toBeVisible();
}

/**
 * 初めての Google アカウントとしてログインする。Auth エミュレーターに偽の Google ログインをさせて ID トークンを作り、
 * 画面のサーバーの /api/login へ渡す（Google の小窓は通さない）。既定は、毎回、違うメールアドレス。
 * メールアドレスを渡すと、そのアカウントでログインし直せる。使ったメールアドレスを返す。
 */
export async function loginWithGoogle(page: Page, email = `google-${randomUUID().slice(0, 8)}@example.com`) {
  const fake = JSON.stringify({ sub: `google-e2e-${email}`, email, email_verified: true });
  const idp = await page.request.post(
    `http://${process.env.FIREBASE_AUTH_EMULATOR_HOST}/identitytoolkit.googleapis.com/v1/accounts:signInWithIdp?key=any`,
    {
      data: {
        postBody: `id_token=${encodeURIComponent(fake)}&providerId=google.com`,
        requestUri: "http://localhost",
        returnSecureToken: true,
        returnIdpCredential: true,
      },
    },
  );
  const { idToken } = (await idp.json()) as { idToken: string };
  const login = await page.request.post("/api/login", { data: { id_token: idToken } });
  expect(login.status()).toBe(204);
  await page.goto("/");
  await expect(page.getByLabel("質問を入力")).toBeVisible();
  return email;
}

/** 選んで質問する（ガイド）のアイコン。答えられなかった質問の下の候補にも、同じ名前のボタンがあるので、入・切の状態を持つほうを選ぶ */
export const guideIcon = (page: Page) => page.getByRole("button", { name: "選んで質問する", exact: true }).and(page.locator("[aria-pressed]"));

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
          // 会話の画面は会話の欄が、ほかの画面はページが送られる
          const y = document.querySelector('[data-slot="message-scroller-viewport"]')?.scrollTop ?? window.scrollY;
          still = y === last ? still + 1 : 0;
          last = y;
          if (still >= 6) resolve();
          else requestAnimationFrame(tick);
        };
        requestAnimationFrame(tick);
      }),
  );
}

/**
 * 出てくるときの動き（答え・パネルが、薄い色から濃くなる 0.2 秒）が終わるまで待つ。
 * 途中は文字の色が薄いので、色の差の検査（color-contrast）が、たまに違反を出す。終わらない動き（読み込み中の印）は待たない。
 */
async function waitForAnimationsToEnd(page: Page) {
  await page.evaluate(async () => {
    const ending = document.getAnimations().filter((animation) => animation.effect?.getComputedTiming().endTime !== Infinity);
    await Promise.allSettled(ending.map((animation) => animation.finished));
  });
}

/** 自動検査（axe。WCAG 2.2 の A・AA）。違反を「決まりの名前: 場所」の一覧にして、空であることを確かめる（失敗したとき、どこかが読める）。 */
export async function expectNoViolations(page: Page, state: string) {
  await waitForScrollToSettle(page);
  await waitForAnimationsToEnd(page);
  const { violations, passes } = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
    .analyze();
  // 検査が空振りしていない（決まりが 1 つ以上、当てはまって通っている）
  expect(passes.length, state).toBeGreaterThan(0);
  const found = violations.flatMap((violation) => violation.nodes.map((node) => `${violation.id}: ${node.target.join(" ")}`));
  expect(found, state).toEqual([]);
}
