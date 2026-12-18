# 小程序端接口封装

PawPrint 的顾客端是微信小程序。本目录目前只有接口封装 `utils/api.js`，页面还没有写；以后的小程序页面都通过它调用后端。

## 它做了什么

- **每个请求都带 `X-Wx-AppId` 请求头**，值取自 `wx.getAccountInfoSync().miniProgram.appId`。后端靠它确定是哪个商户的小程序；生产环境（`APP_ENV=prod`）不带会被拒绝。
- 登录：`wx.login()` 拿到 code → `POST /wx/auth/login`（code、门店 ID）→ 后端用该商户的 AppSecret 向微信换取 openid，首次登录自动建档。顾客令牌存在本地（`pawprint.customerToken`）。
- 需要登录的请求带 `Authorization: Bearer <顾客令牌>`；令牌失效（401）时自动重新登录一次并重试。
- 新建预约带 `Idempotency-Key`，网络重试不会重复下单。
- 后端返回的错误变成 `ApiError`：`message` 是后端的提示语，可以直接给顾客看；`code` 是错误码（开发文档 §17.1），`status` 是 HTTP 状态码（网络错误为 0）。

## 用法

```js
const api = require('../../utils/api')

await api.login(storeId)                               // 进入门店时登录
const offerings = await api.listServiceOfferings(storeId)
const appt = await api.createAppointment({ storeId, petId, serviceOfferingId, scheduledStart: new Date(...) })
await api.cancelAppointment(appt.id, storeId)
```

## 接入前要做的

1. 在 `config.js` 里把 `API_BASE` 改成后端地址（HTTPS），并在微信公众平台把这个域名加到"request 合法域名"。
2. 商户在后台"系统设置 → 第三方配置 → 微信小程序"里填写这个小程序的 AppID 和 AppSecret。没有登记的 AppID，后端返回"小程序未登记"。

## 测试

```bash
node --test miniprogram/utils/api.test.js
```

测试用假的 `wx` 对象验证：请求头、登录流程、令牌失效后重新登录、错误处理。
