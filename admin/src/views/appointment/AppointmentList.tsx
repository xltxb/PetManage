import { useCallback, useEffect, useState } from 'react'
import client from '../../api/client'
import NewAppointmentDialog from './NewAppointmentDialog'

interface Appointment {
  id: number; status: string; total_amount: number
  scheduled_start: string; scheduled_end: string
  pet?: { name: string }; customer?: { name: string }; contact_name?: string
  items?: { service_name: string }[]
}

const pageSize = 20

const filters = [
  { label: '全部', value: '' }, { label: '待到店', value: 'pending' },
  { label: '已到店', value: 'arrived' }, { label: '进行中', value: 'in_progress' },
  { label: '已完成', value: 'completed' }, { label: '已取消', value: 'cancelled' },
]

const statusMap: Record<string, string> = {
  pending: '待到店', arrived: '已到店', in_progress: '进行中',
  completed: '已完成', cancelled: '已取消', no_show: '未到',
}

function formatTime(iso: string) {
  return new Date(iso).toLocaleString('zh-CN', { month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit' })
}

export default function AppointmentList() {
  const [appointments, setAppointments] = useState<Appointment[]>([])
  const [page, setPage] = useState(1)
  const [total, setTotal] = useState(0)
  const [currentFilter, setCurrentFilter] = useState('')
  const [showCreate, setShowCreate] = useState(false)
  const [notice, setNotice] = useState('')

  const loadAppointments = useCallback(async () => {
    const { data } = await client.get('/appointments', {
      params: { page, page_size: pageSize, status: currentFilter || undefined },
    })
    setAppointments(data.data?.list || [])
    setTotal(data.data?.total || 0)
  }, [page, currentFilter])

  // Reload whenever the page or the status filter changes.
  useEffect(() => {
    loadAppointments()
  }, [loadAppointments])

  function selectFilter(value: string) {
    setCurrentFilter(value)
    setPage(1)
  }

  async function doTransition(id: number, action: string) {
    await client.post(`/appointments/${id}/transitions`, { action })
    loadAppointments()
  }

  async function doCancel(id: number) {
    if (!confirm('确定取消该预约？')) return
    await client.post(`/appointments/${id}/cancel`, { reason: '操作员取消' })
    loadAppointments()
  }

  const closeCreate = useCallback(() => setShowCreate(false), [])

  function changePage(delta: number) {
    setPage((p) => Math.max(1, p + delta))
  }

  return (
    <div className="space-y-4">
      {/* Header */}
      <div className="flex justify-between items-center">
        <h3 className="text-lg font-semibold" style={{ color: 'var(--color-ink)' }}>预约管理</h3>
        <button
          onClick={() => setShowCreate(true)}
          className="px-4 py-2 rounded-lg text-white text-sm font-medium"
          style={{ background: 'var(--color-coral)' }}
        >
          + 新建预约
        </button>
      </div>

      {notice && <p className="text-sm" style={{ color: 'var(--color-pine)' }}>{notice}</p>}

      {/* Filters */}
      <div className="flex gap-2">
        {filters.map((f) => (
          <button
            key={f.value}
            onClick={() => selectFilter(f.value)}
            className="px-3 py-1 rounded-full text-xs font-medium transition-colors"
            style={
              currentFilter === f.value
                ? { background: 'var(--color-ink)', color: 'white' }
                : { background: 'var(--color-surface)', color: 'var(--color-ink)' }
            }
          >
            {f.label}
          </button>
        ))}
      </div>

      {/* Appointment List */}
      <div className="kpi-card">
        {appointments.length === 0 && <div className="text-center py-8 text-sm" style={{ opacity: 0.5 }}>暂无预约</div>}
        {appointments.map((a) => (
          <div key={a.id} className="flex items-center justify-between py-3 border-b border-black/5 last:border-0 text-sm">
            <div className="flex items-center gap-4">
              <span className={`status-badge text-xs status-${a.status}`}>{statusMap[a.status] || a.status}</span>
              <div>
                <p className="font-medium">
                  {a.pet?.name || a.customer?.name || a.contact_name || '散客'}
                  {a.pet && a.customer && (
                    <span className="ml-2 text-xs font-normal" style={{ opacity: 0.55 }}>{a.customer.name}</span>
                  )}
                </p>
                <p className="text-xs" style={{ opacity: 0.5 }}>
                  {`${formatTime(a.scheduled_start)} · ${a.items?.[0]?.service_name || '—'}`}
                </p>
              </div>
            </div>
            <div className="flex items-center gap-2">
              <span className="text-xs font-mono" style={{ color: 'var(--color-ink)' }}>{`¥${(a.total_amount / 100).toFixed(2)}`}</span>
              {a.status === 'pending' && (
                <button onClick={() => doTransition(a.id, 'arrive')} className="px-2 py-1 rounded text-xs text-white" style={{ background: 'var(--color-pine)' }}>
                  到店
                </button>
              )}
              {a.status === 'arrived' && (
                <button onClick={() => doTransition(a.id, 'start')} className="px-2 py-1 rounded text-xs text-white" style={{ background: 'var(--color-coral)' }}>
                  开始
                </button>
              )}
              {a.status === 'in_progress' && (
                <button onClick={() => doTransition(a.id, 'complete')} className="px-2 py-1 rounded text-xs text-white" style={{ background: 'var(--color-pine)' }}>
                  完成
                </button>
              )}
              {a.status === 'pending' && (
                <button
                  onClick={() => doCancel(a.id)}
                  className="px-2 py-1 rounded text-xs"
                  style={{ border: '1px solid var(--color-berry)', color: 'var(--color-berry)' }}
                >
                  取消
                </button>
              )}
            </div>
          </div>
        ))}
      </div>

      {showCreate && (
        <NewAppointmentDialog
          onClose={closeCreate}
          onCreated={() => {
            setShowCreate(false)
            setNotice('预约已创建')
            loadAppointments()
          }}
        />
      )}

      {/* Pagination */}
      {total > pageSize && (
        <div className="flex justify-center gap-2">
          <button onClick={() => changePage(-1)} disabled={page <= 1} className="px-3 py-1 rounded text-sm" style={{ background: 'var(--color-surface)' }}>
            上一页
          </button>
          <span className="text-sm py-1">{`${page} / ${Math.ceil(total / pageSize)}`}</span>
          <button onClick={() => changePage(1)} disabled={page * pageSize >= total} className="px-3 py-1 rounded text-sm" style={{ background: 'var(--color-surface)' }}>
            下一页
          </button>
        </div>
      )}
    </div>
  )
}
