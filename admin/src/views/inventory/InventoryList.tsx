import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { ClipboardPen, PackageMinus, PackagePlus, RefreshCw, TriangleAlert, type LucideIcon } from 'lucide-react'
import client from '../../api/client'
import { CardHeader, EmptyState, Notice } from '../../components/ui'
import { ProductSelect } from '../../components/pickers'
import { errorMessage, idem, numberInput } from '../../lib/http'

interface InventoryAlert {
  product_id: number
  product_name: string
  quantity: number
  safety_stock: number
}

type NumField = number | ''

function FormTitle({ icon: Icon, tone, children }: { icon: LucideIcon; tone: 'coral' | 'pine' | 'honey'; children: string }) {
  return (
    <span className="flex items-center gap-2.5">
      <span className={`icon-tile tone-${tone} h-8 w-8`}><Icon size={16} /></span>
      {children}
    </span>
  )
}

export default function InventoryList() {
  const [alerts, setAlerts] = useState<InventoryAlert[]>([])
  const [loading, setLoading] = useState(false)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [sale, setSale] = useState({ product_id: 0 as NumField, quantity: 1 as NumField })
  const [purchase, setPurchase] = useState({ product_id: 0 as NumField, quantity: 1 as NumField })
  // Bumped after each stock change so the product lists show the new stock.
  const [version, setVersion] = useState(0)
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
      setVersion((v) => v + 1)
      await load()
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setSaving(false)
    }
  }

  async function saleOut(e: FormEvent) {
    e.preventDefault()
    if (!sale.product_id) {
      setError('请选择商品')
      return
    }
    await runAction(() => client.post('/inventory/sale-out', sale, idem('inventory-sale-out')).then(() => undefined))
  }

  async function purchaseIn(e: FormEvent) {
    e.preventDefault()
    if (!purchase.product_id) {
      setError('请选择商品')
      return
    }
    await runAction(() => client.post('/inventory/purchase-in', purchase, idem('inventory-purchase-in')).then(() => undefined))
  }

  async function adjustStock(e: FormEvent) {
    e.preventDefault()
    if (!adjust.product_id) {
      setError('请选择商品')
      return
    }
    if (!adjust.remark.trim()) {
      setError('库存调整必须填写原因')
      return
    }
    const body = { ...adjust, remark: adjust.remark.trim() }
    await runAction(() => client.post('/inventory/adjust', body, idem('inventory-adjust')).then(() => undefined))
  }

  return (
    <div className="space-y-5">
      <div className="toolbar">
        <span className="text-[13px] muted">库存数量低于安全库存时会出现在预警中</span>
        <button onClick={load} className="btn btn-soft">
          <RefreshCw size={15} />
          刷新
        </button>
      </div>

      {error && <Notice kind="error">{error}</Notice>}

      <div className="kpi-card">
        <CardHeader
          title={
            <span className="flex items-center gap-2">
              库存预警
              {alerts.length > 0 && <span className="status-badge status-alert">{alerts.length}</span>}
            </span>
          }
          sub="Low stock · 当前库存 / 安全库存"
        />
        {loading ? (
          <div className="loading">加载中...</div>
        ) : (
          alerts.length === 0 && <EmptyState>库存充足</EmptyState>
        )}
        <div className="grid grid-cols-2 gap-x-8">
          {alerts.map((item) => (
            <div key={item.product_id} className="row text-sm">
              <span className="flex min-w-0 items-center gap-2">
                <TriangleAlert size={15} className="shrink-0 text-[var(--color-berry)]" />
                <span className="truncate">{item.product_name || `商品 #${item.product_id}`}</span>
              </span>
              <span className="flex items-center gap-3">
                <span className="h-1.5 w-24 overflow-hidden rounded-full bg-[var(--color-line)]">
                  <span
                    className="block h-full rounded-full bg-[var(--color-berry)]"
                    style={{ width: `${item.safety_stock ? Math.min(100, (item.quantity / item.safety_stock) * 100) : 0}%` }}
                  />
                </span>
                <span className="status-badge status-alert num">{`${item.quantity}/${item.safety_stock}`}</span>
              </span>
            </div>
          ))}
        </div>
      </div>

      <div className="grid grid-cols-3 gap-5">
        <form className="kpi-card space-y-3" onSubmit={saleOut}>
          <CardHeader title={<FormTitle icon={PackageMinus} tone="coral">销售出库</FormTitle>} sub="Sale out" />
          <label className="label">
            商品
            <ProductSelect value={Number(sale.product_id) || 0} reloadKey={version} onChange={(p) => setSale((v) => ({ ...v, product_id: p ? p.product_id : 0 }))} />
          </label>
          <label className="label">
            数量
            <input value={sale.quantity} onChange={(e) => setSale((v) => ({ ...v, quantity: numberInput(e.target.value) }))} className="field" type="number" min="1" required />
          </label>
          <button disabled={saving} className="btn btn-primary btn-block">出库</button>
        </form>

        <form className="kpi-card space-y-3" onSubmit={purchaseIn}>
          <CardHeader title={<FormTitle icon={PackagePlus} tone="pine">采购入库</FormTitle>} sub="Purchase in" />
          <label className="label">
            商品
            <ProductSelect value={Number(purchase.product_id) || 0} reloadKey={version} onChange={(p) => setPurchase((v) => ({ ...v, product_id: p ? p.product_id : 0 }))} />
          </label>
          <label className="label">
            数量
            <input value={purchase.quantity} onChange={(e) => setPurchase((v) => ({ ...v, quantity: numberInput(e.target.value) }))} className="field" type="number" min="1" required />
          </label>
          <button disabled={saving} className="btn btn-pine btn-block">入库</button>
        </form>

        <form className="kpi-card space-y-3" onSubmit={adjustStock}>
          <CardHeader title={<FormTitle icon={ClipboardPen} tone="honey">库存调整</FormTitle>} sub="Stock take · 需填写原因" />
          <label className="label">
            商品
            <ProductSelect value={Number(adjust.product_id) || 0} reloadKey={version} onChange={(p) => setAdjust((v) => ({ ...v, product_id: p ? p.product_id : 0 }))} />
          </label>
          <label className="label">
            调整数
            <input value={adjust.delta} onChange={(e) => setAdjust((v) => ({ ...v, delta: numberInput(e.target.value) }))} className="field" type="number" required />
          </label>
          <label className="label">
            原因
            <input value={adjust.remark} onChange={(e) => setAdjust((v) => ({ ...v, remark: e.target.value }))} className="field" required />
          </label>
          <button disabled={saving} className="btn btn-soft btn-block">调整</button>
        </form>
      </div>
    </div>
  )
}
