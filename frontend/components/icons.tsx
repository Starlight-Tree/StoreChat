// 画面で使う線のアイコン。文字の色になる。意味は、ボタンの名前（aria-label か、文字）で伝える。
import type { ReactNode } from "react";

function Icon({ size, children }: { size: number; children: ReactNode }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      {children}
    </svg>
  );
}

export const MoreIcon = ({ size = 16 }) => (
  <Icon size={size}>
    <path d="M5 12h.01M12 12h.01M19 12h.01" />
  </Icon>
);

export const HomeIcon = ({ size = 16 }) => (
  <Icon size={size}>
    <path d="M4 10.5 12 4l8 6.5V20H4zM9.5 20v-6h5v6" />
  </Icon>
);

export const PlusIcon = ({ size = 16 }) => (
  <Icon size={size}>
    <path d="M12 5v14M5 12h14" />
  </Icon>
);

export const ChartIcon = ({ size = 16 }) => (
  <Icon size={size}>
    <path d="M4 20V10M10 20V4M16 20v-7M22 20H2" />
  </Icon>
);

export const ChevronDownIcon = ({ size = 12 }) => (
  <Icon size={size}>
    <path d="m6 9 6 6 6-6" />
  </Icon>
);

export const PencilIcon = ({ size = 16 }) => (
  <Icon size={size}>
    <path d="M4 20h4L19 9l-4-4L4 16v4zM13.5 6.5l4 4" />
  </Icon>
);

export const DownloadIcon = ({ size = 16 }) => (
  <Icon size={size}>
    <path d="M12 4v11M7 11l5 5 5-5M5 20h14" />
  </Icon>
);

export const ArrowDownIcon = ({ size = 16 }) => (
  <Icon size={size}>
    <path d="M12 5v14M6 13l6 6 6-6" />
  </Icon>
);

export const PanelIcon = ({ size = 18 }) => (
  <Icon size={size}>
    <rect x="3" y="4" width="18" height="16" rx="2.5" />
    <path d="M9 4v16" />
  </Icon>
);

export const SidePanelIcon = ({ size = 16 }) => (
  <Icon size={size}>
    <rect x="3" y="4" width="18" height="16" rx="2.5" />
    <path d="M15 4v16" />
  </Icon>
);

export const WidenIcon = ({ size = 16 }) => (
  <Icon size={size}>
    <path d="M14 4h6v6M20 4l-7 7M10 20H4v-6M4 20l7-7" />
  </Icon>
);

export const CloseIcon = ({ size = 16 }) => (
  <Icon size={size}>
    <path d="M6 6l12 12M18 6 6 18" />
  </Icon>
);

export const UserIcon = ({ size = 16 }) => (
  <Icon size={size}>
    <circle cx="12" cy="8" r="3.5" />
    <path d="M5 20c0-3.6 3.1-6 7-6s7 2.4 7 6" />
  </Icon>
);

export const ArrowUpIcon = ({ size = 18 }) => (
  <Icon size={size}>
    <path d="M12 19V5M5.5 11.5 12 5l6.5 6.5" />
  </Icon>
);

export const SunIcon = ({ size = 16 }) => (
  <Icon size={size}>
    <circle cx="12" cy="12" r="3.8" />
    <path d="M12 3v2M12 19v2M3 12h2M19 12h2M5.6 5.6 7 7M17 17l1.4 1.4M5.6 18.4 7 17M17 7l1.4-1.4" />
  </Icon>
);

export const MoonIcon = ({ size = 16 }) => (
  <Icon size={size}>
    <path d="M20 14.2A8 8 0 0 1 9.8 4a8 8 0 1 0 10.2 10.2z" />
  </Icon>
);

export const MonitorIcon = ({ size = 16 }) => (
  <Icon size={size}>
    <rect x="3" y="4" width="18" height="12" rx="2" />
    <path d="M8 20h8M12 16v4" />
  </Icon>
);

// ガイドの絵はフクロウ（知恵・先生の意味）。Solar Icons の owl-linear。
// "Solar Icons" by 480 Design (https://www.figma.com/community/file/1166831539721848736),
// licensed under CC BY 4.0 (https://creativecommons.org/licenses/by/4.0/).
export const GuideIcon = ({ size = 16 }) => (
  <Icon size={size}>
    <g strokeWidth="1.5">
      <path d="M5.4998 9.55069C5.4998 6.35069 5.1998 4.05069 6.1998 3.05069C6.9998 2.25069 8.7998 4.05069 9.9998 4.55069C11.1998 4.25069 12.7998 4.25069 13.9998 4.55069C15.1998 4.05069 16.9998 2.25069 17.7998 3.05069C18.7998 4.05069 18.4998 6.35069 18.4998 9.55069C19.3998 11.3507 19.4998 14.0507 18.3998 16.3507C17.1998 18.7507 14.7998 19.7507 11.9998 19.7507C9.1998 19.7507 6.7998 18.7507 5.5998 16.3507C4.4998 14.0507 4.5998 11.3507 5.4998 9.55069Z" />
      <path d="M11.5998 9.15067C11.5998 10.4762 10.5253 11.5507 9.1998 11.5507C7.8743 11.5507 6.7998 10.4762 6.7998 9.15067C6.7998 7.82517 7.8743 6.75067 9.1998 6.75067C10.5253 6.75067 11.5998 7.82517 11.5998 9.15067Z" />
      <path d="M17.2004 9.15067C17.2004 10.4762 16.1259 11.5507 14.8004 11.5507C13.4749 11.5507 12.4004 10.4762 12.4004 9.15067C12.4004 7.82517 13.4749 6.75067 14.8004 6.75067C16.1259 6.75067 17.2004 7.82517 17.2004 9.15067Z" />
      <path d="M9.2002 9.15076H9.2003M14.7998 9.15076H14.7999M11 11.7507L12 13.3507L13 11.7507" />
      <path d="M4.80469 13.0507C7.19979 14.1507 7.99979 16.1507 7.79979 18.732M19.1954 13.0507C16.8003 14.1507 16.0003 16.1507 16.2003 18.732" />
      <path d="M9.7998 19.5161V21.1507M14.2002 19.5161V21.1507" />
    </g>
  </Icon>
);

/** A3 のレポート（横長の紙と、行） */
export const ReportIcon = ({ size = 16 }) => (
  <Icon size={size}>
    <rect x="2.5" y="5" width="19" height="14" rx="1.5" />
    <path d="M6 9h5M6 12h5M6 15h3M14 9v6M17 11v4" />
  </Icon>
);
