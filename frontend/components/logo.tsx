/** ロゴ。色は、まわりの文字の色（ライトとダークで変わる）。 */
export function Logo({ size }: { size: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d="M4 4.5h16v11.5H9.5L4 20.5z" />
      <path d="M8.5 13v-3" />
      <path d="M12 13V8" />
      <path d="M15.5 13v-5" />
    </svg>
  );
}
