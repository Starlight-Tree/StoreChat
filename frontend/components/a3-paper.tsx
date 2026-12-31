"use client";

// A3 のレポートの紙（C-19。docs/adr/0059-a3-report.md）。紙の部品は API が作り、ここでは並べるだけ（数を計算しない）。
// 紙は幅 1280px の決まった大きさで組み、入れ物の幅に合わせて縮める（MixSim と同じ）。ダークの画面でも、紙は白い。
// 対策の欄は、画面で書ける。書いた文は保存せず、「PDF で保存」のときに API へ送って紙に載せる。
import { useEffect, useRef, useState } from "react";
import type { A3Chart, A3Measures, A3Paper, A3Section, A3Table } from "@/lib/api";
import type { AnswerRef } from "@/lib/exchange";
import { DownloadIcon } from "./icons";
import { Button } from "./ui/button";

/** 紙の幅（px）。A3 横（420 × 297 mm）の比で、高さは中身に合わせて伸びる */
const SHEET_WIDTH = 1280;
const MEASURE_LIMIT = 200;

export type Field = keyof A3Measures;
const FIELDS: { key: Field; label: string; rows: number }[] = [
  { key: "action", label: "対策", rows: 9 },
  { key: "owner", label: "担当", rows: 2 },
  { key: "due", label: "期日", rows: 2 },
  { key: "check", label: "確かめる日", rows: 2 },
];

// 紙の色。画面のテーマによらず、印刷と同じ白い紙（PDF と同じ色）
const INK = "#1f2328";
const BODY = "#4a515b";
const MUTED = "#5c6470";
const RULE = "#b4bac4";
const HEAD = "#eef0f3";
const SERIES = ["#257de0", "#f47230", "#00b894", "#2c4fcf", "#8a919b"];

/** 紙 1 枚の中身と、対策の欄に書いた文。まだ紙も失敗も無ければ、作っているところ */
export type PaperState = { paper?: A3Paper; error?: string; measures: Required<A3Measures> };

const BLANK: PaperState = { measures: { action: "", owner: "", due: "", check: "" } };

/**
 * 会話に出した紙（キーは、やり取りの番号）。会話のページとパネルを行き来すると、紙の部品は作り直されるので、会話の側で持つ。
 * 部品で持つと、書いた文が消え、紙を作り直すたびに 1 日の回数も減る（docs/adr/0059-a3-report.md）
 */
export function usePapers() {
  const [papers, setPapers] = useState<Record<number, PaperState>>({});
  const change = (id: number, next: (before: PaperState) => Partial<PaperState>) =>
    setPapers((all) => {
      const before = all[id] ?? BLANK;
      return { ...all, [id]: { ...before, ...next(before) } };
    });

  async function make(id: number, conversation: string, answer: AnswerRef) {
    change(id, () => BLANK);
    try {
      const response = await fetch("/api/reports/a3", {
        method: "POST",
        headers: { "Content-Type": "application/json", Accept: "application/json" },
        body: JSON.stringify({ conversation_id: conversation, ...answer }),
      });
      if (response.status === 401) {
        window.location.replace("/login");
        return;
      }
      const body = await response.json();
      change(id, () => (response.ok ? { paper: body as A3Paper } : { error: body.message ?? "レポートを作れませんでした。" }));
    } catch {
      change(id, () => ({ error: "サーバーにつながりませんでした。" }));
    }
  }

  const write = (id: number, key: Field, value: string) => change(id, ({ measures }) => ({ measures: { ...measures, [key]: value.slice(0, MEASURE_LIMIT) } }));
  return { papers, make, write };
}

