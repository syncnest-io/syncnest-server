# SyncNest Server

SyncNest 云盘后端服务。单一 Go 进程同时启动两个相互隔离的 ConnectRPC 入口：

- 管理后台服务：默认监听 `0.0.0.0:8080`
- Desktop 客户端服务：默认监听 `0.0.0.0:8081`

## 目录

```text
cmd/syncnest/                 进程入口与信号处理
configs/                      运行配置
proto/syncnest/v1/            Protobuf API 定义
pkg/proto/syncnest/v1/        Buf 生成的 Go/ConnectRPC 代码
internal/app/                 应用装配
internal/config/              TOML 与环境变量配置
internal/server/              双端口 HTTP/2、路由及优雅关闭
internal/transport/admin/     管理后台 ConnectRPC 实现
internal/transport/desktop/   Desktop ConnectRPC 实现
pkg/db/                       GORM 泛型 DAO、过滤 DSL 与查询选项
```

业务模块应放在 `internal/<domain>` 中，transport 层只负责协议与领域模型转换。

## 开发

```bash
make generate
make test
make run
```

两个端口均提供 `GET /healthz`。当前基础 RPC：

- `syncnest.v1.AdminService/GetSystemInfo`
- `syncnest.v1.DesktopService/Ping`

配置文件为 `configs/config.toml`。配置项可用 `SYNCNEST_` 前缀的环境变量覆盖，例如：

```bash
SYNCNEST_ADMIN_PORT=9080 \
SYNCNEST_DESKTOP_PORT=9081 \
go run ./cmd/syncnest serve --config configs/config.toml
```

Web 管理端允许的来源由 `admin.allowed_origins` 配置，也可以用逗号分隔的
`SYNCNEST_ADMIN_ALLOWED_ORIGINS` 覆盖。生产环境应配置为管理前端的准确来源。
