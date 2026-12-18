# 爪迹 PawPrint 管理后台

宠物店管理后台前端：React 19 + TypeScript + Vite。

## 技术栈

| 用途 | 技术 |
| --- | --- |
| 框架 | React 19（函数组件 + Hooks） |
| 路由 | react-router 8（data router，页面按需加载） |
| 状态管理 | Zustand（`src/stores/auth.ts`：登录、门店、token） |
| HTTP | axios（`src/api/client.ts`：自动带 token 和 `X-Store-Id`，401 时刷新一次） |
| 样式 | Tailwind CSS v4 + 全局设计令牌与组件样式（`src/style.css`）+ 少量页面 CSS Modules |
| 图标 | lucide-react（线性图标）+ 品牌爪印 `src/components/PawMark.tsx` |
| 字体 | 标题 Noto Serif SC、数字 JetBrains Mono（`@fontsource`，自托管，按字符子集加载）；正文用系统字体 |

## 设计

视觉遵循 `files/设计理念_Tender_Precision.md` 和 `files/` 下的设计稿：奶油底色、象牙色卡片和茶色细线，珊瑚色作为唯一的强调色，松绿、琥珀、黛蓝、莓红区分状态。标题用衬线体，正文用无衬线体，价格、编号、时间用等宽数字。

常用样式类（定义在 `src/style.css`）：

- 卡片：`kpi-card`；卡片标题用 `<CardHeader>`（`src/components/ui.tsx`）
- 按钮：`btn` 加 `btn-primary` / `btn-soft` / `btn-pine` / `btn-outline-berry` 等，小按钮加 `btn-sm`，整宽加 `btn-block`
- 表单：`label`、`field`、`form-grid`
- 状态标签：`status-badge status-<状态>`；筛选按钮：`chip`（用 `aria-pressed` 表示选中）
- 列表行：`row`（加 `row-hover` 有悬停底色）；数字：`num`；英文小标题：`eyebrow`
- 组件：`KpiCard`、`Avatar`、`EmptyState`、`Notice`（`src/components/ui.tsx`）

## 开发

```bash
npm install
npm run dev
```

开发服务器在 5173 端口，`/api` 代理到后端 `http://localhost:8080`。

```bash
npm run build          # 类型检查（tsc -b）并打包到 dist/
npm run preview        # 本地预览打包结果
npm run test:unit      # lib/ 和 views/ 下的单元测试（node --test，*.test.ts）
npm run test:p0-admin  # 页面关键字段的源码检查
```

## 目录

```
src/
  main.tsx              入口
  router.tsx            路由表与登录守卫
  api/client.ts         员工端 axios 实例
  api/platform.ts       平台后台的 axios 实例和登录状态（独立 token，不带门店头，不刷新）
  stores/auth.ts        认证状态（Zustand）
  lib/http.ts           金额格式化、错误信息、幂等键等公共函数
  lib/storeTime.ts      门店时区（北京时间）的日期时间处理
  lib/tenant.ts         商户编码、角色名、第三方集成配置和平台后台表单的校验
  lib/staff.ts          门店与员工页面的权限判断、表单校验和请求体
  layouts/AppShell.tsx  侧边栏 + 顶栏布局
  components/           共用组件（ui.tsx、pickers.tsx 顾客/宠物/房型/商品选择器、PawMark.tsx）
  views/<模块>/         各业务页面（.tsx）及其样式（.module.css）
```

页面（`src/router.tsx`）：

- 员工端：登录（`/login`，填写商户编码，单商户部署可留空）、仪表盘、预约、寄养、宠物、会员、库存、结算、门店与员工（`/staff`，商户管理员和店长可见，门店管理仅商户管理员）、数据分析、设置（含微信小程序、公众号、短信集成配置）
- 平台后台：`/platform/login` 和 `/platform`，用于开通、停用商户和重置商户账号密码，账号由后端 `cmd/platform-admin` 创建