export function A3PaperView({
  conversation,
  answer: { answer, answer_id },
  state: { paper, error, measures },
  onMeasure,
}: {
  conversation: string;
  answer: AnswerRef;
  state: PaperState;
  onMeasure: (key: Field, value: string) => void;
}) {
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState<string>();
  const frame = useRef<HTMLDivElement>(null);
  const [scale, setScale] = useState(0.6);

  // 入れ物の幅に合わせて、紙を縮める
  useEffect(() => {
    const element = frame.current;
    if (!element) return;
    const observer = new ResizeObserver(([entry]) => {
      if (entry) setScale(Math.min(1, entry.contentRect.width / SHEET_WIDTH));
    });
    observer.observe(element);
    return () => observer.disconnect();
  }, [paper]);

  async function save() {
    setSaving(true);
    setSaveError(undefined);
    try {
      const response = await fetch("/api/reports/a3", {
        method: "POST",
        headers: { "Content-Type": "application/json", Accept: "application/pdf" },
        body: JSON.stringify({ conversation_id: conversation, answer, answer_id, measures }),
      });
      if (!response.ok) {
        const body = await response.json().catch(() => ({}));
        setSaveError(body.message ?? "PDF を作れませんでした。");
      } else {
        const name = /filename="([^"]+)"/.exec(response.headers.get("content-disposition") ?? "")?.[1] ?? "storechat-a3.pdf";
        const url = URL.createObjectURL(await response.blob());
        const link = document.createElement("a");
        link.href = url;
        link.download = name;
        link.click();
        URL.revokeObjectURL(url);
      }
    } catch {
      setSaveError("サーバーにつながりませんでした。");
    }
    setSaving(false);
  }

  if (error) {
    return (
      <p className="rounded-md border border-destructive-border bg-destructive-bg px-4 py-3 text-[14px] text-destructive-text" role="alert">
        {error}
      </p>
    );
  }
  if (!paper) {
    return (
      <p className="text-[14px] text-muted-foreground" role="status">
        レポートを作っています…
      </p>
    );
  }
  return (
    <figure className="a3-paper m-0 flex flex-col gap-2" aria-label={`A3 のレポート：${paper.title}`}>
      <div className="flex items-center justify-end gap-2">
        {saveError && (
          <span className="text-[13px] text-destructive-text" role="alert">
            {saveError}
          </span>
        )}
        <Button type="button" variant="outline" className="inline-flex items-center gap-1.5" disabled={saving} onClick={() => void save()}>
          <DownloadIcon />
          PDF で保存
        </Button>
      </div>
      <div ref={frame} className="w-full overflow-hidden rounded-md shadow-[0_2px_10px_var(--shadow)]">
        <Sheet paper={paper} measures={measures} onMeasure={onMeasure} scale={scale} />
      </div>
    </figure>
  );
}

function Sheet({
  paper,
  measures,
  onMeasure,
  scale,
}: {
  paper: A3Paper;
  measures: Required<A3Measures>;
  onMeasure: (key: Field, value: string) => void;
  scale: number;
}) {
  return (
    <div
      className="a3-sheet flex flex-col"
      style={{ zoom: scale, width: SHEET_WIDTH, minHeight: (SHEET_WIDTH * 297) / 420, background: "#ffffff", color: INK, padding: "34px 40px 22px", border: `1px solid ${BODY}`, fontSize: 13, lineHeight: 1.55 }}
    >
      <h3 style={{ fontSize: 26, fontWeight: 700, margin: 0, paddingBottom: 6, borderBottom: `2.5px solid ${INK}` }}>{paper.title}</h3>
      <dl className="grid" style={{ gridTemplateColumns: "auto 1fr auto 1fr auto 1fr", margin: "12px 0 18px", border: `1px solid ${RULE}`, borderBottom: 0 }}>
        {paper.facts.map((fact) => (
          <div key={fact.term} className="contents">
            <dt style={{ background: HEAD, color: BODY, fontWeight: 700, padding: "4px 10px", borderBottom: `1px solid ${RULE}`, borderRight: `1px solid ${RULE}` }}>{fact.term}</dt>
            <dd style={{ margin: 0, padding: "4px 10px", borderBottom: `1px solid ${RULE}`, borderRight: `1px solid ${RULE}` }}>{fact.text}</dd>
          </div>
        ))}
      </dl>
      <div className="grid flex-1" style={{ gridTemplateColumns: "40fr 32fr 28fr", gap: 24 }}>
        <section className="flex min-w-0 flex-col" style={{ gap: 14 }}>
          <ColumnHead>背景・現状</ColumnHead>
          {paper.summary && <p style={{ margin: 0, fontSize: 16, fontWeight: 700 }}>{paper.summary}</p>}
          {paper.chart && <ChartView chart={paper.chart} />}
          <TableView table={paper.table} label="結果の表" />
        </section>
        <section className="flex min-w-0 flex-col" style={{ gap: 14 }}>
          <ColumnHead>分析</ColumnHead>
          {paper.analysis.map((section) => (
            <SectionView key={section.title} section={section} />
          ))}
        </section>
        <section className="flex min-w-0 flex-col" style={{ gap: 10 }}>
          <ColumnHead>対策・フォロー</ColumnHead>
          {FIELDS.map((field) => (
            <label key={field.key} className="flex flex-col" style={{ border: `1px solid ${RULE}`, padding: "6px 10px", gap: 4, flex: field.key === "action" ? 1 : undefined }}>
              <span style={{ fontSize: 12, fontWeight: 700, color: BODY }}>{field.label}</span>
              <textarea
                aria-label={field.label}
                rows={field.rows}
                maxLength={MEASURE_LIMIT}
                value={measures[field.key]}
                onChange={(event) => onMeasure(field.key, event.target.value)}
                placeholder="ここに書くか、空のまま印刷して手で書く"
                className="resize-none outline-offset-2 placeholder:text-[#5c6470]"
                style={{ flex: 1, fontSize: 16, lineHeight: 1.6, color: INK, background: "transparent", border: 0, backgroundImage: `repeating-linear-gradient(transparent 0 25px, #c9ced6 25px 26px)` }}
              />
            </label>
          ))}
        </section>
      </div>
      <footer className="flex items-end justify-between" style={{ marginTop: 16, paddingTop: 8, borderTop: `1px solid ${RULE}`, fontSize: 11.5, color: MUTED, gap: 24 }}>
        <div>
          <p style={{ margin: 0, color: BODY }}>根拠: {paper.basis}</p>
          <p style={{ margin: 0 }}>{paper.note}</p>
        </div>
        <strong style={{ fontSize: 12.5 }}>StoreChat</strong>
      </footer>
    </div>
  );
}

