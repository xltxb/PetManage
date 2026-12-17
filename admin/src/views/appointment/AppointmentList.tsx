import { useCallback, useEffect, useState } from 'react'
import { Plus } from 'lucide-react'
import client from '../../api/client'
import { Avatar, CardHeader, EmptyState, Notice } from '../../components/ui'
import NewAppointmentDialog from './NewAppointmentDialog'
import { formatStoreTime } from '../../lib/storeTime'

interface Appointment {
  id: number; status: string; total_amount: number
  scheduled_start: string; scheduled_end: string
  pet?: { id: number; name: string }; customer?: { id: number; name: string }; contact_name?: string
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
    <div className="space-y-5">
      <div className="toolbar">
        <div className="flex flex-wrap gap-2" role="group" aria-label="按状态筛选">
          {filters.map((f) => (
            <button key={f.value} onClick={() => selectFilter(f.value)} className="chip" aria-pressed={currentFilter === f.value}>
              {f.label}
            </button>
          ))}
        </div>
        <button onClick={() => setShowCreate(true)} className="btn btn-primary">
          <Plus size={16} strokeWidth={2.5} />
          新建预约
        </button>
      </div>

      {notice && <Notice kind="success">{notice}</Notice>}

      <div className="kpi-card">
        <CardHeader title="预约列表" sub={`Appointments · 共 ${total} 单`} />
        {appointments.length === 0 && <EmptyState>暂无预约</EmptyState>}
        {appointments.map((a) => {
          const name = a.pet?.name || a.customer?.name || a.contact_name || '散客'
          const [day, time] = formatStoreTime(a.scheduled_start).split(' ')
          return (
            <div key={a.id} className="row row-hover text-sm">
              <div className="flex items-center gap-4 min-w-0">
                <div className="w-14 shrink-0 text-right leading-tight">
                  <div className="num font-semibold">{time}</div>
                  <div className="num text-xs text-[var(--color-ink-faint)]">{day}</div>
                </div>
                <Avatar name={name} id={a.pet ? a.pet.id : a.id} />
                <div className="min-w-0">
                  <p className="font-semibold truncate">
                    {name}
                    {a.pet && a.customer && <span className="ml-2 text-xs font-normal muted">{a.customer.name}</span>}
                  </p>
                  <p className="text-xs muted truncate">{a.items?.[0]?.service_name || '—'}</p>
                </div>
              </div>
              <div className="flex items-center gap-3 shrink-0">
                <span className={`status-badge status-${a.status}`}>{statusMap[a.status] || a.status}</span>
                <span className="num w-20 text-right">{`¥${(a.total_amount / 100).toFixed(2)}`}</span>
                <div className="flex w-[118px] justify-end gap-2">
                  {a.status === 'pending' && (
                    <button onClick={() => doTransition(a.id, 'arrive')} className="btn btn-sm btn-pine">到店</button>
                  )}
                  {a.status === 'arrived' && (
                    <button onClick={() => doTransition(a.id, 'start')} className="btn btn-sm btn-coral">开始</button>
                  )}
                  {a.status === 'in_progress' && (
                    <button onClick={() => doTransition(a.id, 'complete')} className="btn btn-sm btn-pine">完成</button>
                  )}
                  {a.status === 'pending' && (
                    <button onClick={() => doCancel(a.id)} className="btn btn-sm btn-outline-berry">取消</button>
                  )}
                </div>
              </div>
            </div>
          )
        })}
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
        <div className="flex items-center justify-center gap-3">
          <button onClick={() => changePage(-1)} disabled={page <= 1} className="btn btn-soft btn-sm">上一页</button>
          <span className="num text-sm muted">{`${page} / ${Math.ceil(total / pageSize)}`}</span>
          <button onClick={() => changePage(1)} disabled={page * pageSize >= total} className="btn btn-soft btn-sm">下一页</button>
        </div>
      )}
    </div>
  )
}
