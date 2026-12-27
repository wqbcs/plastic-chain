-- 本机开发库初始化（MySQL 8.x / Windows 本地）
--
-- 什么时候需要跑：后端启动或 `go run ./cmd/seedpoints` 报
--   Error 1045 (28000): Access denied for user 'plastic_app'@'localhost'
-- 也就是「账密对不上 / 用户还没建」，这是本地唯一挡住端到端验证的一步。
--
-- 怎么跑（需要管理员账号，二选一）：
--   1) MySQL 安装时设过 root 密码：
--        mysql -u root -p < scripts/db/bootstrap_local.sql
--   2) 只有 MySQL Installer 的图形入口：用 MySQL Workbench 以 root 连接，整段粘贴执行。
--
-- 口令怎么填：与 backend/.env 的 DB_PASSWORD 完全一致（脚本里用变量，避免两处漂移）。
-- 生产环境不要用本文件的授权方式（那是 R13 的最小权限方案，见 docs/R13-deployment-hardening.md）。

-- 1) 库：与 backend/.env 的 DB_NAME 一致
CREATE DATABASE IF NOT EXISTS plastic_chain
  CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;

-- 2) 业务账号：与 backend/.env 的 DB_USER 一致
--    ⚠️ 把 'CHANGE_ME' 换成本机 .env 里的 DB_PASSWORD，三个地方要写成同一个值
CREATE USER IF NOT EXISTS 'plastic_app'@'localhost' IDENTIFIED BY 'CHANGE_ME';
CREATE USER IF NOT EXISTS 'plastic_app'@'127.0.0.1' IDENTIFIED BY 'CHANGE_ME';

-- 3) 授权：本地开发给整库权限即可
--    后端用 GORM AutoMigrate 建表，需要 CREATE / ALTER / INDEX / REFERENCES 等；
--     想收窄权限，至少要有 SELECT, INSERT, UPDATE, DELETE, CREATE, ALTER, INDEX, REFERENCES。
GRANT ALL PRIVILEGES ON plastic_chain.* TO 'plastic_app'@'localhost';
GRANT ALL PRIVILEGES ON plastic_chain.* TO 'plastic_app'@'127.0.0.1';
FLUSH PRIVILEGES;

-- 4) 自检：应输出 plastic_chain 的授权行
SHOW GRANTS FOR 'plastic_app'@'127.0.0.1';
