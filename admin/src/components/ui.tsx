// Small building blocks shared by the pages, in the Tender Precision style.
import type { ComponentType, ReactNode } from 'react'
import { CircleAlert, CircleCheck } from 'lucide-react'
import PawMark from './PawMark'

type Icon = ComponentType<{ size?: number; strokeWidth?: number; className?: string }>
export type Tone = 'coral' | 'pine' | 'honey' | 'sky' | 'berry'

/** A card heading: serif title, optional mono caption, optional right side. */
export function CardHeader({ title, sub, right }: { title: ReactNode; sub?: string; right?: ReactNode }) {
  return (
    <div className="card-head">
      <div>
        <h4 className="card-title">{title}</h4>
        {sub && <span className="eyebrow">{sub}</span>}
      </div>
      {right}
    </div>
  )
}

/** A headline figure with its icon, label, optional unit and footnote. */
export function KpiCard({ icon: IconC, tone, label, value, unit, foot }: {
  icon: Icon
  tone: Tone
  label: string
  value: ReactNode
  unit?: string
  foot?: ReactNode
}) {
  return (
    <div className="kpi-card flex flex-col gap-3">
      <span className={`icon-tile tone-${tone}`}><IconC size={18} strokeWidth={2} /></span>
      <div>
        <p className="text-[13px] muted">{label}</p>
        <p className="mt-1 flex items-baseline gap-1">
          <span className="num text-[28px] font-semibold leading-none text-[var(--color-ink)]">{value}</span>
          {unit && <span className="text-[13px] muted">{unit}</span>}
        </p>
      </div>
      {foot && <p className="text-xs muted">{foot}</p>}
    </div>
  )
}

const avatarTones: Tone[] = ['coral', 'pine', 'honey', 'sky', 'berry']

/** A name's first character on a colour picked from its id, so it stays the same. */
export function Avatar({ name, id, large }: { name: string; id?: number; large?: boolean }) {
  const tone = avatarTones[Math.abs(id ?? [...name].reduce((n, ch) => n + ch.charCodeAt(0), 0)) % avatarTones.length]
  return (
    <span className={`avatar avatar-${tone}${large ? ' avatar-lg' : ''}`} aria-hidden="true">
      {[...name][0] || '?'}
    </span>
  )
}

/** "Nothing here" with the paw-print mark. */
export function EmptyState({ children }: { children: ReactNode }) {
  return (
    <div className="empty">
      <PawMark size={26} />
      <span>{children}</span>
    </div>
  )
}

/** An error or success message above a page's content. */
export function Notice({ kind, children }: { kind: 'error' | 'success'; children: ReactNode }) {
  const IconC = kind === 'error' ? CircleAlert : CircleCheck
  return (
    <p className={`notice notice-${kind}`} role={kind === 'error' ? 'alert' : 'status'}>
      <IconC size={16} strokeWidth={2} />
      <span>{children}</span>
    </p>
  )
}
