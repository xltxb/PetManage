import { useState, type FormEvent } from 'react'
import { useNavigate } from 'react-router'
import { Lock, ShieldCheck, User } from 'lucide-react'
import PawMark from '../../components/PawMark'
import { platformLogin } from '../../api/platform'
import { errorMessage } from '../../lib/http'

/** Login for the platform operator; separate from the store staff login. */
export default function PlatformLogin() {
  const navigate = useNavigate()
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(false)

  async function handleLogin(e: FormEvent) {
    e.preventDefault()
    setError('')
    if (!username.trim() || !password) {
      setError('请输入用户名和密码')
      return
    }
    setLoading(true)
    try {
      await platformLogin(username.trim(), password)
      navigate('/platform')
    } catch (err) {
      setError(errorMessage(err) || '登录失败')
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="relative grid min-h-screen place-items-center overflow-hidden bg-[var(--color-canvas)] px-6">
      <PawMark size={420} className="absolute -right-24 top-1/2 -translate-y-1/2 rotate-[-12deg] text-[#EFE5D6]" />
      <div className="kpi-card relative w-full max-w-sm p-8">
        <div className="mb-7 flex items-center gap-3">
          <span className="grid h-11 w-11 place-items-center rounded-xl bg-[var(--color-sidebar)] text-[var(--color-canvas)]">
            <ShieldCheck size={22} />
          </span>
          <div>
            <h1 className="font-serif text-2xl font-semibold text-[var(--color-ink)]">平台管理</h1>
            <p className="eyebrow mt-0.5">PawPrint · Platform console</p>
          </div>
        </div>
        <form onSubmit={handleLogin} className="space-y-4">
          <label className="label">
            用户名
            <span className="relative">
              <User size={16} className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-[var(--color-ink-faint)]" />
              <input
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                type="text"
                placeholder="平台管理员用户名"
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
        <p className="mt-6 text-center text-xs muted">仅供平台运营人员使用，门店员工请从 <a href="/login" className="underline">门店后台</a> 登录。</p>
      </div>
    </div>
  )
}
