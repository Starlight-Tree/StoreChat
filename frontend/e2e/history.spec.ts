// 会話の履歴（C-12）。AI は呼ばず、決まった返事に差し替える。データは backend/e2e/fixture.sql。
import { expect, test, type Page } from "@playwright/test";
import { ask, login, loginWithGoogle } from "./helpers";

const first = "直近 4 週の地域別の売上は？";
const second = "競合店の売上は？";
const refusal = "競合店の売上は、このアプリのデータにありません。推測では答えません。";

test("T-89: 過去の会話を見返せ、新しい会話を始められる", async ({ page }) => {
  await login(page);
  await ask(page, first);
  const exchanges = page.locator(".exchange");
  await expect(page.getByRole("group", { name: "根拠" })).toBeVisible();

  await page.getByRole("button", { name: "新しいセッション" }).click();
  await expect(exchanges).toHaveCount(0);
  await expect(page.getByRole("group", { name: "質問の例" })).toBeVisible();
  await ask(page, second);
  await expect(page.getByText(refusal)).toBeVisible();

  // 前の会話を開くと、そのときの質問と答えが出る
  const history = page.getByRole("navigation", { name: "過去の会話" });
  await history.getByRole("button", { name: first }).first().click();
  await expect(exchanges).toHaveCount(1);
  await expect(exchanges.first()).toContainText(first);
  await expect(page.getByRole("group", { name: "根拠" })).toBeVisible();
  await expect(page.getByText(refusal)).toBeHidden();

  // 開いた会話の続きを聞ける
  await ask(page, "どう計算した？");
  await expect(page.getByLabel("計算方法")).toContainText("地域別");

  // 画面を開き直しても、残っている
  await page.reload();
  await history.getByRole("button", { name: first }).first().click();
  await expect(exchanges).toHaveCount(2);
});

test("T-107: 過去の会話を読み込んでいる間は、質問の例を押せない", async ({ page }) => {
  await login(page);
  await ask(page, first);
  await expect(page.getByRole("group", { name: "根拠" })).toBeVisible();
  await page.getByRole("button", { name: "新しいセッション" }).click();

  // 会話の読み込みを止めて、その間の画面を見る。押せると、2 つの会話が混ざる
  let release = () => {};
  const held = new Promise<void>((resolve) => (release = resolve));
  await page.route("**/api/conversations/*", async (route) => {
    await held;
    await route.continue();
  });
  await page.getByRole("navigation", { name: "過去の会話" }).getByRole("button", { name: first }).first().click();
  await expect(page.getByRole("group", { name: "質問の例" }).getByRole("button").first()).toBeDisabled();

  release();
  await expect(page.locator(".exchange")).toHaveCount(1);
});

test("T-114: 過去の会話の一覧は、当てると最後に質問した日時が出る", async ({ page }) => {
  // 同じ題の会話が 2 つある一覧に差し替える（日時は UTC で届く）
  const title = "欠品が多い商品を教えて";
  await page.route("**/api/conversations", (route) =>
    route.fulfill({
      json: {
        conversations: [
          { conversation_id: "6f1c2a7e-0b1d-4c3e-9a5f-000000000002", title, last_asked_at: "2026-12-11T18:27:00Z" },
          { conversation_id: "6f1c2a7e-0b1d-4c3e-9a5f-000000000001", title, last_asked_at: "2026-12-11T12:05:00Z" },
        ],
      },
    }),
  );
  await login(page);

  // 題に当てると、日本時間の「月/日 時:分」が出て、見分けられる
  const items = page.locator(".history-item");
  await expect(items).toHaveText([title, title]);
  await expect(items.nth(0)).toHaveAttribute("title", `${title}\n12/12 3:27`);
  await expect(items.nth(1)).toHaveAttribute("title", `${title}\n12/11 21:05`);
});

