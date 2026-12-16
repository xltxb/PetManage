import { useCallback, useEffect, useState, type FormEvent } from 'react'
import client from '../../api/client'
import { dateInput, errorMessage, yuan } from '../../lib/http'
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

function defaultRange() {
  const now = new Date()
  const oneYearAgo = new Date()
  oneYearAgo.setFullYear(now.getFullYear() - 1)
  return { start: dateInput(oneYearAgo), end: dateInput(now) }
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

  return (
    <div className={`space-y-4 ${s.root}`}>
      <div className="flex items-center justify-between">
        <h3 className="text-lg font-semibold" style={{ color: 'var(--color-ink)' }}>数据分析</h3>
        <form className={s.filters} onSubmit={submit}>
          <label className={s.label}>开始<input value={start} onChange={(e) => setStart(e.target.value)} className={`${s.field} ${s.dateField}`} type="date" /></label>
          <label className={s.label}>结束<input value={end} onChange={(e) => setEnd(e.target.value)} className={`${s.field} ${s.dateField}`} type="date" /></label>
          <button className={s.softBtn} disabled={loading}>刷新</button>
        </form>
      </div>

      {error && <p className="text-sm" style={{ color: 'var(--color-berry)' }}>{error}</p>}

      <div className={`grid grid-cols-4 gap-4 ${s.grid}`}>
        <div className={`kpi-card ${s.metricCard}`}>
          <span>周期收入</span>
          <strong>{`¥${yuan(totalRevenue)}`}</strong>
        </div>
        <div className={`kpi-card ${s.metricCard}`}>
          <span>服务分类</span>
          <strong>{report.service_breakdown.length}</strong>
        </div>
        <div className={`kpi-card ${s.metricCard}`}>
          <span>高峰时段</span>
          <strong>{peakHourLabel}</strong>
        </div>
        <div className={`kpi-card ${s.metricCard}`}>
          <span>会员分组</span>
          <strong>{report.retention_funnel.length}</strong>
        </div>
      </div>

      <div className={`grid grid-cols-[1.2fr_.8fr] gap-4 ${s.grid}`}>
        <section className="kpi-card">
          <div className="flex items-center justify-between mb-3">
            <h4 className="text-sm font-semibold">收入趋势</h4>
            <span className="text-xs" style={{ opacity: 0.55 }}>{`${start} 至 ${end}`}</span>
          </div>
          {loading ? (
            <div className={s.muted}>加载中...</div>
          ) : (
            report.revenue_trend.length === 0 && <div className={s.muted}>暂无收入数据</div>
          )}
          {report.revenue_trend.map((point) => (
            <div key={point.month} className={s.barRow}>
              <span>{point.month}</span>
              <div className={s.barTrack}><i style={{ width: barWidth(point.amount, maxRevenue) }} /></div>
              <strong>{`¥${yuan(point.amount)}`}</strong>
            </div>
          ))}
        </section>

        <section className="kpi-card">
          <h4 className="text-sm font-semibold mb-3">服务收入占比</h4>
          {report.service_breakdown.length === 0 && <div className={s.muted}>暂无分类数据</div>}
          {report.service_breakdown.map((item) => (
            <div key={item.category_name} className={s.shareRow}>
              <div className="flex items-center justify-between">
                <span>{item.category_name}</span>
                <strong>{`${item.percentage.toFixed(1)}%`}</strong>
              </div>
              <div className={`${s.barTrack} ${s.thin}`}>
                <i style={{ width: `${item.percentage}%`, background: item.color || 'var(--color-coral)' }} />
              </div>
              <small>{`¥${yuan(item.amount)}`}</small>
            </div>
          ))}
        </section>
      </div>

      <div className={`grid grid-cols-2 gap-4 ${s.grid}`}>
        <section className="kpi-card">
          <h4 className="text-sm font-semibold mb-3">结算高峰</h4>
          {report.peak_hours.length === 0 && <div className={s.muted}>暂无高峰数据</div>}
          {report.peak_hours.map((item) => (
            <div key={item.hour} className={`${s.barRow} ${s.compact}`}>
              <span>{`${String(item.hour).padStart(2, '0')}:00`}</span>
              <div className={s.barTrack}><i style={{ width: barWidth(item.count, maxPeakCount) }} /></div>
              <strong>{item.count}</strong>
            </div>
          ))}
        </section>

        <section className="kpi-card">
          <h4 className="text-sm font-semibold mb-3">客户留存分组</h4>
          {report.retention_funnel.length === 0 && <div className={s.muted}>暂无留存数据</div>}
          {report.retention_funnel.map((item) => (
            <div key={item.bucket} className={`${s.barRow} ${s.compact}`}>
              <span>{item.bucket}</span>
              <div className={s.barTrack}><i style={{ width: barWidth(item.count, maxRetentionCount) }} /></div>
              <strong>{item.count}</strong>
            </div>
          ))}
        </section>
      </div>
    </div>
  )
}
