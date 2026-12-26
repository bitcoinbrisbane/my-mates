// The street from the app's welcome screen: a jacaranda, a ute and a 2P sign.
export function Scene() {
  const green = '#00693e'
  return (
    <svg className="scene" viewBox="0 0 780 1000" preserveAspectRatio="xMidYMax slice" role="img" aria-label="A yellow ute parked under a jacaranda, beside a two-hour parking sign">
      <defs>
        <linearGradient id="sky" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stopColor="#6ec1e4" />
          <stop offset="1" stopColor="#c3e6ee" />
        </linearGradient>
        <linearGradient id="glass" x1="0" y1="0" x2="1" y2="1">
          <stop offset="0" stopColor="#c5e3ea" />
          <stop offset="1" stopColor="#8fbfd0" />
        </linearGradient>
      </defs>
      <rect width="780" height="1000" fill="url(#sky)" />
      <path d="M0 660 Q200 590 400 632 T780 596 V800 H0Z" fill="#a8d5c2" />
      <path d="M0 716 Q250 668 470 688 T780 672 V800 H0Z" fill="#6daf8c" />

      <path d="M196 790 C202 660 192 566 150 500 H215 C225 540 231 568 234 590 C244 552 262 522 286 500 H336 C292 562 276 652 281 790Z" fill="#5c4033" />
      <ellipse cx="240" cy="440" rx="330" ry="110" fill="#6849a6" />
      <ellipse cx="110" cy="335" rx="225" ry="130" fill="#8b6bc9" />
      <ellipse cx="385" cy="305" rx="230" ry="140" fill="#8b6bc9" />
      <ellipse cx="270" cy="215" rx="205" ry="112" fill="#8b6bc9" />
      <path d="M40 258 C150 170 370 150 480 216 C380 196 190 204 40 258Z" fill="#ab92e0" />
      <path d="M0 400 C120 420 180 380 260 404 C360 430 460 380 560 376 V440 C420 520 160 560 0 546Z" fill="#6849a6" />

      <rect x="634" y="490" width="18" height="314" fill="#8a9390" />
      <rect x="546" y="194" width="192" height="300" rx="18" fill="#fff" />
      <rect x="558" y="206" width="168" height="276" rx="9" fill="none" stroke={green} strokeWidth="8" />
      <g fill={green} textAnchor="middle" fontWeight="900">
        <text x="642" y="356" fontSize="132">2P</text>
        <text x="642" y="408" fontSize="26" fontWeight="700">8am – 6pm</text>
      </g>
      <path d="M604 447 H680 M618 434 L602 447 L618 460 M666 434 L682 447 L666 460" fill="none" stroke={green} strokeWidth="8" strokeLinecap="round" strokeLinejoin="round" />

      <rect y="785" width="780" height="45" fill="#d9d5cb" />
      <rect y="828" width="780" height="20" fill="#a9a59c" />
      <rect y="848" width="780" height="152" fill="#4a524f" />
      <rect y="968" width="780" height="10" fill="#f3f1ea" />

      <ellipse cx="316" cy="920" rx="292" ry="14" fill="#2c3331" />
      <path d="M36 806 Q36 800 42 800 H262 L300 724 Q305 716 316 716 H402 Q416 716 425 728 L470 790 L566 800 Q594 805 594 832 V870 Q594 876 588 876 H42 Q36 876 36 870Z" fill="#f5b62e" />
      <path d="M36 840 H594 V870 Q594 876 588 876 H42 Q36 876 36 870Z" fill="#d4951c" />
      <rect x="36" y="800" width="226" height="10" rx="5" fill="#fbd670" />
      <rect x="36" y="812" width="12" height="28" fill="#d1232a" />
      <path d="M564 808 Q590 812 592 832 H570Z" fill="#fff3c4" />
      <path d="M286 788 L312 732 H356 V788Z M372 732 H404 L446 788 H372Z" fill="url(#glass)" />
      <path d="M268 800 V866 M364 796 V866" stroke="#b97f14" strokeWidth="3" />
      <rect x="376" y="808" width="28" height="8" rx="4" fill="#a86f10" />
      {[148, 492].map((x) => (
        <g key={x}>
          <circle cx={x} cy="878" r="56" fill="#3a2a12" />
          <circle cx={x} cy="880" r="44" fill="#1f2523" />
          <circle cx={x} cy="880" r="22" fill="#c9cfcc" />
          <circle cx={x} cy="880" r="8" fill="#6b7471" />
        </g>
      ))}
    </svg>
  )
}
