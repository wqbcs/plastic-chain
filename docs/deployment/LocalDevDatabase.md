# 本机开发库（Windows + MySQL 8.x）

> 一句话：后端连不上库、或 `seedpoints` 报 `1045 Access denied`，跑一次
> `scripts/db/bootstrap_local.sql`，再把 `backend/.env` 的口令对齐即可。
> 生产环境的建库与最小权限是另一套（见 `R13-deployment-hardening.md`、`deployment/DockerOps.md`），不要混用。

## 1. 现象与真因

```
Error 1045 (28000): Access denied for user 'plastic_app'@'localhost' (using password: YES)
```

- 本机 `MySQL84` 服务在跑、3306 可连，说明**服务没问题，是账号/口令不匹配**；
- 常见三种原因：① 业务账号从没建过；② 建过但口令与 `backend/.env` 的 `DB_PASSWORD` 不一致；
  ③ 只在 `localhost` 建了账号，而后端按 `127.0.0.1` 连（MySQL 把这两者当不同 host）。

## 2. 一次性初始化

前置：MySQL 服务已启动（`Get-Service MySQL84` → `Running`）。

1. 打开 `scripts/db/bootstrap_local.sql`，把 `CHANGE_ME` 换成本机 `backend/.env` 里的 `DB_PASSWORD`（保持三处一致）。
2. 用**管理员账号**执行（普通业务账号没有建库建号权限）：

   ```powershell
   # root 有口令（推荐）
   mysql -u root -p < scripts/db/bootstrap_local.sql
   ```

   图形化也行：MySQL Workbench 用 root 连接 → 整段粘贴执行 → 看 `SHOW GRANTS` 是否输出两行授权。

## 3. 验收：连得上、表能建、点位能播

```powershell
cd backend
go run ./cmd/seedpoints     # 期望：recovery points 现有 3 条（幂等：非空不写）
go run ./cmd/server         # 期望：监听 8080，AutoMigrate 建表无报错
```

`seedpoints` 刻意**不**挂在服务启动流程里：点位会牵动碳账本、派单、覆盖率等下游统计，
「启动顺便改数据」是不可接受的副作用，需要时显式跑一次。

## 4. 起来之后怎么验证地图模块

1. 前端 `cd frontend-mini-program && npm run dev`（默认 3000，`VITE_API_BASE_URL` 指向 `http://localhost:8080/api/v1`）；
2. 浏览器开 `/map-nearby`：
   - 未登录 → 应看到「附近回收点需要登录后查看」+ 登录按钮（**不是**「出错了，请点重试」）；
   - 登录后 → 3 个点位、距离、材质、清运状态；
3. `GET /api/v1/recovery-points/near` 在鉴权组里，所以匿名 401 是**预期行为**，不是 bug。

## 5. 不要做的事

- 不要把 `.env` 里的口令写进任何 `VITE_` 变量（构建期会明文进产物）；
- 不要为了「先跑起来」把 `/recovery-points/near` 挪出鉴权组 —— 那是产品口径决定（PRD R12 CO-1），
  真要放开匿名查看，先改 PRD 再改路由组；
- 不要用 `root` 跑后端：`AutoMigrate` 与业务账号混用时，最小权限测不出来，上线才炸。
