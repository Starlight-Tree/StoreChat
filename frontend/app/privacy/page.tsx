import type { Metadata } from "next";

export const metadata: Metadata = { title: "プライバシーポリシー｜StoreChat" };

const ISSUES_URL = "https://github.com/Starlight-Tree/StoreChat/issues";

// 文章のページの書式（見出し・段落・箇条書き・リンク）は、まとめて外側に指定する
const DOC =
  "mx-auto max-w-[44rem] px-5 pt-10 pb-16 leading-[1.8] text-body [&_a]:text-primary [&_a]:underline [&_h1]:text-[24px] [&_h1]:leading-[1.4] [&_h1]:font-bold [&_h1]:text-strong [&_h2]:mt-8 [&_h2]:mb-[0.83em] [&_h2]:text-[18px] [&_h2]:font-bold [&_h2]:text-strong [&_li+li]:mt-1.5 [&_p]:mt-3 [&_ul]:mt-3 [&_ul]:pl-[1.4em]";

// S-03 プライバシーポリシー（docs/adr/0030-open-google-login.md）。ログインなしで開ける。
// 書いてある内容は、実装と合わせる。受け取る情報（ログイン。backend/internal/auth）、Cookie（app/api/login/route.ts）、
// 質問の記録と上限（backend/internal/usage）、使うサービスを変えたら、ここも直して日付を更新する。
export default function PrivacyPage() {
  return (
    <main className={DOC}>
      <h1>StoreChat のプライバシーポリシー</h1>
      <p className="text-[13.5px] text-muted-foreground">制定日: 2026年12月13日（改定日: 2026年12月27日）</p>
      <p>
        StoreChat は、店舗の売上・在庫・顧客の数字を、文章で聞いて確かめるアプリです。個人が、学習のために作っています。データはすべて架空のサンプルで、実在の店舗や人の情報は入っていません。
      </p>

      <h2>受け取る情報</h2>
      <p>ログインは、Google の認証サービス（Identity Platform）で行います。Google に求めるのは、本人の確認とメールアドレスだけです。名前と写真は求めません。</p>
      <ul>
        <li>Google の認証サービスが保存するもの: メールアドレスと、Google で確認済みかどうか、Google アカウントを区別する ID、ログインの日時。</li>
        <li>StoreChat のデータベースに保存するもの: メールアドレス、ログインの方法（Google かメール・パスワードか）、役割（本部か店長）、最後にログインした日時。初めて Google でログインしたときに、本部のユーザーとして作ります。</li>
        <li>メール・パスワードでのログインは、あらかじめ登録したテスト用のアカウントだけです。</li>
      </ul>

      <h2>使いみち</h2>
      <p>本人の確認、ログインの状態を保つこと、質問への答え、利用の上限の管理にだけ使います。広告には使わず、販売もしません。</p>

      <h2>AI に送る文と、質問の記録</h2>
      <p>文章で打った質問は、質問の内容を読み取るために、Anthropic の Claude API に送ります。「ガイドモード」のボタンの操作だけなら、送りません。用意した集計で答えられない質問は、続けて、Google Cloud の BigQuery の会話型分析（Conversational Analytics API）に送り、AI が書いた SQL で調べます。調べた質問の文・日時・SQL・期間・答えは、Google でログインした人の質問も含めて、「調べた質問」のページに出ます。公開しているテストアカウント（本部）でログインした人は、だれでもこのページを見て、正しい SQL を採用できます。だれが質問したかは出しません。採用した質問の文は、似た質問を調べるときに、見本として一緒に送り、その見本を使った答えにも「確かめた質問」として出します。</p>
      <ul>
        <li>個人の情報や秘密の内容は、入力しないでください。</li>
        <li>質問の文、答えの種類、使ったトークンの数と費用、計算の条件は、データベースに記録します。左の欄の「過去の会話」に出すためです。</li>
        <li>
          回数に上限があります（質問は 1 人 1 日 100 回、全員で 1 日 300 円まで。用意した集計に無い質問を調べるのは、全員で 1 日 30 回まで。ガイドは 1 人 1 日 100 回、全員で 1 日 500 回まで。ログインは全員で 1
          分 60 回まで。日本時間）。
        </li>
        <li>テスト用のアカウントは共用です。そのアカウントで入力した質問は、ほかの人にも見えます。</li>
      </ul>

      <h2>保存先と、ほかの会社への提供</h2>
      <p>アプリを動かすために、次のサービスで情報を処理・保存します。法令で求められる場合を除き、ほかには渡しません。</p>
      <ul>
        <li>Google Cloud の Cloud Run（画面のサーバーと API）</li>
        <li>Google Cloud の AlloyDB（データベース。架空のサンプルのデータと、ユーザー・質問の記録を置きます）</li>
        <li>Google の Identity Platform（ログイン）</li>
        <li>Anthropic の Claude API（質問の読み取り）</li>
        <li>Google Cloud の BigQuery の会話型分析（用意した集計で答えられない質問を調べる）</li>
      </ul>
      <p>これらのサービスには、接続の記録（IP アドレス・日時・開いたページ）が残ることがあります。画面の字体は、ビルドのときに取り込んで配るので、ページを開いても、ブラウザーは Google Fonts には接続しません。</p>

      <h2>ブラウザーに保存するもの</h2>
      <ul>
        <li>Cookie: ログインの状態、メールアドレス（画面の左下に出すため）。ログインは 8 時間で切れます。ログアウトすると、このブラウザーの Cookie を消します。</li>
        <li>ブラウザーの保存領域: 画面のテーマと、左の欄の開閉。ブラウザーの中だけに置きます。</li>
      </ul>

      <h2>保存する期間と削除</h2>
      <ul>
        <li>質問の記録は、質問してから 90 日たつと消えます。</li>
        <li>採用した質問の文と SQL と答えは、90 日たっても、会話を削除しても残ります。だれが質問したかは、一緒に残しません。</li>
        <li>初めての Google ログインで作ったユーザーは、最後のログインから 90 日たつと消えます（質問の記録が残っている間は、残ります）。もう一度ログインすれば、また作られます。</li>
        <li>Google の認証サービスに保存した情報は、削除の依頼があるまで残ります。削除したいときは、下の問い合わせ先に依頼してください。</li>
        <li>
          Google 側の許可は、Google アカウントの<a href="https://myaccount.google.com/connections">サードパーティとの接続</a>で、いつでも取り消せます。
        </li>
      </ul>

      <h2>問い合わせ先</h2>
      <p>
        <a href={ISSUES_URL}>GitHub の Issues</a> で受け付けます。Issues は誰でも読めるので、メールアドレスなどの個人の情報は書かないでください。
      </p>

      <h2>変更</h2>
      <p>内容を変えるときは、このページを書き換えて、日付を更新します。</p>

      <a className="mt-10 inline-block" href="/login">
        ← ログイン画面に戻る
      </a>
    </main>
  );
}