function ColumnHead({ children }: { children: string }) {
  return <h4 style={{ margin: 0, fontSize: 17, fontWeight: 700, paddingBottom: 4, borderBottom: `1.5px solid ${BODY}` }}>{children}</h4>;
}

function SectionView({ section }: { section: A3Section }) {
  return (
    <div className="flex flex-col" style={{ gap: 6 }}>
      <h5 style={{ margin: 0, fontSize: 14.5, fontWeight: 700 }}>{section.title}</h5>
      {section.facts.length > 0 && (
        <dl className="grid" style={{ gridTemplateColumns: "auto 1fr", margin: 0, border: `1px solid ${RULE}`, borderBottom: 0 }}>
          {section.facts.map((fact) => (
            <div key={fact.term} className="contents">
              <dt style={{ background: HEAD, color: BODY, fontWeight: 700, padding: "3px 10px", borderBottom: `1px solid ${RULE}`, borderRight: `1px solid ${RULE}` }}>{fact.term}</dt>
              <dd style={{ margin: 0, padding: "3px 10px", borderBottom: `1px solid ${RULE}` }}>{fact.text}</dd>
            </div>
          ))}
        </dl>
      )}
      {(section.table.columns.length > 0 || section.table.note) && <TableView table={section.table} label={section.title} />}
      {section.note && <p style={{ margin: 0, fontSize: 11.5, color: MUTED }}>{section.note}</p>}
    </div>
  );
}

