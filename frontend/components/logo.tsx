import { useId } from "react";

/**
 * ロゴの絵（星あかりの空に立つガジュマル。傘のように広い樹冠と気根、葉の中に枝の形）。色は 1 色で、まわりの文字の色（ライトとダークで変わる）。
 * ファビコン（`app/icon.svg`）も同じ絵。
 */
export function Logo({ size }: { size: number }) {
  // 白抜きのマスクの id は、ロゴを同時に 2 つ描いても重ならないよう、インスタンスごとに分ける
  const maskId = `brand-mask-${useId().replace(/:/g, "")}`;
  return (
    <svg width={size} height={size} viewBox="0 0 32 32" aria-hidden="true">
      <mask id={maskId} maskUnits="userSpaceOnUse" x="0" y="0" width="32" height="32">
        <rect width="32" height="32" fill="white" />
        <path d="M16 20.4V13M16 18.5L12.1 14.6M16 18.5L19.9 14.6" fill="none" stroke="black" strokeWidth="1.35" strokeLinecap="round" />
        {/* 根元側の幹のねじれ */}
        <path d="M17.2 22.6C17.6 24.4 15 25.4 16.4 27.4M14.4 22.8C15 24 13.8 25 14 26.2" fill="none" stroke="black" strokeWidth="0.9" strokeLinecap="round" />
      </mask>
      <g fill="currentColor">
        <path d="M16 0.3 L16.9 2.4 L19 3.3 L16.9 4.2 L16 6.3 L15.1 4.2 L13 3.3 L15.1 2.4Z" />
        <path d="M8.6 2.8 L9.3 4.4 L10.9 5.1 L9.3 5.8 L8.6 7.4 L7.9 5.8 L6.3 5.1 L7.9 4.4Z" />
        <path d="M23.4 2.8 L24.1 4.4 L25.7 5.1 L24.1 5.8 L23.4 7.4 L22.7 5.8 L21.1 5.1 L22.7 4.4Z" />
        <path d="M3.4 7.2 L3.9 8.3 L5 8.8 L3.9 9.3 L3.4 10.4 L2.9 9.3 L1.8 8.8 L2.9 8.3Z" />
        <path d="M28.6 7.2 L29.1 8.3 L30.2 8.8 L29.1 9.3 L28.6 10.4 L28.1 9.3 L27 8.8 L28.1 8.3Z" />
        {/* 樹冠と幹は 1 つのまとまりにして、枝の形を抜く */}
        <g mask={`url(#${maskId})`}>
          <circle cx="16" cy="14.6" r="6.6" />
          <circle cx="10" cy="15.6" r="5.2" />
          <circle cx="22" cy="15.6" r="5.2" />
          <circle cx="5.6" cy="17.4" r="3.6" />
          <circle cx="26.4" cy="17.4" r="3.6" />
          <rect x="5.6" y="16" width="20.8" height="4.6" rx="1.5" />
          <path d="M12.6 20 H19.4 C18.7 22.5 18.9 24.6 20.2 25.9 C21.6 27.2 23.6 27.5 25.4 28.6 C23.4 28.5 21.6 28.1 20.2 28.3 C19 28.9 18 28.4 17.2 27.6 L16.2 29 L15 27.6 C13.9 28.6 12.6 28.9 11.3 28.2 C9.8 28.1 8.4 28.6 6.6 28.6 C8.4 27.5 10.4 27.1 11.8 25.9 C13.1 24.6 13.3 22.5 12.6 20Z" />
        </g>
      </g>
      <g fill="none" stroke="currentColor" strokeLinecap="round">
        {/* 気根（主役ではないので、細く薄くする）と地面 */}
        <path d="M4.2 20v3M6 20v5M7.8 20v2M9.6 20v6M11.4 20v3M20.6 20v3M22.4 20v6M24.2 20v2M26 20v5M27.8 20v3" strokeWidth="0.3" opacity="0.35" />
        <path d="M5 30.4 Q16 27.2 27 30.4" strokeWidth="1.5" />
      </g>
    </svg>
  );
}
