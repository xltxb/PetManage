import { useState, type ComponentType } from 'react'
import { NavLink, Outlet, useLocation } from 'react-router'
import {
  CalendarDays, ChartColumn, House, LayoutGrid, LogOut, Package, PawPrint, Settings, Store, Users, UsersRound, Wallet,
} from 'lucide-react'
import { useAuthStore } from '../stores/auth'
import PawMark from '../components/PawMark'
import { roleLabel } from '../lib/tenant'
import { STAFF_MANAGER_ROLES } from '../lib/staff'

type Icon = ComponentType<{ size?: number; strokeWidth?: number }>
/** roles: only these roles see the item; omitted means everyone. */
interface NavItem { to: string; label: string; sub: string; icon: Icon; roles?: string[] }

const navGroups: { title: string; items: NavItem[] }[] = [
  {
    title: '工作台 · WORKSPACE',
    items: [
      { to: '/', label: '经营概览', sub: 'Dashboard · 今日经营', icon: LayoutGrid },
      { to: '/appointments', label: '预约管理', sub: 'Appointments · 排程 · 到店', icon: CalendarDays },
      { to: '/boarding', label: '寄养业务', sub: 'Boarding · 入住 · 照护 · 退房', icon: House },
      { to: '/pets', label: '宠物档案', sub: 'Pets · 档案 · 健康 · 体重', icon: PawPrint },
      { to: '/members', label: '会员客户', sub: 'Members · 储值 · 积分', icon: Users },
      { to: '/inventory', label: '商品库存', sub: 'Inventory · 出入库 · 预警', icon: Package },
    ],
  },
  {
    title: '运营 · OPERATIONS',
    items: [
      { to: '/settlements', label: '结算收银', sub: 'Checkout · 收款 · 退款', icon: Wallet },
      { to: '/staff', label: '门店与员工', sub: 'Stores & Staff · 账号 · 角色', icon: UsersRound, roles: STAFF_MANAGER_ROLES },
      { to: '/analytics', label: '数据分析', sub: 'Analytics · 收入 · 留存', icon: ChartColumn },
      { to: '/settings', label: '系统设置', sub: 'Settings · 门店参数', icon: Settings },
    ],
  },
]

const allItems = navGroups.flatMap((g) => g.items)

export default function AppShell() {
  const location = useLocation()
  const stores = useAuthStore((s) => s.stores)
  const currentRole = useAuthStore((s) => s.currentRole)
  const currentStoreId = useAuthStore((s) => s.currentStoreId)
  const tenant = useAuthStore((s) => s.tenant)
  const switchStoreTo = useAuthStore((s) => s.switchStore)
  const logout = useAuthStore((s) => s.logout)
  const [selectedStore, setSelectedStore] = useState(currentStoreId)

  const page = allItems.find((n) => n.to === location.pathname)
  const storeName = stores.find((s) => s.id === currentStoreId)?.name || '门店'
  const roleName = roleLabel(currentRole)
  const visibleGroups = navGroups
    .map((g) => ({ ...g, items: g.items.filter((i) => !i.roles || i.roles.includes(currentRole)) }))
    .filter((g) => g.items.length > 0)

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
      <aside className="w-64 shrink-0 bg-[var(--color-sidebar)] text-[var(--color-canvas)] flex flex-col">
        <div className="flex items-center gap-3 px-5 pt-6 pb-7">
          <span className="grid place-items-center w-11 h-11 rounded-xl bg-[var(--color-coral)] text-white shadow-[var(--shadow-coral)]">
            <PawMark size={24} />
          </span>
          <div className="leading-tight">
            <div className="text-[19px] font-semibold tracking-wide">PawPrint</div>
            <div className="text-[11px] tracking-[0.3em] text-white/50">爪迹 · 智慧经营</div>
          </div>
        </div>
        <nav className="flex-1 px-4 overflow-y-auto space-y-6" aria-label="主导航">
          {visibleGroups.map((group) => (
            <div key={group.title}>
              <div className="eyebrow px-3 mb-2 text-white/35">{group.title}</div>
              <div className="space-y-1">
                {group.items.map((item) => (
                  <NavLink key={item.to} to={item.to} end={item.to === '/'} className="nav-item">
                    <item.icon size={18} strokeWidth={1.75} />
                    <span>{item.label}</span>
                  </NavLink>
                ))}
              </div>
            </div>
          ))}
        </nav>
        <div className="m-4 flex items-center gap-3 rounded-xl bg-white/5 px-3 py-3">
          <span className="grid place-items-center w-9 h-9 rounded-lg bg-[var(--color-pine)] text-white">
            <Store size={17} strokeWidth={2} />
          </span>
          <div className="min-w-0 leading-tight">
            {tenant && (
              <div className="mb-0.5 truncate text-[11px] text-white/45" title={`商户编码 ${tenant.code}`}>
                {tenant.name}
              </div>
            )}
            <div className="text-sm font-semibold truncate">{storeName}</div>
            <div className="text-xs text-white/50">{roleName}</div>
          </div>
        </div>
      </aside>

      {/* Main */}
      <main className="flex-1 min-w-0 overflow-y-auto bg-[var(--color-canvas)]">
        <header className="sticky top-0 z-10 flex items-center justify-between gap-4 border-b border-[var(--color-line)] bg-[var(--color-surface)]/95 px-8 py-4 backdrop-blur">
          <div>
            <h1 className="font-serif text-[22px] font-semibold leading-tight text-[var(--color-ink)]">{page?.label || '爪迹'}</h1>
            {page && <div className="eyebrow mt-1">{page.sub}</div>}
          </div>
          <div className="flex items-center gap-3">
            <label className="sr-only" htmlFor="store-switcher">当前门店</label>
            <div className="relative">
              <Store size={15} className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-[var(--color-ink-faint)]" />
              <select
                id="store-switcher"
                value={selectedStore}
                onChange={(e) => switchStore(Number(e.target.value))}
                className="field w-auto py-1.5 pl-9 pr-8"
              >
                {stores.map((s) => (
                  <option key={s.id} value={s.id}>{s.name}</option>
                ))}
              </select>
            </div>
            <button onClick={logout} className="btn btn-soft btn-sm" title="退出登录">
              <LogOut size={14} />
              退出
            </button>
          </div>
        </header>
        <div className="px-8 py-6">
          <Outlet />
        </div>
      </main>
    </div>
  )
}
