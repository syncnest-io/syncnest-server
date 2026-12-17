# SyncNest Server

SyncNest 云盘服务。单一 Go 进程提供 Web 管理后台，并同时启动两个相互隔离的 ConnectRPC 入口：

- Web 管理后台和管理服务：默认监听 `0.0.0.0:8080`
- Desktop 客户端服务：默认监听 `0.0.0.0:8081`

## 目录

```text
cmd/                          Cobra 命令入口
configs/                      运行配置
proto/                         Protobuf 协议目录
proto/syncnest/desktop/v1/     跨仓库 Desktop API submodule
proto/server/admin/v1/         Server 自有的管理后台 API
pkg/proto/                    Buf 生成的 Go/ConnectRPC 代码
internal/app/                 应用装配
internal/config/              TOML 与环境变量配置
internal/module/user/         用户、凭据校验与登录会话
internal/module/drive/        云盘领域模型与数据访问
internal/server/              双端口 HTTP/2、路由及优雅关闭
internal/transport/admin/     管理后台与认证 ConnectRPC 实现
internal/transport/desktop/   Desktop ConnectRPC 实现
pkg/cache/                    内存与 Redis 缓存抽象及实现
pkg/db/                       GORM 泛型 DAO、过滤 DSL 与查询选项
pkg/storage/                  对象存储抽象、本地实现与生成 mock
web/                          Vue 3 管理控制台
```

业务模块应放在 `internal/module/<domain>` 中，transport 层只负责协议与领域模型转换。
数据库、缓存和对象存储等可跨模块复用的基础设施能力放在 `pkg/` 中，并由
`internal/config` 创建和注册具体实现。模块的 `dao.go` 定义面向领域的数据访问接口，
数据库和缓存访问都属于 DAO；`dao/` 中的实现负责适配 `pkg/db`、`pkg/cache` 等通用能力。

## 开发

```bash
git submodule update --init --recursive
make web-install
make generate
make test
make dev
```

`make dev` 使用 Gowatch 启动后端；Go 源码、TOML 配置或 `.env` 文件变化时会
自动重新编译并重启服务。后端、MySQL 和 Redis 运行在 Docker Compose 中，源码
挂载到开发容器，Gowatch 在容器内运行。使用 `make dev-down` 停止开发环境。
无需容器或热更新时可使用 `make run`。

另开一个终端启动 Web 开发服务器：

```bash
make web-dev
```

浏览器访问 `http://localhost:5173`。开发服务器会将 AdminService ConnectRPC
请求代理到 `http://127.0.0.1:8080`。用户凭据存储在 MySQL 中，可通过命令行创建
首个管理员：

```bash
go run ./cmd migrate table
go run ./cmd user add --username admin --password syncnest --display-name Administrator --role admin
```

`migrate table` 使用当前数据库配置创建或补齐 user、session 和 drive 相关表，
可重复执行。

Desktop 文件传输采用控制面与数据面分离的方式：客户端先调用 ConnectRPC
`PrepareUpload` 创建上传会话，再向返回的地址执行带 Bearer access token 的原始
HTTP `PUT`，最后调用 `CompleteUpload` 提交元数据；失败时可调用 `AbortUpload` 清理
会话。下载先调用 `PrepareDownload` 获取绑定用户、文件版本和有效期的签名地址，再
使用带 Bearer access token 的 HTTP `GET` 获取内容。下载接口支持标准 `Range` 请求。

文件默认存放在 `data/storage`，可通过 `SYNCNEST_STORAGE_PATH` 覆盖。云盘模块负责
文件元数据、SHA-256 校验和与生命周期，文件内容通过 `pkg/storage` 中的
`storage.ObjectStorage` 写入配置层注册的存储后端；当前默认后端为本地文件系统。

Desktop 客户端通过 `DesktopService/AddFolder` 添加同步文件夹。请求使用 Bearer
access token 确定所有者；`parent_id` 为空时添加到用户云盘根目录。服务端校验父目录
归属和目录名称，同一父目录下重名时返回 `AlreadyExists`。

生产环境应通过 `SYNCNEST_AUTH_JWT_SECRET` 覆盖 JWT 签名密钥。JWT 会话状态存储在 Redis 中，默认连接
`127.0.0.1:6379`，可通过 `SYNCNEST_REDIS_ADDR`、`SYNCNEST_REDIS_USERNAME`、
`SYNCNEST_REDIS_PASSWORD` 和 `SYNCNEST_REDIS_DB` 覆盖连接参数。

