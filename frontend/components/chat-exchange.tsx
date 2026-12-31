"use client";

import Link from "next/link";
import { Fragment, useContext, type ReactNode } from "react";
import type { GuideStep, ProductChoice } from "@/lib/api";
import { type AnswerRef, type Exchange, reportable } from "@/lib/exchange";
import { elapsedLabel, sentAtLabel } from "@/lib/format";
import type { Suggestion } from "@/lib/suggestions";
import { asksForTable } from "@/lib/table";
import { A3PaperView } from "./a3-paper";
import { ReportIcon } from "./icons";
import { PreferenceNotes } from "./preference-notes";
import { ProductChoicesCard } from "./product-choices";
import { Result } from "./result";
import { InPanel, StoreScope, TableFirst } from "./result-card";
import { Bubble, BubbleContent } from "./ui/bubble";
import { Button } from "./ui/button";
import { Marker, MarkerContent, MarkerIcon } from "./ui/marker";
import { Message, MessageContent } from "./ui/message";

/** 次の質問の候補の 1 行 */
const NEXT = "py-0.5 text-left text-[12.5px] text-muted-foreground before:content-['↳_'/'']";

// 自分の吹き出し
const QUESTION = "question border-0 rounded-lg rounded-br-[4px] px-4 py-2 text-[14px] leading-[1.7] wrap-anywhere whitespace-pre-wrap";
// 答えの文と、ガイドの質問の文は、同じ見た目（吹き出しの枠なし）
const SAID = "border-0 text-[14px] leading-[1.85] text-body";

/**
 * やり取り 1 件の中身（質問・答え・失敗と送り直し・結果・A3 のレポート・次の候補・ガイドの終わり）。
 * 枠（MessageScrollerItem）は、会話の側が持つ。answer は、A3 のレポートに渡す、答えの選び方。next は、いちばん新しい答えにだけ渡す。
 * choosing は、商品の候補を出すか（いちばん新しい答えだけ）。forgotten は、この画面で消した、覚えている設定の番号。
 */
