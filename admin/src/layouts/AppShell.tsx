import { useState } from 'react'
import { NavLink, Outlet, useLocation } from 'react-router'
import { useAuthStore } from '../stores/auth'

const navItems = [
  { to: '/', label: '经营概览', icon: '📊' },
  { to: '/appointments', label: '预约管理', icon: '📅' },
  { to: '/boarding', label: '寄养业务', icon: '🏠' },
  { to: '/pets', label: '宠物档案', icon: '🐕' },
  { to: '/members', label: '会员客户', icon: '👥' },
  { to: '/inventory', label: '商品库存', icon: '📦' },
  { to: '/settlements', label: '结算收银', icon: '💰' },
  { to: '/analytics', label: '数据分析', icon: '📈' },
  { to: '/settings', label: '系统设置', icon: '⚙️' },
]

export default function AppShell() {
  const location = useLocation()
  const stores = useAuthStore((s) => s.stores)
  const currentRole = useAuthStore((s) => s.currentRole)
  const currentStoreId = useAuthStore((s) => s.currentStoreId)
  const switchStoreTo = useAuthStore((s) => s.switchStore)
  const logout = useAuthStore((s) => s.logout)
  const [selectedStore, setSelectedStore] = useState(currentStoreId)

  const pageTitle = navItems.find((n) => n.to === location.pathname)?.label || '爪迹'

  async function switchStore(storeId: number) {
    setSelectedStore(storeId)
    try {
      await switchStoreTo(storeId)
      window.location.reload()
    } catch {
      setSelectedStore(useAuthStore.getState().currentStoreId)
      alert('切换门店失败，请确认您有该门店的权限')
    }
  }

  return (
    <div className="flex h-screen">
      {/* Sidebar */}
      <aside className="w-60 bg-[var(--color-sidebar)] text-[var(--color-canvas)] flex flex-col">
        <div className="p-5 text-xl font-bold tracking-wide border-b border-white/10">🐾 爪迹 PawPrint</div>
        <nav className="flex-1 p-3 space-y-1 overflow-y-auto">
          {navItems.map((item) => (
            <NavLink
              key={item.to}
              to={item.to}
              // "/" must match exactly, or 经营概览 stays highlighted on every page.
              end={item.to === '/'}
              className={({ isActive }) =>
                'flex items-center gap-3 px-3 py-2.5 rounded-lg text-sm hover:bg-white/10 transition-colors' +
                (isActive ? ' bg-[var(--color-coral)] text-white' : '')
              }
            >
              <span>{item.icon}</span>
              <span>{item.label}</span>
            </NavLink>
          ))}
        </nav>
        <div className="p-3 border-t border-white/10 text-xs text-white/50">{currentRole} · 旗舰店</div>
      </aside>
      {/* Main */}
      <main className="flex-1 overflow-y-auto bg-[var(--color-canvas)]">
        <header className="h-14 bg-[var(--color-surface)] border-b border-black/5 flex items-center justify-between px-6">
          <h1 className="text-lg font-semibold text-[var(--color-ink)]">{pageTitle}</h1>
          <div className="flex items-center gap-3">
            <select
              value={selectedStore}
              onChange={(e) => switchStore(Number(e.target.value))}
              className="text-sm bg-transparent border rounded px-2 py-1 text-[var(--color-ink)]"
            >
              {stores.map((s) => (
                <option key={s.id} value={s.id}>
                  {s.name}
                </option>
              ))}
            </select>
            <button onClick={logout} className="text-sm text-[var(--color-berry)] hover:underline">
              退出
            </button>
          </div>
        </header>
        <div className="p-6">
          <Outlet />
        </div>
      </main>
    </div>
  )
}
