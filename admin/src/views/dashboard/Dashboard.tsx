import { useEffect, useState } from 'react'
import { CalendarCheck, PawPrint, TriangleAlert, UserPlus, Wallet } from 'lucide-react'
import client from '../../api/client'
import { yuan } from '../../lib/http'
import { formatStoreTime, storeDate } from '../../lib/storeTime'
import { Avatar, CardHeader, EmptyState, KpiCard } from '../../components/ui'

interface DashboardSummary {
  revenue_today: number
  appointment_count: number
  pets_in_store: number
  new_members_count: number
  revenue_trend: { date: string; amount: number }[]
  today_appointments: {
    id: number; pet_name?: string; customer_name?: string; service_name: string
    status: string; scheduled_start: string; station_name?: string
  }[]
  popular_services: { service_name: string; count: number }[]
  inventory_alerts: { product_id: number; product_name: string; quantity: number; safety_stock: number; unit: string }[]
  member_composition: { tier_name: string; count: number }[]
}

const emptySummary: DashboardSummary = {
  revenue_today: 0, appointment_count: 0, pets_in_store: 0, new_members_count: 0,
  revenue_trend: [], today_appointments: [], popular_services: [], inventory_alerts: [], member_composition: [],
}

function statusLabel(s: string) {
  const m: Record<string, string> = { pending: '待到店', arrived: '已到店', in_progress: '进行中', completed: '已完成', cancelled: '已取消', no_show: '未到' }
  return m[s] || s
}

const tierColors = ['var(--color-ink-faint)', 'var(--color-sky)', 'var(--color-honey)', 'var(--color-coral)', 'var(--color-pine)']

