// Pickers that let staff choose a member, pet, room or product by name
// instead of typing its ID.
import { useEffect, useRef, useState } from 'react'
import { Search } from 'lucide-react'
import client from '../api/client'
import { yuan } from '../lib/http'
import { Avatar } from './ui'

export interface Customer { id: number; name: string; phone: string }
export interface Pet { id: number; name: string }
export interface Room {
  id: number; code: string; status: string
  room_type_id: number; room_type_code: string; room_type_name: string; price_per_night: number
}
export interface Product {
  product_id: number; name: string; sku: string; unit: string; spec: string
  price: number; quantity: number; safety_stock: number
}

/** Calls the latest callback without making effects depend on it. */
function useLatest<T>(value: T) {
  const ref = useRef(value)
  useEffect(() => {
    ref.current = value
  })
  return ref
}

/**
 * Search members by name or phone and pick one. Shows the chosen member with
 * a "更换" link; `onChange(null)` clears the choice.
 */
export function CustomerPicker({ value, onChange, autoFocus, placeholder = '姓名或手机号' }: {
  value: Customer | null
  onChange: (c: Customer | null) => void
  autoFocus?: boolean
  placeholder?: string
}) {
  const [keyword, setKeyword] = useState('')
  const [results, setResults] = useState<Customer[]>([])
  const [searched, setSearched] = useState(false)
  const [error, setError] = useState('')

  async function search() {
    setError('')
    try {
      const { data } = await client.get('/customers', { params: { keyword: keyword.trim() || undefined, page: 1, page_size: 10 } })
      setResults(data.data?.list || [])
      setSearched(true)
    } catch {
      setError('会员搜索失败')
    }
  }

  if (value) {
    return (
      <div className="picker-chosen">
        <span className="flex items-center gap-2 min-w-0">
          <Avatar name={value.name} id={value.id} />
          <span className="truncate">{`${value.name} · ${value.phone || '无手机号'}`}</span>
        </span>
        <button type="button" className="picker-link" onClick={() => onChange(null)}>更换</button>
      </div>
    )
  }

  return (
    <div className="space-y-2">
      <div className="flex gap-2">
        <span className="relative flex-1">
          <Search size={15} className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-[var(--color-ink-faint)]" />
          <input
            autoFocus={autoFocus}
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') {
                e.preventDefault()
                search()
              }
            }}
            className="field pl-9"
            placeholder={placeholder}
            aria-label="搜索会员"
          />
        </span>
        <button type="button" className="btn btn-soft" onClick={search}>搜索</button>
      </div>
      {error && <div className="text-[13px] text-[var(--color-berry)]">{error}</div>}
      {searched && results.length === 0 && <div className="text-[13px] muted">没有找到会员</div>}
      {results.length > 0 && (
        <div className="picker-results" role="listbox" aria-label="会员">
          {results.map((c) => (
            <button key={c.id} type="button" role="option" aria-selected={false} className="picker-row" onClick={() => onChange(c)}>
              <span>{c.name}</span>
              <span className="num muted">{c.phone || '无手机号'}</span>
            </button>
          ))}
        </div>
      )}
    </div>
  )
}

/**
 * The pets of a member. Selects the first pet whenever the member changes;
 * calls `onChange(0)` when the member has none.
 */
export function PetSelect({ customerId, value, onChange, id }: {
  customerId: number | null
  value: number
  onChange: (petId: number) => void
  id?: string
}) {
  const [pets, setPets] = useState<Pet[] | null>(null)
  const change = useLatest(onChange)

  useEffect(() => {
    if (!customerId) {
      setPets(null)
      return
    }
    let cancelled = false
    setPets(null)
    client
      .get(`/customers/${customerId}/pets`)
      .then(({ data }) => {
        if (cancelled) return
        const list: Pet[] = data.data || []
        setPets(list)
        change.current(list[0]?.id || 0)
      })
      .catch(() => !cancelled && setPets([]))
    return () => {
      cancelled = true
    }
  }, [customerId, change])

  if (!customerId) return <span className="picker-hint">先选择会员</span>
  if (pets === null) return <span className="picker-hint">加载宠物...</span>
  if (pets.length === 0) return <span className="picker-hint">该会员还没有宠物档案</span>
  return (
    <select id={id} value={value} onChange={(e) => onChange(Number(e.target.value))} className="field">
      {pets.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
    </select>
  )
}

/**
 * The store's free rooms, grouped by room type. `reloadKey` refetches the
 * rooms, e.g. after a check-in took one.
 */
export function RoomSelect({ value, onChange, reloadKey, id }: {
  value: number
  onChange: (room: Room | null) => void
  reloadKey?: unknown
  id?: string
}) {
  const [rooms, setRooms] = useState<Room[] | null>(null)

  useEffect(() => {
    let cancelled = false
    client
      .get('/boarding-orders/rooms')
      .then(({ data }) => !cancelled && setRooms(data.data || []))
      .catch(() => !cancelled && setRooms([]))
    return () => {
      cancelled = true
    }
  }, [reloadKey])

  if (rooms === null) return <span className="picker-hint">加载笼位...</span>
  const free = rooms.filter((r) => r.status === 'free')
  if (free.length === 0) return <span className="picker-hint">当前没有空闲笼位</span>

  const types = [...new Map(free.map((r) => [r.room_type_id, r.room_type_name])).entries()]
  return (
    <select
      id={id}
      value={value || ''}
      onChange={(e) => onChange(free.find((r) => r.id === Number(e.target.value)) || null)}
      className="field"
    >
      <option value="">选择空闲笼位</option>
      {types.map(([typeId, typeName]) => (
        <optgroup key={typeId} label={typeName}>
          {free.filter((r) => r.room_type_id === typeId).map((r) => (
            <option key={r.id} value={r.id}>{`${r.code} · ${r.room_type_name} · ¥${yuan(r.price_per_night)}/晚`}</option>
          ))}
        </optgroup>
      ))}
    </select>
  )
}

/**
 * The store's stocked products, with stock on hand. `reloadKey` refetches
 * them, e.g. after a stock change.
 */
// Product name with its spec, unless the name already says it.
export function productName(p: Product) {
  return p.spec && !p.name.includes(p.spec) ? `${p.name} ${p.spec}` : p.name
}

export function ProductSelect({ value, onChange, reloadKey, id }: {
  value: number
  onChange: (product: Product | null) => void
  reloadKey?: unknown
  id?: string
}) {
  const [products, setProducts] = useState<Product[] | null>(null)

  useEffect(() => {
    let cancelled = false
    client
      .get('/inventory/products')
      .then(({ data }) => !cancelled && setProducts(data.data || []))
      .catch(() => !cancelled && setProducts([]))
    return () => {
      cancelled = true
    }
  }, [reloadKey])

  if (products === null) return <span className="picker-hint">加载商品...</span>
  if (products.length === 0) return <span className="picker-hint">门店还没有商品库存</span>
  return (
    <select
      id={id}
      value={value || ''}
      onChange={(e) => onChange(products.find((p) => p.product_id === Number(e.target.value)) || null)}
      className="field"
      aria-label="商品"
    >
      <option value="">选择商品</option>
      {products.map((p) => (
        <option key={p.product_id} value={p.product_id}>
          {`${productName(p)} · 库存 ${p.quantity}${p.unit} · ¥${yuan(p.price)}`}
        </option>
      ))}
    </select>
  )
}