test("T-227: 「新しいセッション」で、入力欄の下書きと、開いたガイドが消える", async ({ page }) => {
  await login(page);
  await ask(page, first);
  await expect(page.getByRole("group", { name: "根拠" })).toBeVisible();
  const guide = page.getByRole("button", { name: "ガイド", exact: true });
  const panel = page.getByRole("region", { name: "ガイドモード" });
  await guide.click();
  await panel.getByRole("group", { name: "何の数字を見ますか？" }).getByRole("button", { name: "売上", exact: true }).click();
  await page.getByLabel("質問を入力").fill("書きかけの質問");

  await page.getByRole("button", { name: "新しいセッション" }).click();
  await expect(page.getByLabel("質問を入力")).toHaveValue("");
  await expect(panel).toHaveCount(0);
  await expect(page.locator(".guide-said, .question")).toHaveCount(0);
  await expect(guide).toHaveAttribute("aria-pressed", "false");
});

test("T-303: 質問の画面とレポートを行き来しても、会話の履歴を読み直さず、一覧が出たまま", async ({ page }) => {
  // 一覧の要求（GET /api/conversations）と、その返事を数える
  const isList = (url: string, method: string) => method === "GET" && new URL(url).pathname === "/api/conversations";
  let asked = 0;
  let answered = 0;
  page.on("request", (request) => {
    if (isList(request.url(), request.method())) asked += 1;
  });
  page.on("response", (response) => {
    if (isList(response.url(), response.request().method())) answered += 1;
  });
  await login(page);
  await ask(page, first);
  await expect(page.getByRole("group", { name: "根拠" })).toBeVisible();
  // 読むのは、開いたときと、答えが返ったときの 2 回
  await expect.poll(() => answered).toBe(2);
  const item = page.getByRole("navigation", { name: "過去の会話" }).getByRole("button", { name: first }).first();
  await expect(item).toBeVisible();

  // ここから先の一覧の要求には、返事をしない（読み直していれば、一覧が消えたままになる）
  await page.route("**/api/conversations", () => new Promise<void>(() => {}));

  await page.getByRole("navigation", { name: "レポート" }).getByRole("link", { name: "売上" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "月次レポート › 売上", exact: true })).toBeVisible();
  await expect(item).toBeVisible();

  await page.getByRole("button", { name: "新しいセッション" }).click();
  await expect(page.getByLabel("質問を入力")).toBeVisible();
  await expect(item).toBeVisible();
  expect(asked).toBe(2);
});

test("T-371: 過去の会話は、確認してから削除でき、開いている会話を削除すると新しいセッションになる", async ({ page }) => {
  // 初めての Google アカウントは、過去の会話がない
  await loginWithGoogle(page);
  await ask(page, second);
  const item = page.getByRole("navigation", { name: "過去の会話" }).locator(".history-item", { hasText: second });
  await expect(item).toHaveCount(1);

  const dialog = page.getByRole("alertdialog");
  async function choose(button: string) {
    await item.hover();
    await page.getByRole("button", { name: `「${second}」の操作` }).click();
    await page.getByRole("button", { name: "削除", exact: true }).click();
    await dialog.getByRole("button", { name: button }).click();
    await expect(dialog).toBeHidden();
  }
  await choose("キャンセル");
  await expect(item).toHaveCount(1);

  await choose("削除する");
  await expect(item).toHaveCount(0);
  await expect(page.locator(".exchange")).toHaveCount(0);
  await page.reload();
  await expect(page.getByText("会話をすると、ここに並びます。")).toBeVisible();
});

const only = "6f1c2a7e-0b1d-4c3e-9a5f-000000000003";

// 一覧を、削除を試す 1 件に差し替える
async function oneSession(page: Page) {
  await page.route("**/api/conversations", (route) =>
    route.fulfill({ json: { conversations: [{ conversation_id: only, title: second, last_asked_at: "2026-12-11T12:05:00Z" }] } }),
  );
}

// 「…」→「削除」→「削除する」
async function deleteSession(page: Page) {
  await page.locator(".history-item", { hasText: second }).hover();
  await page.getByRole("button", { name: `「${second}」の操作` }).click();
  await page.getByRole("button", { name: "削除", exact: true }).click();
  await page.getByRole("alertdialog").getByRole("button", { name: "削除する" }).click();
}

