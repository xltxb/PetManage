# 爪迹 · 顾客小程序

PawPrint 的顾客端，原生微信小程序。用微信开发者工具打开本目录即可，`project.config.json` 里的 `appid` 换成商户自己的小程序 AppID。

## 页面

| 页面 | 路径 | 说明 |
|------|------|------|
| 门店选择 | `pages/stores` | 商户的营业门店，选中后记在本地，下次打开标出"上次去过"。底部 tab"预约"。 |
| 服务列表 | `pages/services` | 所选门店可在线预约的服务、价格和时长。 |
| 预约 | `pages/book` | 选宠物（没有就当场添加）、未来 7 天的日期、可约时间，确认预约。约满的时间置灰不可选；提交时刚好被约满会提示并刷新时间。 |
| 我的预约 | `pages/my` | 今天起的预约，北京时间显示；待到店的可以取消（受门店取消时限约束）。底部 tab"我的预约"。 |
| 我的会员 | `pages/member` | 等级、折扣、升级进度，储值余额、积分、累计消费；入口到明细和消费记录。底部 tab"会员"。 |
| 储值 / 积分明细 | `pages/ledger?kind=wallet\|points` | 新的在前，上拉加载更多，下拉刷新。 |
| 消费记录 | `pages/orders` | 已支付、已退款的结算单，含明细、会员优惠、实付和支付方式。 |
| 消息 | `pages/messages` | 预约成功、到店提醒、疫苗到期等通知，新的在前；打开即标为已读。未读数显示在底部 tab"消息"的角标上。公众号模板消息可落地到 `pages/messages/messages?id=<消息 id>`，该条会高亮。 |

可约时间由后端计算：按门店"营业时间"设置，每 30 分钟一个开始时间，同一时段的预约数达到门店在用工位数即约满。下单时后端会再校验一次。

`utils/format.js` 放金额、日期、状态等显示用的纯函数；`utils/paging.js` 是列表分页加载；`utils/store.js` 记住所选门店；`utils/ui.js` 统一错误提示。

## 接口封装 `utils/api.js`

- **每个请求都带 `X-Wx-AppId` 请求头**，值取自 `wx.getAccountInfoSync().miniProgram.appId`。后端靠它确定是哪个商户的小程序；生产环境（`APP_ENV=prod`）不带会被拒绝。
- 登录：`wx.login()` 拿到 code → `POST /wx/auth/login`（code、门店 ID）→ 后端用该商户的 AppSecret 向微信换取 openid，首次登录自动建档。顾客令牌存在本地（`pawprint.customerToken`）。
- 需要登录的请求带 `Authorization: Bearer <顾客令牌>`；令牌失效（401）时自动重新登录一次并重试。
- 新建预约带 `Idempotency-Key`，网络重试不会重复下单。
- 后端返回的错误变成 `ApiError`：`message` 是后端的提示语，可以直接给顾客看；`code` 是错误码（开发文档 §17.1），`status` 是 HTTP 状态码（网络错误为 0）。

## 用法

```js
const api = require('../../utils/api')

const stores = await api.listStores()
const offerings = await api.listServiceOfferings(storeId)
const slots = await api.availableSlots(storeId, offeringId, '2031-03-05')   // [{ start, label, available }]
const pets = await api.listPets(storeId)                                   // 未登录时自动登录
const pet = await api.createPet(storeId, { name: '豆豆', species: 2 })     // 1 狗 2 猫 9 其他
const appt = await api.createAppointment({ storeId, petId, serviceOfferingId, scheduledStart: slots[0].start })
const mine = await api.myAppointments(storeId)
const card = await api.me(storeId)                                        // 会员卡
const wallet = await api.ledger(storeId, 'wallet', 1)                      // 储值明细，'points' 为积分
const orders = await api.orders(storeId, 1)                               // 消费记录
await api.cancelAppointment(appt.id, storeId)
```

## 接入前要做的

1. 在 `config.js` 里把 `API_BASE` 改成后端地址（HTTPS），并在微信公众平台把这个域名加到"request 合法域名"。
2. 商户在后台"系统设置 → 第三方配置 → 微信小程序"里填写这个小程序的 AppID 和 AppSecret。没有登记的 AppID，后端返回"小程序未登记"。
3. 在后台"服务项目"里把要开放的服务勾选为"可在线预约"，并在门店设置里填好营业时间（默认 09:00–21:00）。在用工位数决定同一时段能约几单。

## 测试

```bash
node --test miniprogram/utils/api.test.js miniprogram/utils/format.test.js miniprogram/test/pages.test.js miniprogram/test/member.test.js miniprogram/test/messages.test.js miniprogram/test/subscribe.test.js
```

- `utils/api.test.js`：用假的 `wx` 对象验证请求头、登录流程、令牌失效后重新登录、错误处理。
- `utils/format.test.js`：金额、北京时间日期、状态和宠物表单校验。
- `test/pages.test.js`：`test/harness.js` 模拟 `Page()`、`setData`、本地存储、网络请求和跳转，在 Node 里跑页面逻辑（选门店、加宠物、选时间、约满提示、取消预约等）；`test/member.test.js` 覆盖会员卡、明细分页和消费记录；`test/messages.test.js` 覆盖消息列表、标为已读和 tab 角标。WXML 和样式要在微信开发者工具里看效果。

## 微信通知（订阅消息）

商户在后台"第三方配置 → 微信小程序 → 消息模板"里填了订阅消息模板后：

- 提交预约时会弹出订阅授权（预约成功、到店提醒），同意的记录到后端（`utils/subscribe.js`）。`wx.requestSubscribeMessage` 只能由点击直接触发，所以模板 ID 在进入页面时就先取好。
- 会员页出现"开启疫苗到期微信提醒"。
- 每次同意只能收一条。关注了商户公众号的顾客优先收公众号模板消息，不占订阅授权；两者都没有时，通知只出现在消息页。

## 绑定手机号与会员合并

会员页没有手机号时显示"微信手机号一键绑定"（`<button open-type="getPhoneNumber">`）。后端用这个 code 向微信换手机号：

- 本商户没有这个手机号的会员：手机号写到当前账户。
- 有同号的到店会员：小程序账户并入该会员，宠物、预约、消费记录、储值和积分都合并，之后这个微信登录就是该会员。`api.bindPhone` 会换上会员的新令牌。
- 同号会员已绑定其他微信：提示"该手机号已绑定其他微信，请到店处理"。

小程序后台需开通"手机号快速验证"能力（微信按次收费）。
