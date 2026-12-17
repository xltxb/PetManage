import type { CSSProperties } from 'react'

/** The filled paw print of the brand: four toes over a pad. */
export default function PawMark({ size = 24, className, style }: { size?: number; className?: string; style?: CSSProperties }) {
  return (
    <svg width={size} height={size} viewBox="0 0 64 64" fill="currentColor" className={className} style={style} aria-hidden="true">
      <ellipse cx="13" cy="29" rx="6.5" ry="8.5" transform="rotate(-22 13 29)" />
      <ellipse cx="24.5" cy="16" rx="7" ry="9" transform="rotate(-8 24.5 16)" />
      <ellipse cx="39.5" cy="16" rx="7" ry="9" transform="rotate(8 39.5 16)" />
      <ellipse cx="51" cy="29" rx="6.5" ry="8.5" transform="rotate(22 51 29)" />
      <path d="M32 31c-8.6 0-17.5 9.4-17.5 17.2 0 5.2 3.8 8.3 8.6 8.3 3.6 0 5.6-1.7 8.9-1.7s5.3 1.7 8.9 1.7c4.8 0 8.6-3.1 8.6-8.3C49.5 40.4 40.6 31 32 31z" />
    </svg>
  )
}
