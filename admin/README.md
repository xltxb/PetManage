# 爪迹 PawPrint 管理后台

宠物店管理后台前端：React 19 + TypeScript + Vite。

## 技术栈

| 用途 | 技术 |
| --- | --- |
| 框架 | React 19（函数组件 + Hooks） |
| 路由 | react-router 8（data router，页面按需加载） |
| 状态管理 | Zustand（`src/stores/auth.ts`：登录、门店、token） |
| HTTP | axios（`src/api/client.ts`：自动带 token 和 `X-Store-Id`，401 时刷新一次） |
| 样式 | Tailwind CSS v4 + 全局设计变量（`src/style.css`）+ 各页面 CSS Modules |

## 开发

```bash
npm install
npm run dev
```

开发服务器在 5173 端口，`/api` 代理到后端 `http://localhost:8080`。

```bash
npm run build          # 类型检查（tsc -b）并打包到 dist/
npm run preview        # 本地预览打包结果
npm run test:p0-admin  # 页面关键字段的源码检查
```

## 目录

```
src/
  main.tsx              入口
  router.tsx            路由表与登录守卫
  api/client.ts         axios 实例
  stores/auth.ts        认证状态（Zustand）
  lib/http.ts           金额格式化、错误信息、幂等键等公共函数
  layouts/AppShell.tsx  侧边栏 + 顶栏布局
  views/<模块>/         各业务页面（.tsx）及其样式（.module.css）
```