function TableView({ table, label }: { table: A3Table; label: string }) {
  const cell = { padding: "3px 8px", border: `1px solid ${RULE}` } as const;
  return (
    <div className="flex flex-col" style={{ gap: 4 }}>
      {table.columns.length > 0 && (
        <table aria-label={label} style={{ borderCollapse: "collapse", width: "100%", fontVariantNumeric: "tabular-nums" }}>
          <thead>
            <tr>
              {table.columns.map((column) => (
                <th key={column.label} scope="col" style={{ ...cell, background: HEAD, color: BODY, textAlign: column.numeric ? "right" : "left" }}>
                  {column.label}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {table.rows.map((row, index) => (
              <tr key={index}>
                {row.map((value, i) => (
                  <td key={i} style={{ ...cell, textAlign: table.columns[i]?.numeric ? "right" : "left" }}>
                    {value}
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      )}
      {table.note && <p style={{ margin: 0, fontSize: 11.5, color: MUTED }}>{table.note}</p>}
    </div>
  );
}

const plain = new Intl.NumberFormat("ja-JP", { maximumFractionDigits: 2 });

/** 目盛りの間隔（4 つほどに区切る、きりのよい値） */
function step(span: number) {
  if (span <= 0) return 1;
  const raw = span / 4;
  const magnitude = 10 ** Math.floor(Math.log10(raw));
  for (const n of [1, 2, 2.5, 5]) if (raw / magnitude <= n) return n * magnitude;
  return 10 * magnitude;
}

/** 主なグラフ（PDF と同じ形: 時系列は折れ線、名前ごとは横棒）。値は API のまま */
function ChartView({ chart }: { chart: A3Chart }) {
  const values = chart.series.flatMap((series) => series.points.map((point) => point.value));
  const span = step(Math.max(0, ...values) - Math.min(0, ...values));
  const low = Math.floor(Math.min(0, ...values) / span) * span;
  const high = Math.max(span, Math.ceil(Math.max(0, ...values) / span) * span);
  const ticks: number[] = [];
  for (let v = low; v <= high + span / 2; v += span) ticks.push(v);
  const width = 460;
  const legend = chart.series.length > 1 && (
    <p className="flex flex-wrap" style={{ margin: 0, gap: 14, fontSize: 11.5, color: BODY }}>
      {chart.series.map((series, i) => (
        <span key={series.name} className="inline-flex items-center" style={{ gap: 6 }}>
          <svg width="22" height="8" aria-hidden="true">
            <line x1="0" y1="4" x2="22" y2="4" stroke={SERIES[i % SERIES.length]} strokeWidth="2.5" strokeDasharray={series.dashed ? "5 4" : undefined} />
          </svg>
          {series.name}
        </span>
      ))}
    </p>
  );
  if (chart.type === "bar") {
    const rowHeight = 12 * Math.max(1, chart.series.length) + 8;
    const nameWidth = 120;
    const plotWidth = width - nameWidth - 70;
    const x = (v: number) => nameWidth + (plotWidth * (v - low)) / (high - low);
    const height = rowHeight * chart.labels.length + 22;
    return (
      <div className="flex flex-col" style={{ gap: 4 }}>
        <h5 style={{ margin: 0, fontSize: 14.5, fontWeight: 700 }}>{chart.title}</h5>
        <svg viewBox={`0 0 ${width} ${height}`} width="100%" role="img" aria-label={`${chart.title}のグラフ（値は下の表）`}>
          {ticks.map((v) => (
            <g key={v}>
              <line x1={x(v)} y1="0" x2={x(v)} y2={height - 18} stroke="#e1e4e9" strokeWidth="1" />
              <text x={x(v)} y={height - 4} fontSize="10" fill={MUTED} textAnchor="middle">
                {plain.format(v)}
              </text>
            </g>
          ))}
          {chart.labels.map((label, row) => (
            <g key={label + row}>
              <text x="0" y={row * rowHeight + rowHeight / 2 + 4} fontSize="11" fill={INK}>
                {label.length > 10 ? `${label.slice(0, 9)}…` : label}
              </text>
              {chart.series.map((series, i) => {
                const point = series.points.find((p) => p.index === row);
                if (!point) return null;
                const color = SERIES[i % SERIES.length];
                const y = row * rowHeight + 4 + i * 12;
                const [from, to] = [x(Math.min(0, point.value)), x(Math.max(0, point.value))];
                return (
                  <g key={series.name}>
                    <rect x={from} y={y} width={Math.max(1, to - from)} height="9" fill={series.dashed ? "none" : color} stroke={series.dashed ? color : undefined} />
                    <text x={to + 4} y={y + 8} fontSize="10" fill={BODY}>
                      {plain.format(point.value)}
                    </text>
                  </g>
                );
              })}
            </g>
          ))}
        </svg>
        {legend}
        {chart.unit && <p style={{ margin: 0, fontSize: 11, color: MUTED }}>単位: {chart.unit}</p>}
      </div>
    );
  }
  const height = 200;
  const left = 70;
  const plotWidth = width - left - 10;
  const plotHeight = height - 30;
  const count = chart.labels.length;
  const x = (index: number) => left + (count <= 1 ? plotWidth / 2 : (plotWidth * index) / (count - 1));
  const y = (v: number) => 8 + plotHeight * (1 - (v - low) / (high - low));
  const every = Math.max(1, Math.ceil(count / 7));
  return (
    <div className="flex flex-col" style={{ gap: 4 }}>
      <h5 style={{ margin: 0, fontSize: 14.5, fontWeight: 700 }}>{chart.title}</h5>
      <svg viewBox={`0 0 ${width} ${height}`} width="100%" role="img" aria-label={`${chart.title}のグラフ（値は下の表）`}>
        {ticks.map((v) => (
          <g key={v}>
            <line x1={left} y1={y(v)} x2={width - 10} y2={y(v)} stroke="#e1e4e9" strokeWidth="1" />
            <text x={left - 6} y={y(v) + 4} fontSize="10" fill={MUTED} textAnchor="end">
              {plain.format(v)}
            </text>
          </g>
        ))}
        {/* 両端の字は、端に寄せる（中央に寄せると、右端の字が枠の外に切れる）。最後の字に近すぎる字は出さない */}
        {chart.labels.map((label, index) =>
          index === count - 1 || (index % every === 0 && count - 1 - index >= every) ? (
            <text key={index} x={x(index)} y={height - 6} fontSize="10" fill={MUTED} textAnchor={count > 1 && index === 0 ? "start" : count > 1 && index === count - 1 ? "end" : "middle"}>
              {label}
            </text>
          ) : null,
        )}
        {chart.series.map((series, i) => {
          const color = SERIES[i % SERIES.length];
          const path = series.points
            .map((point, n) => {
              const gap = n > 0 && point.index !== (series.points[n - 1]?.index ?? -2) + 1;
              return `${n === 0 || gap ? "M" : "L"}${x(point.index).toFixed(1)},${y(point.value).toFixed(1)}`;
            })
            .join("");
          return <path key={series.name} d={path} fill="none" stroke={color} strokeWidth="2" strokeDasharray={series.dashed ? "6 4" : undefined} />;
        })}
      </svg>
      {legend}
      {chart.unit && <p style={{ margin: 0, fontSize: 11, color: MUTED }}>単位: {chart.unit}</p>}
    </div>
  );
}
