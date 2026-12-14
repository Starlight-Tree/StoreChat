"use client";

import { useEffect, useLayoutEffect, useRef, useState, type KeyboardEvent } from "react";
import type { Catalog, GuideRequest, GuideStep } from "@/lib/api";
import { NO_TALK, answersOf, guideQuestion, nextStep, pickedLabel, toRequest, type GuideTalk, type Picked } from "@/lib/guide";
import { Button } from "./ui/button";

/** 選択肢の行（ラジオの形。押すと、すぐ次へ進む）。丸を塗るのは、マウスを乗せた行と、フォーカスのある行だけ。disabled は、答えを待つ間。
 * クラス名は、組み立てずにそのまま書く（Tailwind は、書いてある文字からだけ CSS を作る） */
const OPTION =
  "flex min-h-9 w-full items-center gap-2.5 rounded-md border border-transparent px-2 py-1 text-left leading-[1.6] text-foreground before:size-4 before:flex-none before:rounded-full before:border-2 before:border-muted-foreground before:content-[''] enabled:hover:border-primary enabled:hover:bg-tag enabled:hover:before:border-primary enabled:hover:before:[background:radial-gradient(circle,var(--primary)_0_3.5px,transparent_4px)] focus-visible:-outline-offset-2 focus-visible:before:border-primary focus-visible:before:[background:radial-gradient(circle,var(--primary)_0_3.5px,transparent_4px)] disabled:text-muted-foreground";
/** 質問の文。押すと畳める。右の矢印は、開いているかで向きが変わる */
const HEAD =
  "guide-head flex w-full items-center justify-between gap-3 rounded-lg px-4 py-2.5 text-left leading-[1.6] font-bold text-strong after:mr-0.5 after:size-[7px] after:flex-none after:border-r-2 after:border-b-2 after:border-muted-foreground after:content-[''] after:[transform:translateY(-2px)_rotate(45deg)] aria-[expanded=false]:after:[transform:translateY(2px)_rotate(-135deg)]";

type Props = {
  catalog: Catalog;
  /** 答えを待っている間。選択肢を押せない（2 つの答えが、同時に進まないように） */
  busy: boolean;
  /** 空の画面（会話も、ガイドの行もない）。最初の質問は、見出しの下に丸いボタンで並べる（2 問目からは、入力欄の上のパネル） */
  start: boolean;
  /** 空の画面の最初の質問を出しているか。親が、見出しを変え、入力欄を隠すのに使う */
  onFirst: (first: boolean) => void;
  /** 会話に出すガイドの行（答え済みの質問と選んだもの、今の質問）。閉じると、空にして知らせる */
  onTalk: (talk: GuideTalk) => void;
  /** 条件がそろったら呼ぶ。question は、履歴の題。said は、会話に出した質問と選んだもの（出した順） */
  onRun: (request: GuideRequest, question: string, said: GuideStep[]) => void;
  onClose: () => void;
};

/**
 * ガイドで調べる。質問を 1 つずつ、入力欄の上のパネルに出す。選択肢を押すと、すぐ次の質問へ進む。
 * 選ぶと、文章を書かずに結果が出る（AI は使わない）。形は MixSim のガイドと同じ（docs/adr/0019-guide-mode.md）。
 * 質問と選んだものは、1 つずつ会話に残す（said）。決めた内容から選び直しても、前の行は消さずに足す。
 */