MySQL 连接和连接池由 `[database]` 配置，可通过 `SYNCNEST_DATABASE_HOST`、
`SYNCNEST_DATABASE_PORT`、`SYNCNEST_DATABASE_USERNAME`、`SYNCNEST_DATABASE_PASSWORD`、
`SYNCNEST_DATABASE_NAME`、`SYNCNEST_DATABASE_MAX_IDLE_CONNS`、
`SYNCNEST_DATABASE_MAX_OPEN_CONNS` 和 `SYNCNEST_DATABASE_CONN_MAX_LIFETIME` 覆盖。
应用启动时会检查 MySQL 和 Redis 连通性，任一依赖不可用时启动失败。

两个端口均提供 `GET /healthz`。当前基础 RPC：

- `syncnest.admin.v1.AdminService/GetSystemInfo`
- `syncnest.desktop.v1.DesktopService/Ping`
- `syncnest.desktop.v1.DesktopService/AddFolder`
- `syncnest.desktop.v1.DesktopService/PrepareUpload`
- `syncnest.desktop.v1.DesktopService/CompleteUpload`
- `syncnest.desktop.v1.DesktopService/AbortUpload`
- `syncnest.desktop.v1.DesktopService/PrepareDownload`

Desktop 文件数据面与 ConnectRPC 共用 `8081` 端口：

- `PUT /files/uploads/{upload_id}`
- `GET /files/downloads/{entry_id}`

配置文件为 `configs/config.toml`。配置项可用 `SYNCNEST_` 前缀的环境变量覆盖，例如：

```bash
SYNCNEST_ADMIN_PORT=9080 \
SYNCNEST_DESKTOP_PORT=9081 \
go run ./cmd serve --config configs/config.toml
```

启动时也会读取当前工作目录下可选的 `.env` 文件。系统环境变量的优先级高于
`.env`，其中的变量同样使用 `SYNCNEST_` 前缀。

Web 静态文件目录由 `web.static_dir` 配置，也可以通过 `SYNCNEST_WEB_STATIC_DIR`
覆盖。目录为空时仅启动 API；目录非空时必须包含 `index.html`，否则服务启动失败。

Web 管理端允许的来源由 `admin.allowed_origins` 配置，也可以用逗号分隔的
`SYNCNEST_ADMIN_ALLOWED_ORIGINS` 覆盖。仅当前端直接跨域访问管理服务时，生产环境
才需要配置管理前端的准确来源；生产镜像由 Server 直接提供 Web 静态文件和同源 API。

Web 认证使用 `syncnest.admin.v1.AdminService` 的 ConnectRPC 方法：

- `Login`
- `GetCurrentUser`
- `Logout`

登录接口内置了按对端 IP 和用户名的共享缓存限流，并记录失败凭据次数。连续失败达到阈值后，用户名会进入短暂冷却窗口，接口返回 `ResourceExhausted` 和 `Retry-After`。生产环境使用反向代理时，还应在代理层按真实客户端 IP 做请求速率和并发限制，示例见 `deployments/nginx-admin-rate-limit.conf.example`。代理必须覆盖客户端可伪造的转发头，并将可信代理之外的请求阻断或规范化。

## Docker Compose

`deployments/docker-compose.yml` 包含 SyncNest Server、MySQL 和 Redis：

```bash
docker compose -f deployments/docker-compose.yml up --build -d
```

Web 管理后台默认访问 `http://localhost:8080`。生产镜像构建时编译 `web/`，将产物
复制到镜像内的 `/usr/share/syncnest/web`，Server 在管理服务的 `8080` 端口直接
提供静态文件和 AdminService ConnectRPC；Desktop 服务继续监听 `8081`。

发布 GitHub Release 时，Actions 会为 `linux/amd64` 和 `linux/arm64` 构建并推送：

- `ghcr.io/syncnest-io/syncnest`

本地密钥与数据库凭据可通过
`SYNCNEST_AUTH_JWT_SECRET`、`SYNCNEST_MYSQL_PASSWORD` 和
`SYNCNEST_MYSQL_ROOT_PASSWORD` 覆盖。
MySQL 和 Redis 仅绑定宿主机 `127.0.0.1`，默认端口分别为 `3306`、`6379`，
可通过 `SYNCNEST_MYSQL_PORT` 和 `SYNCNEST_REDIS_PORT` 修改。
