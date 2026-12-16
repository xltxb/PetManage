import { useCallback, useEffect, useState, type FormEvent } from 'react'
import client from '../../api/client'
import { errorMessage, idem, numberInput } from '../../lib/http'
import s from './InventoryList.module.css'

interface InventoryAlert {
  product_id: number
  product_name: string
  quantity: number
  safety_stock: number
}

type NumField = number | ''

export default function InventoryList() {
  const [alerts, setAlerts] = useState<InventoryAlert[]>([])
  const [loading, setLoading] = useState(false)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [sale, setSale] = useState({ product_id: 0 as NumField, quantity: 1 as NumField })
  const [purchase, setPurchase] = useState({ product_id: 0 as NumField, quantity: 1 as NumField })
  const [adjust, setAdjust] = useState({ product_id: 0 as NumField, delta: 0 as NumField, remark: '' })

  const load = useCallback(async () => {
    setLoading(true)
    setError('')
    try {
      const { data } = await client.get('/inventory/alerts')
      setAlerts(data.data || [])
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    load()
  }, [load])

  async function runAction(action: () => Promise<void>) {
    setSaving(true)
    setError('')
    try {
      await action()
      await load()
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setSaving(false)
    }
  }

  async function saleOut(e: FormEvent) {
    e.preventDefault()
    await runAction(() => client.post('/inventory/sale-out', sale, idem('inventory-sale-out')).then(() => undefined))
  }

  async function purchaseIn(e: FormEvent) {
    e.preventDefault()
    await runAction(() => client.post('/inventory/purchase-in', purchase, idem('inventory-purchase-in')).then(() => undefined))
  }

  async function adjustStock(e: FormEvent) {
    e.preventDefault()
    if (!adjust.remark.trim()) {
      setError('库存调整必须填写原因')
      return
    }
    const body = { ...adjust, remark: adjust.remark.trim() }
    await runAction(() => client.post('/inventory/adjust', body, idem('inventory-adjust')).then(() => undefined))
  }

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <h3 className="text-lg font-semibold" style={{ color: 'var(--color-ink)' }}>商品库存</h3>
        <button onClick={load} className={s.softBtn}>刷新</button>
      </div>

      {error && <p className="text-sm" style={{ color: 'var(--color-berry)' }}>{error}</p>}

      <div className="kpi-card">
        <div className="flex items-center justify-between mb-3">
          <h4 className="text-sm font-semibold">库存预警</h4>
          {alerts.length > 0 && <span className="status-badge status-alert">{alerts.length}</span>}
        </div>
        {loading ? (
          <div className="text-sm" style={{ opacity: 0.55 }}>加载中...</div>
        ) : (
          alerts.length === 0 && <div className="text-sm" style={{ color: 'var(--color-pine)' }}>库存充足</div>
        )}
        {alerts.map((item) => (
          <div key={item.product_id} className="flex items-center justify-between py-2 border-b border-black/5 last:border-0 text-sm">
            <span>{item.product_name || `商品 #${item.product_id}`}</span>
            <span className="status-badge status-alert">{`${item.quantity}/${item.safety_stock}`}</span>
          </div>
        ))}
      </div>

      <div className="grid grid-cols-3 gap-4">
        <form className="kpi-card space-y-3" onSubmit={saleOut}>
          <h4 className="font-semibold">销售出库</h4>
          <label className={s.label}>
            商品ID
            <input value={sale.product_id} onChange={(e) => setSale((v) => ({ ...v, product_id: numberInput(e.target.value) }))} className={s.field} type="number" min="1" required />
          </label>
          <label className={s.label}>
            数量
            <input value={sale.quantity} onChange={(e) => setSale((v) => ({ ...v, quantity: numberInput(e.target.value) }))} className={s.field} type="number" min="1" required />
          </label>
          <button disabled={saving} className={s.primaryBtn}>出库</button>
        </form>

        <form className="kpi-card space-y-3" onSubmit={purchaseIn}>
          <h4 className="font-semibold">采购入库</h4>
          <label className={s.label}>
            商品ID
            <input value={purchase.product_id} onChange={(e) => setPurchase((v) => ({ ...v, product_id: numberInput(e.target.value) }))} className={s.field} type="number" min="1" required />
          </label>
          <label className={s.label}>
            数量
            <input value={purchase.quantity} onChange={(e) => setPurchase((v) => ({ ...v, quantity: numberInput(e.target.value) }))} className={s.field} type="number" min="1" required />
          </label>
          <button disabled={saving} className={s.primaryBtn}>入库</button>
        </form>

        <form className="kpi-card space-y-3" onSubmit={adjustStock}>
          <h4 className="font-semibold">库存调整</h4>
          <label className={s.label}>
            商品ID
            <input value={adjust.product_id} onChange={(e) => setAdjust((v) => ({ ...v, product_id: numberInput(e.target.value) }))} className={s.field} type="number" min="1" required />
          </label>
          <label className={s.label}>
            调整数
            <input value={adjust.delta} onChange={(e) => setAdjust((v) => ({ ...v, delta: numberInput(e.target.value) }))} className={s.field} type="number" required />
          </label>
          <label className={s.label}>
            原因
            <input value={adjust.remark} onChange={(e) => setAdjust((v) => ({ ...v, remark: e.target.value }))} className={s.field} required />
          </label>
          <button disabled={saving} className={s.primaryBtn}>调整</button>
        </form>
      </div>
    </div>
  )
}
