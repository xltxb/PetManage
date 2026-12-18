import { Outlet } from 'react-router'
import { LogOut, ShieldCheck, UserRound } from 'lucide-react'
import { platformLogout, platformUser } from '../../api/platform'

/** The platform console's frame: a slim header and the page below it. */
export default function PlatformLayout() {
  const username = platformUser()
  return (
    <div className="min-h-screen bg-[var(--color-canvas)]">
      <header className="sticky top-0 z-10 bg-[var(--color-sidebar)] text-[var(--color-canvas)]">
        <div className="mx-auto flex max-w-7xl items-center justify-between gap-4 px-8 py-3.5">
          <div className="flex items-center gap-3">
            <span className="grid h-9 w-9 place-items-center rounded-lg bg-[var(--color-coral)] text-white shadow-[var(--shadow-coral)]">
              <ShieldCheck size={18} />
            </span>
            <div className="leading-tight">
              <div className="text-[17px] font-semibold tracking-wide">平台管理</div>
              <div className="text-[11px] tracking-[0.2em] text-white/50">PAWPRINT · PLATFORM</div>
            </div>
          </div>
          <div className="flex items-center gap-3">
            {username && (
              <span className="flex items-center gap-1.5 text-sm text-white/75">
                <UserRound size={15} />
                {username}
              </span>
            )}
            <button onClick={platformLogout} className="btn btn-sm border border-white/15 bg-white/5 text-[var(--color-canvas)] hover:bg-white/10" title="退出平台管理">
              <LogOut size={14} />
              退出
            </button>
          </div>
        </div>
      </header>
      <main className="mx-auto max-w-7xl px-8 py-6">
        <Outlet />
      </main>
    </div>
  )
}
