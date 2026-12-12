"use client";

import { useEffect, useRef, useState, type KeyboardEvent } from "react";
import type { Catalog, GuideRequest, SalesDimension } from "@/lib/api";
import { answersOf, guideQuestion, nextStep, pickedLabel, toRequest, type Picked } from "@/lib/guide";

type Props = {
  catalog: Catalog;
  /** 条件がそろったら呼ぶ。question は、会話に出す文 */
  onRun: (request: GuideRequest, question: string) => void;
  onClose: () => void;
};

/** ガイドで調べる。選択肢を順に選ぶと、文章を書かずに結果が出る（AI は使わない）。 */
export function Guide({ catalog, onRun, onClose }: Props) {
  const [picked, setPicked] = useState<Picked[]>([]);
  // 「どう分けて見ますか？」のように、複数選べる質問の、選びかけの値
  const [chosen, setChosen] = useState<SalesDimension[]>([]);
  const options = useRef<HTMLDivElement>(null);

  const step = nextStep(answersOf(picked), catalog, chosen);

  // 質問が変わったら、最初の選択肢へフォーカスを移す（キーボードだけで進められるように）
  useEffect(() => {
    options.current?.querySelector<HTMLButtonElement>("button:not(:disabled)")?.focus();
  }, [picked.length]);

  if (!step) return null;

  function choose(value: string | string[]) {
    if (!step) return;
    const next = [...picked, { id: step.id, value, label: pickedLabel(step, value, catalog) }];
    const answers = answersOf(next);
    if (nextStep(answers, catalog)) {
      setPicked(next);
      setChosen([]);
      return;
    }
    onRun(toRequest(answers), guideQuestion(answers, catalog));
  }

  function toggle(value: SalesDimension) {
    setChosen((list) => (list.includes(value) ? list.filter((item) => item !== value) : [...list, value]));
  }

  function restart() {
    setPicked([]);
    setChosen([]);
  }

  function back() {
    setPicked(picked.slice(0, -1));
    setChosen([]);
  }

  function keyDown(event: KeyboardEvent) {
    if (event.key === "Escape") {
      event.preventDefault();
      onClose();
    }
  }

  return (
    <section id="guide" className="guide" aria-label="ガイドで調べる" onKeyDown={keyDown}>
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
      <p className="guide-prompt" id="guide-prompt" aria-live="polite">
        {step.prompt}
      </p>
      <div className="guide-options" role="group" aria-labelledby="guide-prompt" ref={options}>
        {step.options.map((option) =>
          step.multi ? (
            <button key={option.value} type="button" className="chip" aria-pressed={chosen.includes(option.value as SalesDimension)} disabled={option.disabled} onClick={() => toggle(option.value as SalesDimension)}>
              {option.label}
            </button>
          ) : (
            <button key={option.value} type="button" className="chip" disabled={option.disabled} onClick={() => choose(option.value)}>
              {option.label}
            </button>
          ),
        )}
      </div>
      <div className="guide-actions">
        {step.multi && (
          <button type="button" className="guide-next" disabled={chosen.length === 0} onClick={() => choose(chosen)}>
            次へ
          </button>
        )}
        {picked.length > 0 && (
          <>
            <button type="button" className="guide-link" onClick={back}>
              戻る
            </button>
            <button type="button" className="guide-link" onClick={restart}>
              やり直す
            </button>
          </>
        )}
        <button type="button" className="guide-link guide-close" onClick={onClose}>
          閉じる
        </button>
      </div>
    </section>
  );
}
