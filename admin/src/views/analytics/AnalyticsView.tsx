import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { Clock, RefreshCw, Shapes, Users, Wallet } from 'lucide-react'
import client from '../../api/client'
import { CardHeader, EmptyState, KpiCard, Notice } from '../../components/ui'
import { errorMessage, yuan } from '../../lib/http'
import { storeDate } from '../../lib/storeTime'
import s from './AnalyticsView.module.css'

interface RevenueTrendPoint {
  month: string
  amount: number
}

interface ServiceBreakdown {
  category_name: string
  amount: number
  percentage: number
  color?: string
}

interface PeakHourPoint {
  hour: number
  count: number
}

interface RetentionBucket {
  bucket: string
  count: number
}

interface AnalyticsReport {
  revenue_trend: RevenueTrendPoint[]
  service_breakdown: ServiceBreakdown[]
  peak_hours: PeakHourPoint[]
  retention_funnel: RetentionBucket[]
}

function barWidth(value: number, max: number) {
  if (!max) return '0%'
  return `${Math.max(4, Math.round((value / max) * 100))}%`
}

// The last year, ending on the store's today.
function defaultRange() {
  return { start: storeDate({ years: -1 }), end: storeDate() }
}

export default function AnalyticsView() {
  const [range] = useState(defaultRange)
  const [start, setStart] = useState(range.start)
  const [end, setEnd] = useState(range.end)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [report, setReport] = useState<AnalyticsReport>({
    revenue_trend: [],
    service_breakdown: [],
    peak_hours: [],
    retention_funnel: [],
  })

  // Takes the dates as arguments: they are applied when "刷新" is pressed,
  // not on every edit of the date inputs.
  const load = useCallback(async (from: string, to: string) => {
    setLoading(true)
    setError('')
    try {
      const { data } = await client.get('/analytics/report', {
        params: { start: from, end: to },
      })
      const next = data.data || {}
      setReport({
        revenue_trend: next.revenue_trend || [],
        service_breakdown: next.service_breakdown || [],
        peak_hours: next.peak_hours || [],
        retention_funnel: next.retention_funnel || [],
      })
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    load(range.start, range.end)
  }, [load, range])

  const totalRevenue = report.revenue_trend.reduce((sum, item) => sum + item.amount, 0)
  const maxRevenue = Math.max(0, ...report.revenue_trend.map((item) => item.amount))
  const maxPeakCount = Math.max(0, ...report.peak_hours.map((item) => item.count))
  const maxRetentionCount = Math.max(0, ...report.retention_funnel.map((item) => item.count))
  const peak = report.peak_hours.reduce<PeakHourPoint | null>((best, item) => (!best || item.count > best.count ? item : best), null)
  const peakHourLabel = peak ? `${String(peak.hour).padStart(2, '0')}:00` : '-'

  function submit(e: FormEvent) {
    e.preventDefault()
    load(start, end)
  }

  const bar = (value: number, max: number, color = 'var(--color-pine)') => (
    <div className="h-2.5 overflow-hidden rounded-full bg-[var(--color-line)]">
      <div className="h-full rounded-full" style={{ width: barWidth(value, max), background: color }} />
    </div>
  )

  return (
    <div className="space-y-5">
      <div className="toolbar">
        <span className="num text-[13px] muted">{`统计区间 ${start} 至 ${end}`}</span>
        <form className="flex items-end gap-2" onSubmit={submit}>
          <label className="label">开始<input value={start} onChange={(e) => setStart(e.target.value)} className="field w-40 py-1.5" type="date" /></label>
          <label className="label">结束<input value={end} onChange={(e) => setEnd(e.target.value)} className="field w-40 py-1.5" type="date" /></label>
          <button className="btn btn-soft" disabled={loading}>
            <RefreshCw size={15} />
            刷新
          </button>
        </form>
      </div>

      {error && <Notice kind="error">{error}</Notice>}

      <div className={`grid grid-cols-4 gap-5 ${s.grid}`}>
        <KpiCard icon={Wallet} tone="coral" label="周期收入" value={`¥${yuan(totalRevenue)}`} />
        <KpiCard icon={Shapes} tone="pine" label="服务分类" value={report.service_breakdown.length} unit="类" />
        <KpiCard icon={Clock} tone="honey" label="高峰时段" value={peakHourLabel} />
        <KpiCard icon={Users} tone="sky" label="会员分组" value={report.retention_funnel.length} unit="组" />
      </div>

      <div className={`grid grid-cols-[1.2fr_.8fr] items-start gap-5 ${s.grid}`}>
        <section className="kpi-card">
          <CardHeader title="收入趋势" sub="Revenue by month" />
          {loading ? (
            <div className="loading">加载中...</div>
          ) : (
            report.revenue_trend.length === 0 && <EmptyState>暂无收入数据</EmptyState>
          )}
          {report.revenue_trend.map((point) => (
            <div key={point.month} className="grid grid-cols-[72px_1fr_96px] items-center gap-3 py-2 text-[13px]">
              <span className="num muted">{point.month}</span>
              {bar(point.amount, maxRevenue, 'var(--color-coral)')}
              <strong className="num text-right">{`¥${yuan(point.amount)}`}</strong>
            </div>
          ))}
        </section>

        <section className="kpi-card">
          <CardHeader title="服务收入占比" sub="Service mix" />
          {report.service_breakdown.length === 0 && <EmptyState>暂无分类数据</EmptyState>}
          <div className="space-y-4">
            {report.service_breakdown.map((item) => (
              <div key={item.category_name} className="text-[13px]">
                <div className="flex items-center justify-between">
                  <span>{item.category_name}</span>
                  <strong className="num">{`${item.percentage.toFixed(1)}%`}</strong>
                </div>
                <div className="mt-1.5 h-2 overflow-hidden rounded-full bg-[var(--color-line)]">
                  <div className="h-full rounded-full" style={{ width: `${item.percentage}%`, background: item.color || 'var(--color-coral)' }} />
                </div>
                <small className="num mt-1 block text-xs muted">{`¥${yuan(item.amount)}`}</small>
              </div>
            ))}
          </div>
        </section>
      </div>

      <div className={`grid grid-cols-2 items-start gap-5 ${s.grid}`}>
        <section className="kpi-card">
          <CardHeader title="结算高峰" sub="Busy hours" />
          {report.peak_hours.length === 0 && <EmptyState>暂无高峰数据</EmptyState>}
          {report.peak_hours.map((item) => (
            <div key={item.hour} className="grid grid-cols-[56px_1fr_40px] items-center gap-3 py-2 text-[13px]">
              <span className="num muted">{`${String(item.hour).padStart(2, '0')}:00`}</span>
              {bar(item.count, maxPeakCount, 'var(--color-honey)')}
              <strong className="num text-right">{item.count}</strong>
            </div>
          ))}
        </section>

        <section className="kpi-card">
          <CardHeader title="客户留存分组" sub="Retention" />
          {report.retention_funnel.length === 0 && <EmptyState>暂无留存数据</EmptyState>}
          {report.retention_funnel.map((item) => (
            <div key={item.bucket} className="grid grid-cols-[96px_1fr_40px] items-center gap-3 py-2 text-[13px]">
              <span className="muted">{item.bucket}</span>
              {bar(item.count, maxRetentionCount)}
              <strong className="num text-right">{item.count}</strong>
            </div>
          ))}
        </section>
      </div>
    </div>
  )
}