export function ExchangeView({
  exchange,
  sending,
  conversation,
  answer,
  next,
  choosing,
  forgotten,
  onForgotten,
  onResend,
  onReport,
  onPick,
  onChoose,
  onName,
}: {
  exchange: Exchange;
  sending: boolean;
  conversation?: string;
  answer: AnswerRef;
  next: Suggestion[];
  choosing: boolean;
  forgotten: ReadonlySet<number>;
  onForgotten: (id: number) => void;
  onResend: () => void;
  onReport: (report: Exchange["report"]) => void;
  onPick: (item: Suggestion) => void;
  onChoose: (choice: ProductChoice) => void;
  onName: () => void;
}) {
  const inPanel = useContext(InPanel);
  return (
    <>
      {/* ガイドで選んだ行は、パネルでは長くて答えが隠れるので、条件から作った 1 つの文にする。会話のページでは、全部の行を出す */}
      {exchange.steps && !inPanel ? (
        <GuideLines said={exchange.steps.slice(exchange.skip ?? 0)} />
      ) : (
        <>
          <SentAt iso={exchange.askedAt} />
          <Speaker name="あなたの発言" />
          <Question>{exchange.question}</Question>
        </>
      )}
      {exchange.reply?.elapsed_ms !== undefined && (
        <Marker render={<p />} className="elapsed -mb-0.5 w-fit gap-1.5 text-[12px] leading-[1.4]">
          <MarkerContent>完了</MarkerContent> <MarkerContent className="elapsed-time tabular-nums">{elapsedLabel(exchange.reply.elapsed_ms)}</MarkerContent>
        </Marker>
      )}
      {(exchange.reply || !exchange.error) && <Speaker name="StoreChat の回答" />}
      {/* 画面の読み上げは、待ちの表示と答えの文（role=status）と、失敗（role=alert）だけ。グラフや表は、対象にしない */}
      <div className="empty:hidden" role="status">
        {exchange.reply ? (
          <>
            <Said className="answer">{exchange.reply.message}</Said>
            {/* 聞き返さずに商品を決めたときの、決め方の 1 行 */}
            {exchange.reply.note && <p className="text-[12px] text-muted-foreground">{exchange.reply.note}</p>}
          </>
        ) : (
          !exchange.error && (
            <Marker render={<p />} className="text-[14px]">
              {/* 待ちの回る輪（動きを減らす設定のときは、止める） */}
              <MarkerIcon className="size-3">
                <span className="spinner block size-3 animate-spinner rounded-full border-2 border-border border-t-primary motion-reduce:animate-none" aria-hidden="true" />
              </MarkerIcon>
              <MarkerContent>{exchange.exploring ? "用意した集計に無いので、データを調べています（20 秒ほど）" : "回答を作っています…"}</MarkerContent>
            </Marker>
          )
        )}
      </div>
      {/* 覚えた設定と、使った設定（ADR-0077）。過去の会話では、「消す」を出さない */}
      {exchange.reply?.preferences && <PreferenceNotes items={exchange.reply.preferences} forgotten={forgotten} onForgotten={exchange.fresh ? onForgotten : undefined} />}
      {exchange.error && !exchange.reply && (
        <div className="flex items-center justify-between gap-3 rounded-md border border-destructive-border bg-destructive-bg px-4 py-3">
          <p className="text-[13px] text-destructive-text" role="alert">
            {exchange.error}
          </p>
          <Button type="button" variant="outline" disabled={sending} onClick={onResend}>
            もう一度送る
          </Button>
        </div>
      )}
      {exchange.reply?.outcome === "answered" && exchange.reply.result && (
        <TableFirst.Provider value={asksForTable(exchange.question)}>
          <StoreScope.Provider value={exchange.reply.store_scope?.store_name}>
            <Result result={exchange.reply.result} />
          </StoreScope.Provider>
        </TableFirst.Provider>
      )}
      {choosing && exchange.reply?.choices && <ProductChoicesCard choices={exchange.reply.choices} onPick={onChoose} onName={onName} />}
      {/* A3 のレポート（ADR-0059）。ガイドの結果には最後の質問を出し、ほかの答えには右下のアイコンを出す */}
      {reportable(exchange) && exchange.steps && exchange.fresh && exchange.report === undefined ? (
        <>
          <Speaker name="StoreChat の質問" />
          <Said className="report-ask">レポートにまとめますか？</Said>
          <div className="flex flex-wrap gap-2" role="group" aria-label="レポートにまとめますか？">
            <Button type="button" variant="outline" className="rounded-full" onClick={() => onReport("open")}>
              A3 レポートにする
            </Button>
            <Button type="button" variant="outline" className="rounded-full" onClick={() => onReport("declined")}>
              まとめない
            </Button>
          </div>
        </>
      ) : (
        reportable(exchange) &&
        exchange.report === undefined && (
          <div className="-mt-1.5 flex justify-end">
            <Button
              variant="ghost"
              size="none"
              type="button"
              className="relative grid size-8 place-items-center rounded-md text-muted-foreground enabled:hover:bg-muted enabled:hover:text-foreground after:pointer-events-none after:absolute after:top-[calc(100%+6px)] after:right-0 after:z-10 after:rounded-md after:border after:border-border after:bg-card after:px-2.5 after:py-1.5 after:text-[12px] after:leading-[18px] after:whitespace-nowrap after:text-foreground after:opacity-0 after:shadow-[0_4px_12px_var(--shadow)] after:content-[attr(data-tip)] hover:after:opacity-100 focus-visible:after:opacity-100"
              aria-label="A3 レポートにする"
              data-tip="A3 レポートにする"
              onClick={() => onReport("open")}
            >
              <ReportIcon size={18} />
            </Button>
          </div>
        )
      )}
      {exchange.steps && exchange.fresh && exchange.report && (
        <>
          <Speaker name="あなたの発言" />
          <Question>{exchange.report === "open" ? "A3 レポートにする" : "まとめない"}</Question>
        </>
      )}
      {exchange.report === "open" && conversation && <A3PaperView conversation={conversation} answer={answer} />}
      {next.length > 0 && (
        <div className="flex flex-col items-start gap-0.5" role="group" aria-label="次の質問の候補">
          {next.map((item) =>
            // 「↳」を付けた 1 行ずつ。長い文は折り返す
            item.href ? (
              <Link key={item.label} href={item.href} className={`${NEXT} hover:text-primary hover:underline`}>
                {item.label}
              </Link>
            ) : (
              <Button
                key={item.label}
                variant="ghost"
                size="none"
                type="button"
                className={`${NEXT} enabled:hover:text-primary enabled:hover:underline disabled:opacity-60`}
                onClick={() => onPick(item)}
              >
                {item.label}
              </Button>
            ),
          )}
        </div>
      )}
      {exchange.steps && exchange.reply?.outcome === "answered" && (
        <Marker variant="separator" render={<p />} className="divider gap-3 text-[12px] before:mr-0 after:ml-0">
          <MarkerContent>結果が出ました。ガイドを終了します。</MarkerContent>
        </Marker>
      )}
    </>
  );
}