test("T-374: 削除の返事を待つ間は、確認の窓を閉じられない", async ({ page }) => {
  let release = () => {};
  const held = new Promise<void>((resolve) => (release = resolve));
  await page.route("**/api/conversations/*", async (route) => {
    await held;
    await route.fulfill({ status: 204 });
  });
  await oneSession(page);
  await login(page);
  await deleteSession(page);

  const dialog = page.getByRole("alertdialog");
  await expect(dialog.getByRole("button", { name: "キャンセル" })).toBeDisabled();
  await page.keyboard.press("Escape");
  await expect(dialog).toBeVisible();

  release();
  await expect(dialog).toBeHidden();
});

test("T-375: URL で開いた会話を削除すると、URL から番号が消え、開き直しても誤りが出ない", async ({ page }) => {
  await loginWithGoogle(page);
  const replied = page.waitForResponse((response) => response.url().endsWith("/api/chat"));
  await ask(page, second);
  const { conversation_id } = (await (await replied).json()) as { conversation_id: string };

  await page.goto(`/?c=${conversation_id}`);
  await expect(page.locator(".exchange")).toHaveCount(1);
  await deleteSession(page);
  await expect(page).toHaveURL(/\/$/);

  await page.reload();
  await expect(page.getByText("会話をすると、ここに並びます。")).toBeVisible();
  await expect(page.getByText("会話を開けませんでした。")).toBeHidden();
});

test("T-376: 削除でログインが切れていたら、ログイン画面へ移る", async ({ page }) => {
  await page.route("**/api/conversations/*", (route) => route.fulfill({ status: 401, json: { code: "unauthorized", message: "ログインしてください。" } }));
  await oneSession(page);
  await login(page);
  await deleteSession(page);
  await expect(page).toHaveURL(/\/login$/);
});

test("T-377: 新しいセッションの最初の質問が失敗しても、次の質問は同じ会話の番号で送る", async ({ page }) => {
  // 1 回目だけ失敗させて、送った番号を覚える
  const sent: (string | undefined)[] = [];
  await page.route("**/api/chat", async (route) => {
    sent.push((route.request().postDataJSON() as { conversation_id?: string }).conversation_id);
    if (sent.length === 1) await route.fulfill({ status: 502, json: { code: "ai_unavailable", message: "失敗しました。" } });
    else await route.continue();
  });
  await login(page);
  await ask(page, second);
  await expect(page.getByText("失敗しました。")).toBeVisible();
  await ask(page, second);
  await expect(page.getByText(refusal)).toBeVisible();
  expect(sent[0]).toMatch(/^[0-9a-f-]{36}$/);
  expect(sent[1]).toBe(sent[0]);

  // 新しいセッションは、別の番号
  await page.getByRole("button", { name: "新しいセッション" }).click();
  await ask(page, second);
  await expect.poll(() => sent.length).toBe(3);
  expect(sent[2]).toMatch(/^[0-9a-f-]{36}$/);
  expect(sent[2]).not.toBe(sent[0]);
});

test("T-537: URL で開いた会話から移ると、再読み込みしても、前の会話に戻らない", async ({ page }) => {
  await loginWithGoogle(page);
  const start = async (question: string) => {
    const replied = page.waitForResponse((response) => response.url().endsWith("/api/chat"));
    await ask(page, question);
    return ((await (await replied).json()) as { conversation_id: string }).conversation_id;
  };
  const opened = await start(second);
  await page.getByRole("button", { name: "新しいセッション" }).click();
  await start(first);
  const exchanges = page.locator(".exchange");

  // ほかの会話を開く
  await page.goto(`/?c=${opened}`);
  await expect(exchanges).toContainText(second);
  await page.getByRole("navigation", { name: "過去の会話" }).getByRole("button", { name: first }).first().click();
  await expect(exchanges).toContainText(first);
  await page.reload();
  await expect(exchanges).toContainText(first);

  // 新しいセッション
  await page.getByRole("button", { name: "新しいセッション" }).click();
  await expect(exchanges).toHaveCount(0);
  await expect(page).toHaveURL(/\/$/);
  await page.reload();
  await expect(page.getByRole("group", { name: "質問の例" })).toBeVisible();
  await expect(exchanges).toHaveCount(0);
});