export default function Dashboard() {
  const [summary, setSummary] = useState<DashboardSummary>(emptySummary)

  useEffect(() => {
    client
      .get('/dashboard/summary')
      .then(({ data }) => setSummary(data.data))
      .catch(() => { /* keep the empty summary */ })
  }, [])

  // The API lists only days with revenue: show all 14 store days, empty ones as zero.
  const byDate = new Map(summary.revenue_trend.map((p) => [p.date.slice(0, 10), p.amount]))
  const trend = Array.from({ length: 14 }, (_, i) => {
    const date = storeDate({ days: i - 13 })
    return { date, amount: byDate.get(date) || 0 }
  })
  const maxRevenue = Math.max(...trend.map((p) => p.amount), 1)
  const trendTotal = trend.reduce((sum, p) => sum + p.amount, 0)
  const members = summary.member_composition.reduce((sum, t) => sum + t.count, 0)
  const maxService = Math.max(...summary.popular_services.map((s) => s.count), 1)

  return (
    <div className="space-y-5">
      {/* KPI Row */}
      <div className="grid grid-cols-4 gap-5">
        <KpiCard icon={Wallet} tone="coral" label="今日营业额" value={`¥${yuan(summary.revenue_today)}`} foot="已收款结算单合计" />
        <KpiCard icon={CalendarCheck} tone="sky" label="今日预约" value={summary.appointment_count} unit="单" foot="不含已取消" />
        <KpiCard icon={PawPrint} tone="pine" label="在店宠物" value={summary.pets_in_store} unit="只" foot="寄养在住 + 今日到店" />
        <KpiCard icon={UserPlus} tone="honey" label="今日新会员" value={summary.new_members_count} unit="位" foot="今日新注册" />
      </div>

      {/* Mid Section */}
      <div className="grid grid-cols-3 gap-5">
        <div className="kpi-card col-span-2">
          <CardHeader
            title="近14天营收趋势"
            sub="Revenue · last 14 days"
            right={<span className="num text-sm muted">合计 ¥{yuan(trendTotal)}</span>}
          />
          <div className="flex items-end gap-1.5 h-40 border-b border-[var(--color-line)]">
            {trend.map((p, i) => (
              <div key={i} className="group relative flex-1 h-full flex items-end">
                <div
                  className="w-full rounded-t-md transition-colors bg-[var(--color-coral)]/75 group-hover:bg-[var(--color-coral)]"
                  style={{ height: p.amount ? Math.max(4, (p.amount / maxRevenue) * 100) + '%' : '3px' }}
                  title={p.date + ': ¥' + yuan(p.amount)}
                />
              </div>
            ))}
          </div>
          <div className="mt-2 flex gap-1.5">
            {trend.map((p, i) => (
              <span key={i} className="num flex-1 text-center text-[10px] text-[var(--color-ink-faint)]">
                {p.date.slice(5).replace('-', '/')}
              </span>
            ))}
          </div>
        </div>
        <div className="kpi-card">
          <CardHeader title="会员构成" sub={`Members · ${members} 位`} />
          <div className="space-y-3.5">
            {summary.member_composition.map((t, i) => (
              <div key={t.tier_name}>
                <div className="flex justify-between text-sm">
                  <span>{t.tier_name}</span>
                  <span className="num font-semibold">{t.count}</span>
                </div>
                <div className="mt-1.5 h-1.5 overflow-hidden rounded-full bg-[var(--color-line)]">
                  <div
                    className="h-full rounded-full"
                    style={{ width: `${members ? (t.count / members) * 100 : 0}%`, background: tierColors[i % tierColors.length] }}
                  />
                </div>
              </div>
            ))}
          </div>
        </div>
      </div>

      {/* Bottom Section */}
      <div className="grid grid-cols-3 gap-5">
        <div className="kpi-card col-span-2">
          <CardHeader title="今日预约" sub={`Today · ${summary.today_appointments.length} 单`} />
          {summary.today_appointments.length === 0 && <EmptyState>今天还没有预约</EmptyState>}
          {summary.today_appointments.map((a) => (
            <div key={a.id} className="row text-sm">
              <div className="flex items-center gap-4 min-w-0">
                <span className="num w-12 text-[var(--color-ink-soft)]">{formatStoreTime(a.scheduled_start).split(' ')[1]}</span>
                <Avatar name={a.pet_name || a.customer_name || '客'} id={a.id} />
                <div className="min-w-0">
                  <p className="font-semibold truncate">
                    {a.pet_name || '—'}
                    {a.customer_name && <span className="ml-2 text-xs font-normal muted">{a.customer_name}</span>}
                  </p>
                  <p className="text-xs muted truncate">{[a.service_name, a.station_name].filter(Boolean).join(' · ')}</p>
                </div>
              </div>
              <span className={`status-badge status-${a.status}`}>{statusLabel(a.status)}</span>
            </div>
          ))}
        </div>
        <div className="space-y-5">
          <div className="kpi-card">
            <CardHeader
              title={
                <span className="flex items-center gap-2">
                  库存预警
                  {summary.inventory_alerts.length > 0 && (
                    <span className="status-badge status-alert">{summary.inventory_alerts.length}</span>
                  )}
                </span>
              }
              sub="Low stock"
            />
            {summary.inventory_alerts.length === 0 && <EmptyState>库存充足</EmptyState>}
            {summary.inventory_alerts.map((item) => (
              <div key={item.product_id} className="row text-sm">
                <span className="flex items-center gap-2 min-w-0">
                  <TriangleAlert size={15} className="shrink-0 text-[var(--color-berry)]" />
                  <span className="truncate">{item.product_name}</span>
                </span>
                <span className="num text-[var(--color-berry)]">{`${item.quantity}/${item.safety_stock}${item.unit}`}</span>
              </div>
            ))}
          </div>
          <div className="kpi-card">
            <CardHeader title="本月热门服务" sub="Popular services" />
            {summary.popular_services.length === 0 && <EmptyState>本月还没有服务预约</EmptyState>}
            <div className="space-y-3">
              {summary.popular_services.map((s) => (
                <div key={s.service_name}>
                  <div className="flex justify-between text-sm">
                    <span className="truncate">{s.service_name}</span>
                    <span className="num font-semibold">{s.count}</span>
                  </div>
                  <div className="mt-1.5 h-1.5 overflow-hidden rounded-full bg-[var(--color-line)]">
                    <div className="h-full rounded-full bg-[var(--color-pine)]" style={{ width: `${(s.count / maxService) * 100}%` }} />
                  </div>
                </div>
              ))}
            </div>
          </div>
        </div>
      </div>
    </div>
  )
}