/** 自分の発言の吹き出し。 */
function Question({ className, children }: { className?: string; children: ReactNode }) {
  return (
    <Message align="end" className={className}>
      <MessageContent>
        <Bubble align="end" variant="muted" className="mb-1.5 max-w-[85%]">
          <BubbleContent render={<p />} className={QUESTION}>
            {children}
          </BubbleContent>
        </Bubble>
      </MessageContent>
    </Message>
  );
}

/** 答えの側の文（答え・断り・聞き返し・ガイドの質問）。理由だけを出し、グラフも表も持たない。 */
function Said({ className, children }: { className: string; children: ReactNode }) {
  return (
    <Message>
      <MessageContent>
        <Bubble variant="ghost">
          <BubbleContent render={<p />} className={`${className} ${SAID}`}>
            {children}
          </BubbleContent>
        </Bubble>
      </MessageContent>
    </Message>
  );
}

/**
 * ガイドで会話に出した行。質問の文は、答えと同じ見た目（AI の側）、選んだものは、自分の吹き出し。
 * asking は、まだ答えていない今の質問。
 */
export function GuideLines({ said, asking }: { said: GuideStep[]; asking?: string }) {
  return (
    <>
      {said.map((line, index) => (
        <Fragment key={index}>
          <Speaker name="StoreChat の質問" />
          <Said className="guide-said">{line.prompt}</Said>
          <SentAt iso={line.answered_at} />
          <Speaker name="あなたの発言" />
          {/* 時刻のない古い記録でも、ガイドの質問と選んだものは離す */}
          <Question className="[[data-slot=message]+.sr-only+&]:mt-1.5">{line.answer}</Question>
        </Fragment>
      ))}
      {asking && (
        <>
          <Speaker name="StoreChat の質問" />
          <Said className="guide-said">{asking}</Said>
        </>
      )}
    </>
  );
}

/** 話した側の見出し。読み上げ用で、画面には出さない（見出しの移動で、発言を順にたどれる）。 */
function Speaker({ name }: { name: string }) {
  return <h2 className="sr-only">{name}</h2>;
}

/** 自分の発言の前の時刻。分からないとき（古い記録）は出さない。 */
function SentAt({ iso }: { iso?: string }) {
  const label = sentAtLabel(iso);
  if (!label) return null;
  return (
    <Marker render={<time dateTime={iso} />} className="sent-at -mb-[3px] mt-1.5 justify-center text-[12px] first:mt-0">
      {label}
    </Marker>
  );
}
