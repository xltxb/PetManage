import { useEffect, useState } from 'react'
import client from '../../api/client'

interface DashboardSummary {
  revenue_today: number
  appointment_count: number
  pets_in_store: number
  new_members_count: number
  revenue_trend: { date: string; amount: number }[]
  today_appointments: { id: number; pet_name?: string; service_name: string; status: string }[]
  popular_services: unknown[]
  inventory_alerts: { product_id: number; product_name: string; quantity: number; safety_stock: number; unit: string }[]
  member_composition: { tier_name: string; count: number }[]
}

const emptySummary: DashboardSummary = {
  revenue_today: 0, appointment_count: 0, pets_in_store: 0, new_members_count: 0,
  revenue_trend: [], today_appointments: [], popular_services: [], inventory_alerts: [], member_composition: [],
}

function fmtYuan(cents: number) {
  return (cents / 100).toFixed(2)
}

function statusLabel(s: string) {
  const m: Record<string, string> = { pending: '待到店', arrived: '已到店', in_progress: '进行中', completed: '已完成', cancelled: '已取消', no_show: '未到' }
  return m[s] || s
}

const ink = { color: 'var(--color-ink)' }

export default function Dashboard() {
  const [summary, setSummary] = useState<DashboardSummary>(emptySummary)

  useEffect(() => {
    client
      .get('/dashboard/summary')
      .then(({ data }) => setSummary(data.data))
      .catch(() => { /* keep the empty summary */ })
  }, [])

  const maxRevenue = Math.max(...summary.revenue_trend.map((p) => p.amount), 1)

  return (
    <div>
      {/* KPI Row */}
      <div className="grid grid-cols-4 gap-4 mb-6">
        <div className="kpi-card">
          <p className="text-sm" style={{ color: 'var(--color-sky)' }}>今日营业额</p>
          <p className="text-2xl font-bold mt-1" style={ink}>{`¥${fmtYuan(summary.revenue_today)}`}</p>
        </div>
        <div className="kpi-card">
          <p className="text-sm" style={{ color: 'var(--color-coral)' }}>今日预约</p>
          <p className="text-2xl font-bold mt-1" style={ink}>{summary.appointment_count}</p>
        </div>
        <div className="kpi-card">
          <p className="text-sm" style={{ color: 'var(--color-pine)' }}>在店宠物</p>
          <p className="text-2xl font-bold mt-1" style={ink}>{summary.pets_in_store}</p>
        </div>
        <div className="kpi-card">
          <p className="text-sm" style={{ color: 'var(--color-honey)' }}>今日新会员</p>
          <p className="text-2xl font-bold mt-1" style={ink}>{summary.new_members_count}</p>
        </div>
      </div>

      {/* Mid Section */}
      <div className="grid grid-cols-3 gap-4 mb-6">
        <div className="kpi-card col-span-2">
          <h3 className="text-sm font-semibold mb-3" style={ink}>近14天营收趋势</h3>
          <div className="flex items-end gap-1 h-32">
            {summary.revenue_trend.map((p, i) => (
              <div
                key={i}
                className="flex-1 rounded-t-sm transition-all"
                style={{
                  background: 'var(--color-coral)',
                  opacity: 0.8,
                  height: p.amount ? Math.max(4, (p.amount / maxRevenue) * 100) + '%' : '4px',
                }}
                title={p.date + ': ¥' + fmtYuan(p.amount)}
              />
            ))}
          </div>
          <p className="text-xs text-center mt-2" style={{ color: 'var(--color-ink)', opacity: 0.5 }}>每日营收</p>
        </div>
        <div className="kpi-card">
          <h3 className="text-sm font-semibold mb-3" style={ink}>会员构成</h3>
          {summary.member_composition.map((t) => (
            <div key={t.tier_name} className="flex justify-between text-sm py-1">
              <span>{t.tier_name}</span>
              <span className="font-semibold">{t.count}</span>
            </div>
          ))}
        </div>
      </div>

      {/* Bottom Section */}
      <div className="grid grid-cols-2 gap-4">
        <div className="kpi-card">
          <h3 className="text-sm font-semibold mb-3" style={ink}>今日预约</h3>
          {summary.today_appointments.length === 0 && (
            <div className="text-sm text-center py-4" style={{ opacity: 0.5 }}>暂无预约</div>
          )}
          {summary.today_appointments.map((a) => (
            <div key={a.id} className="flex items-center justify-between py-2 border-b border-black/5 last:border-0 text-sm">
              <span className="font-medium">{a.pet_name || '—'}</span>
              <span>{a.service_name}</span>
              <span className={`status-badge status-${a.status}`}>{statusLabel(a.status)}</span>
            </div>
          ))}
        </div>
        <div className="kpi-card">
          <h3 className="text-sm font-semibold mb-3" style={ink}>
            库存预警{' '}
            {summary.inventory_alerts.length > 0 && (
              <span className="status-badge status-alert ml-2">{summary.inventory_alerts.length}</span>
            )}
          </h3>
          {summary.inventory_alerts.length === 0 && (
            <div className="text-sm text-center py-4" style={{ color: 'var(--color-pine)' }}>✅ 库存充足</div>
          )}
          {summary.inventory_alerts.map((item) => (
            <div key={item.product_id} className="flex items-center justify-between py-2 border-b border-black/5 last:border-0 text-sm">
              <span>{item.product_name}</span>
              <span style={{ color: 'var(--color-berry)' }}>{`${item.quantity}/${item.safety_stock}${item.unit}`}</span>
            </div>
          ))}
        </div>
      </div>
    </div>
  )
}
