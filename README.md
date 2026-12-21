# Rex Board

Rex 看板系统的独立服务，从零开始实现。

项目目标是为 Rex Block Plugin 提供一个以 SQLite 为中心的数据服务，逐步支持看板、任务、评论、依赖、附件和实时同步。

## 当前状态

仓库目前是最小可运行骨架，包含一个 Go HTTP 服务和健康检查接口。数据模型、SQLite 存储层、REST API、WebSocket 同步以及 Rex Block Plugin 将在后续迭代中逐步加入。

## 运行

```bash
go run ./cmd/rex-boardd
```

默认监听 `127.0.0.1:4318`，可以使用 `-addr` 修改地址。

```bash
curl http://127.0.0.1:4318/healthz
```

## 目录结构

```text
cmd/rex-boardd/   服务入口
data/             本地 SQLite 数据文件目录
```
