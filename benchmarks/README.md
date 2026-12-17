# live-rechat VPS 压力测试夹具

本目录只新增测试夹具，不修改业务代码。夹具从规范化 `domain.Event` 注入合成事件，执行真实的 `pipeline.Engine`、`web` / `osc` / `dglab` / `webhook` 四个消费者、SQLite 映射表和生产 WebSocket 服务。

## 结果

- 机器可读摘要：[`results/summary.json`](results/summary.json)
- 环境记录见 [`results/host.txt`](results/host.txt)

报告中的吞吐、CPU、RSS 来自 2026-12-17 在用户提供的 Linux VPS 上运行的结果。

报告主口径是 **基础档 CPU 配额**：服务器子进程放进 `systemd-run --user --scope -p CPUQuota=50%`，即持续约 **0.5 vCPU**，接近 GCP e2-small 的平稳基线，略高于 AWS t4g.small 的 0.4 vCPU 基线（20% × 2 vCPU）。负载生成器仍是独立进程，不占这份配额。这是“可用 CPU 时间更少”的近似，不是 AWS/GCP 具体 CPU 微架构或内存延迟的仿真；本机 ext4 的 fsync 延迟和顺序写速度作为磁盘基线保留，未另外注入 I/O 延迟。

`results/q_*.json` 是 0.5 vCPU 配额下的结果，报告与 `summary.json` 默认采用这一组；`results/normal3_*.json`、`final_*.json`、`long_30d_300s.json` 是自建 VPS 2 vCPU 不节流对照。

## 夹具做了什么

- 在临时 SQLite 中准备 4096 个映射（含 45 个内置映射和全部测试会命中的来源），通过 `HotMappings` 让真实引擎启动时预载满映射缓存。
- 通过控制端启用全部四个消费者和全匹配规则；OSC 接本地 UDP sink，Webhook 接本地 204 sink，DG-LAB 用本地 WebSocket mock 设备，Overlay 用本地 WebSocket 客户端。
- 预填 100,000 个在场用户、5 万 engine 历史、1000 条 Web 历史和 50 条醒目历史；峰值档关闭 Web 显示路径后再预填在场，避免 O(N²) 的集群填充本身消耗测试时间，测量前恢复完整配置并预热。
- 峰值档只投递已有在场用户的普通弹幕（所有消费者仍对每条消息执行完整路径）；长程档恢复五平台混合事件，并对进场/会员事件持续引入新用户，触发在场名单淘汰和 presence 快照广播。
- 长程档把 `OccurredAt` 压缩映射到 30 天，在 300 秒真实运行中覆盖 30 天事件时间；Go 定时器、在场 TTL、映射使用量批写仍按真实时钟运行，没有改系统时钟。
- 生成器在服务端进程内运行（和真实输入源一样占用该进程 CPU）；所有 mock 接收端和 WebSocket 客户端在另一进程中运行，因此服务端 RSS 不含 mock 客户端内存。
- 头像缓存是独立 HTTP LRU，事件路径不读取它，且其地址校验只接受公网 HTTPS。本夹具不尝试填满它，报告中的“+头像缓存”是代码常量限定的 32 MiB 内容上限预留，不是实测 RSS。

## 本地构建与运行

```bash
GOOS=linux GOARCH=amd64 go build -trimpath -o lrbench ./benchmarks
./lrbench run -scenario normal3_300 -out normal3_300.json
./lrbench run -scenario peak_history200 -out peak_history200.json
./lrbench run -scenario long_30d -rate 3000 -duration 300 -span-days 30 -prefill 100000 -out long_30d_300s.json

# 0.5 vCPU 配额（Linux user systemd scope）
LRBENCH_CHILD_CPUQUOTA=50% ./lrbench run -scenario normal3_300 -out q_normal3_300.json
LRBENCH_CHILD_CPUQUOTA=50% ./lrbench run -scenario peak_history200 -prefill 100000 -rate 60000 -duration 60 -ws 0 -out q_final_engine_60.json
```

`run -h` 可以查看 `-rate`、`-duration`、`-span-days`、`-ws`、`-prefill`、`-churn`、`-chat-only`、`-persist`、`-gomaxprocs` 等覆盖参数。场景定义在 [`spec.go`](spec.go)，生成器在 [`generator.go`](generator.go)。

磁盘探针：

```bash
./lrbench diskprobe -dir /path/on/ext4 -size-mb 64 -fsync 200
```

## 测试结果（2026-12-17）
| 场景                         | 处理吞吐    | 服务器 CPU  | 峰值 RSS    | 说明                                             |
|----------------------------|---------|----------|-----------|------------------------------------------------|
| 3 个大型直播间 · 300/s           | 300/s   | 0.08 核   | 55.1 MiB  | 全消费者零丢弃，overlay 稳定；加头像预留约 87.1 MiB             |
| 3 个大型直播间 · 1000/s          | 1,000/s | 0.19 核   | 54.6 MiB  | 仍只占 0.5 vCPU 配额的约 38%，全消费者零丢弃                  |
| 引擎处理上限 · history 200、满缓存   | 10.1k/s | 0.50 核   | 171.4 MiB | 无 overlay 客户端背压；不节流对照是 30.1k/s                 |
| 全容量满历史 · history 50,000 饱和 | 799/s   | 0.55 核   | 334.1 MiB | 饱和时 mock overlay 会被慢客户端机制淘汰                    |
| 全容量满历史 + 1 个 overlay 稳定全收  | 600/s   | 0.48 核   | 300.3 MiB | 600/s 时所有消费者零丢弃、overlay 无断开                    |
| 全容量 + 持久化队列                | 672/s   | 约 0.65 核 | 424.4 MiB | overlay 保持在线；DGLab 忙丢 33 次，其余成功                |
| 长程最大压力 · 30 天压缩到 300 秒     | 254/s   | 0.53 核   | 347.9 MiB | 中位 RSS 323 MiB，无持续上涨；Webhook 0 丢弃，overlay 0 错误 |