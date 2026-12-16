/** Flow's original F monogram. Keep it geometric so it reads as the product mark, not an AI symbol. */
export function FlowMark({ size = 20 }: { size?: number }) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="currentColor"
      aria-hidden="true"
      focusable="false"
    >
      <path d="M6.5 20V7.75A3.25 3.25 0 0 1 9.75 4.5H18v3H10.1a.6.6 0 0 0-.6.6V10H17v3h-7.5v7h-3Z" />
    </svg>
  );
}
