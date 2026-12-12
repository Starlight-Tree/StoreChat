"use client";

import { useEffect, useRef, useState, type KeyboardEvent } from "react";
import type { Catalog, GuideRequest } from "@/lib/api";
import { answersOf, guideQuestion, nextStep, pickedLabel, toRequest, type Picked } from "@/lib/guide";

type Props = {
  catalog: Catalog;
  /** 条件がそろったら呼ぶ。question は、会話に出す文 */
  onRun: (request: GuideRequest, question: string) => void;
  onClose: () => void;
};

/**
 * ガイドで調べる。質問を 1 つずつ、入力欄の上のパネルに出す。選択肢を押すと、すぐ次の質問へ進む。
 * 選ぶと、文章を書かずに結果が出る（AI は使わない）。形は MixSim のガイドと同じ（docs/adr/0019-guide-mode.md）。
 */
export function Guide({ catalog, onRun, onClose }: Props) {
  const [picked, setPicked] = useState<Picked[]>([]);
  // 見出しを押して畳んでいるか
  const [folded, setFolded] = useState(false);
  const options = useRef<HTMLDivElement>(null);

  const step = nextStep(answersOf(picked), catalog);

  // 質問が変わったら、開き直して、最初の選択肢へフォーカスを移す（キーボードだけで進められるように）
  useEffect(() => {
    setFolded(false);
    options.current?.querySelector<HTMLButtonElement>("button")?.focus();
  }, [picked.length]);

  if (!step) return null;

  function choose(value: string) {
    if (!step) return;
    const next = [...picked, { id: step.id, value, label: pickedLabel(step, value, catalog) }];
    const answers = answersOf(next);
    if (nextStep(answers, catalog)) {
      setPicked(next);
      return;
    }
    onRun(toRequest(answers), guideQuestion(answers, catalog));
  }

  function keyDown(event: KeyboardEvent) {
    if (event.key === "Escape") {
      event.preventDefault();
      onClose();
    }
  }

  return (
    <section id="guide" className="guide" aria-label="ガイドで調べる" onKeyDown={keyDown}>
      <div className="guide-card">
        <button type="button" id="guide-prompt" className="guide-head" aria-expanded={!folded} aria-controls="guide-options" onClick={() => setFolded(!folded)}>
          {step.prompt}
        </button>
        {!folded && (
          <div id="guide-options" className="guide-options" role="group" aria-labelledby="guide-prompt" ref={options}>
            {step.options.map((option) => (
              <button key={option.value} type="button" className="guide-option" onClick={() => choose(option.value)}>
                {option.label}
              </button>
            ))}
          </div>
        )}
      </div>
      {picked.length > 0 && (
        <ol className="guide-trail" aria-label="決めた内容">
          {picked.map((item, index) => (
            <li key={item.id}>
              <button type="button" className="guide-tag" aria-label={`${item.label}（選び直す）`} onClick={() => setPicked(picked.slice(0, index))}>
                {item.label}
              </button>
            </li>
          ))}
        </ol>
      )}
    </section>
  );
}
