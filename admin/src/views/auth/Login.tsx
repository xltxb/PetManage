import { useState, type FormEvent } from 'react'
import { useNavigate } from 'react-router'
import { Building2, Lock, User } from 'lucide-react'
import PawMark from '../../components/PawMark'
import { useAuthStore } from '../../stores/auth'
import { normalizeTenantCode } from '../../lib/tenant'

// Faint paw prints scattered over the background, as on the brand board.
const paws = [
  { left: '6%', top: '14%', size: 22, rotate: -18 }, { left: '14%', top: '72%', size: 30, rotate: 12 },
  { left: '31%', top: '8%', size: 18, rotate: 24 }, { left: '38%', top: '86%', size: 22, rotate: -8 },
  { left: '52%', top: '22%', size: 16, rotate: 30 }, { left: '60%', top: '64%', size: 26, rotate: -22 },
  { left: '88%', top: '10%', size: 24, rotate: 16 }, { left: '93%', top: '58%', size: 18, rotate: -30 },
  { left: '78%', top: '88%', size: 28, rotate: 8 },
]

export default function Login() {
  const navigate = useNavigate()
  const login = useAuthStore((s) => s.login)
  // The last merchant code is remembered so staff don't retype it.
  const [tenantCode, setTenantCode] = useState(() => localStorage.getItem('tenantCode') || '')
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(false)

  async function handleLogin(e: FormEvent) {
    e.preventDefault()
    setError('')
    setLoading(true)
    try {
      const code = normalizeTenantCode(tenantCode)
      await login(username, password, code || undefined)
      if (code) localStorage.setItem('tenantCode', code)
      else localStorage.removeItem('tenantCode')
      navigate('/')
    } catch (err) {
      const maybe = err as { response?: { data?: { message?: string } } }
      setError(maybe.response?.data?.message || '登录失败')
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="relative min-h-screen overflow-hidden bg-[var(--color-canvas)]">
      <div aria-hidden="true">
        {paws.map((p, i) => (
          <PawMark
            key={i}
            size={p.size}
            className="absolute text-[#EADFCC]"
            style={{ left: p.left, top: p.top, transform: `rotate(${p.rotate}deg)` }}
          />
        ))}
        <PawMark size={460} className="absolute -right-28 top-1/2 -translate-y-1/2 rotate-[-12deg] text-[#EFE5D6]" />
      </div>

      <div className="relative mx-auto flex min-h-screen max-w-6xl items-center gap-16 px-10 py-12">
        <section className="hidden flex-1 lg:block">
          <div className="flex items-center gap-3">
            <span className="grid h-12 w-12 place-items-center rounded-2xl bg-[var(--color-coral)] text-white shadow-[var(--shadow-coral)]">
              <PawMark size={26} />
            </span>
            <span className="text-2xl font-semibold text-[var(--color-ink)]">PawPrint</span>
          </div>
          <div className="mt-14 flex items-center gap-3 text-[var(--color-coral)]">
            <span className="h-px w-12 bg-current" />
            <span className="text-sm tracking-[0.5em]">宠物店智慧经营系统</span>
          </div>
          <h1 className="mt-5 font-serif text-[96px] font-semibold leading-none text-[var(--color-ink)]">爪迹</h1>
          <p className="mt-3 text-5xl font-bold tracking-tight text-[var(--color-coral)]">
            PawPrint<span className="text-2xl font-semibold text-[var(--color-ink-faint)]">.os</span>
          </p>
          <p className="mt-8 max-w-lg text-[15px] leading-7 muted">
            一套为现代宠物门店打造的一体化经营系统 —— 从预约排程、寄养照护、宠物健康档案，到会员关怀、商品库存与数据洞察，让每一次到店、每一笔流水都被温柔而精确地记录。
          </p>
        </section>

        <div className="kpi-card w-full max-w-sm p-8">
          <div className="mb-7">
            <h2 className="font-serif text-2xl font-semibold text-[var(--color-ink)]">欢迎回来</h2>
            <p className="mt-1 text-sm muted">登录爪迹门店后台</p>
          </div>
          <form onSubmit={handleLogin} className="space-y-4">
            <label className="label">
              商户编码
              <span className="relative">
                <Building2 size={16} className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-[var(--color-ink-faint)]" />
                <input
                  value={tenantCode}
                  onChange={(e) => setTenantCode(e.target.value)}
                  type="text"
                  placeholder="商户编码（单商户可留空）"
                  className="field py-2.5 pl-9"
                  autoComplete="organization"
                  autoCapitalize="none"
                  spellCheck={false}
                />
              </span>
            </label>
            <label className="label">
              用户名
              <span className="relative">
                <User size={16} className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-[var(--color-ink-faint)]" />
                <input
                  value={username}
                  onChange={(e) => setUsername(e.target.value)}
                  type="text"
                  placeholder="用户名"
                  className="field py-2.5 pl-9"
                  autoComplete="username"
                />
              </span>
            </label>
            <label className="label">
              密码
              <span className="relative">
                <Lock size={16} className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-[var(--color-ink-faint)]" />
                <input
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  type="password"
                  placeholder="密码"
                  className="field py-2.5 pl-9"
                  autoComplete="current-password"
                />
              </span>
            </label>
            {error && <p className="notice notice-error" role="alert">{error}</p>}
            <button type="submit" disabled={loading} className="btn btn-primary btn-block py-2.5 text-[15px]">
              {loading ? '登录中...' : '登录'}
            </button>
          </form>
          <p className="mt-6 text-center eyebrow">Pet-care operating system</p>
        </div>
      </div>
    </div>
  )
}