export function Guide({ catalog, busy, start, onFirst, onTalk, onRun, onClose }: Props) {
  const [picked, setPicked] = useState<Picked[]>([]);
  // 会話に出した、質問と選んだもの。選び直しも足していくので、picked とは別に持つ
  const [said, setSaid] = useState<GuideStep[]>([]);
  // 見出しを押して畳んでいるか
  const [folded, setFolded] = useState(false);
  const options = useRef<HTMLDivElement>(null);

  const step = nextStep(answersOf(picked), catalog);
  const first = start && picked.length === 0;
  const asking = first ? undefined : step?.prompt;

  // 親の画面（空の画面の幅・入力欄）が、パネルと同じ描画で切り替わるように、描画の前（useLayoutEffect）に伝える。
  // useEffect だと、パネルが出る描画と、会話の幅になる描画が別になり、1 描画だけ幅が跳ねる（T-169）
  useLayoutEffect(() => {
    onFirst(first);
    return () => onFirst(false);
  }, [first, onFirst]);

  // 会話に出す行。最初の質問は、空の画面では見出しに出すので、行にはしない
  useLayoutEffect(() => {
    onTalk({ said, asking });
  }, [said, asking, onTalk]);
  // 閉じる（結果の前でも）と、途中の行は消す
  useLayoutEffect(() => () => onTalk(NO_TALK), [onTalk]);

  // 質問が変わったら、開き直して、最初の選択肢へフォーカスを移す（キーボードだけで進められるように）
  useEffect(() => {
    setFolded(false);
    options.current?.querySelector<HTMLButtonElement>("button")?.focus();
  }, [picked.length]);

  if (!step) return null;

  function choose(value: string) {
    if (!step) return;
    const next = [...picked, { id: step.id, value, label: pickedLabel(step, value, catalog) }];
    const spoken = [...said, { prompt: step.prompt, answer: next[next.length - 1]!.label, answered_at: new Date().toISOString() }];
    const answers = answersOf(next);
    if (nextStep(answers, catalog)) {
      setPicked(next);
      setSaid(spoken);
      return;
    }
    onRun(toRequest(answers), guideQuestion(answers, catalog), spoken);
  }

  // 決めた内容から選び直す。会話には「〜を選び直す」を足し、その質問をもう一度出す
  function reselect(index: number) {
    if (!step) return;
    setSaid([...said, { prompt: step.prompt, answer: `${picked[index]!.label}を選び直す`, answered_at: new Date().toISOString() }]);
    setPicked(picked.slice(0, index));
  }

  function keyDown(event: KeyboardEvent) {
    if (event.key === "Escape") {
      event.preventDefault();
      onClose();
    }
  }

  if (first) {
    return (
      <section id="guide" className="mb-2 flex flex-col gap-2" aria-label="ガイドで調べる" onKeyDown={keyDown}>
        <div className="flex flex-wrap justify-center gap-2.5" role="group" aria-label={step.prompt} ref={options}>
          {step.options.map((option) => (
            <Button key={option.value} type="button" variant="outline" size="chip" className="min-h-10.5 px-5 text-[14px]" disabled={busy} onClick={() => choose(option.value)}>
              {option.label}
            </Button>
          ))}
        </div>
      </section>
    );
  }

  return (
    <section id="guide" className="mb-2 flex flex-col gap-2" aria-label="ガイドで調べる" onKeyDown={keyDown}>
      <div className="guide-card rounded-lg border border-border bg-card">
        <Button variant="ghost" size="none" type="button" id="guide-prompt" className={HEAD} aria-expanded={!folded} aria-controls="guide-options" onClick={() => setFolded(!folded)}>
          {step.prompt}
        </Button>
        {!folded && (
          // 多いときは、パネルの中で送る
          <div id="guide-options" className="grid max-h-[min(40vh,22rem)] gap-0.5 overflow-y-auto px-2 pb-2" role="group" aria-labelledby="guide-prompt" ref={options}>
            {step.options.map((option) => (
              <Button key={option.value} variant="ghost" size="none" type="button" className={OPTION} disabled={busy} onClick={() => choose(option.value)}>
                {option.label}
              </Button>
            ))}
          </div>
        )}
      </div>
      {picked.length > 0 && (
        // 決めた内容。パネルと入力欄のあいだに「›」でつないで並べる
        <ol className="flex flex-wrap items-center gap-y-1 text-[12.5px]" aria-label="決めた内容">
          {picked.map((item, index) => (
            <li key={item.id} className="flex items-center not-first:before:px-1.5 not-first:before:text-muted-foreground not-first:before:content-['›'/'']">
              <Button
                variant="ghost"
                size="none"
                type="button"
                className="min-h-7 rounded-full border border-border bg-card px-2.5 py-0.5 text-body hover:border-primary hover:bg-tag"
                aria-label={`${item.label}（選び直す）`}
                onClick={() => reselect(index)}
              >
                {item.label}
              </Button>
            </li>
          ))}
        </ol>
      )}
    </section>
  );
}
