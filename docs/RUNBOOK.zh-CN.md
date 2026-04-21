# 区块浏览器运维手册（中文版）

本文是 EnergyChain 区块浏览器（`indexer` / `api` / `web` / `verifier`）的值班 playbook。
被告警叫起来时，**先看这一份**。完整英文版见 `RUNBOOK.md`。

## 1. 系统拓扑

```
chain（CometBFT + EVM JSON-RPC）
        │
        ▼
    indexer ── 写 ── Postgres ◀── 读 ── api ── 读 ── web
        │                ▲
        └── pub/sub ──▶ Redis ─┘
                          │
                          └── WebSocket Hub 广播
```

**单写者约束**：只有 `indexer` 能写 Postgres。`api` 和 `verifier` 都用只读账号
`explorer_ro` 连接。indexer 进程启动时会拿一把 `pg_try_advisory_lock`（key
`0x4543595f49445857`），第二个实例会拒绝启动。

## 2. 健康探针

| 服务      | URL                          | 说明                            |
|-----------|------------------------------|---------------------------------|
| api       | `GET /health`                | 永远返回 200，仅证明进程存活   |
| api       | `GET /api/v1/overview`       | 同时验证 DB / Redis 连接        |
| indexer   | `GET :7070/metrics`          | 关键指标 `indexer_last_height`  |
| api 指标  | `GET :7071/metrics`          | HTTP/WS 指标 + 缓存命中率       |
| postgres  | `pg_isready -h <host>`       | TCP + 鉴权                      |
| redis     | `redis-cli ping` → `PONG`    | 用于 pub/sub                    |

## 3. 启动与停止

### 本地开发（docker-compose）

```bash
cd explorer/deploy
docker compose up -d postgres redis        # 先起依赖
docker compose up -d indexer api web       # 再起业务服务
docker compose logs -f indexer             # 看追块进度
```

### 生产覆盖

```bash
docker compose -f docker-compose.yml -f docker-compose.prod.yml up -d
```

`docker-compose.prod.yml` 会额外拉起 Nginx / pgbackup / 日志驱动等。

### 停止全部

```bash
docker compose down                # 保留数据卷
docker compose down -v             # ⚠️ 同时清空 Postgres / Redis 数据
```

## 4. 常见告警 → 处置

### `IndexerStalled`（高度不前进）
1. `docker logs explorer-indexer --tail=200`，看是不是 RPC 错误。
2. `curl http://<chain>:26657/status | jq .result.sync_info.latest_block_height`
   确认链本身在出块。
3. 链正常但 indexer 卡住 → 重启 indexer 即可，会从 checkpoint 继续。
4. 怀疑某个区块导致 panic：`LOG_LEVEL=debug` 重启，看具体失败的高度。

### `IndexerLagHigh`（落后 > 50 块）
1. 看 `indexer_tick_duration_seconds`，p95 > 1s 通常是 DB 慢。
2. `pg_stat_activity` 找写者连接的等锁/IO 情况。
3. 适度调大 `INDEXER_BATCH_SIZE`（默认 10，超过 50 会爆 RAM）。

### `ReorgDepthDeep`（≥ 6 块回滚）
1. 高度极不正常，先告知验证人组检查双签 / 网络分裂。
2. `SELECT * FROM blocks ORDER BY height DESC LIMIT 20;` 看是否真的被回滚。
3. 若是 RPC 节点掉线导致脏数据 → 切到健康 RPC 后让 indexer 自动 rewind。

### `ValidatorOffline`（某验证人 < 95% 出签率）
1. `kubectl get pods -n validators` / `systemctl status energychaind` 看进程。
2. 看节点日志最近的 `consensus_state` / `peers`。
3. 临时切换备用节点签名（HSM 或共识 key 备份）。

### `APIHighErrorRate`（5xx > 0.5 req/s）
1. `kubectl logs deploy/explorer-api --tail=200`。
2. 优先看 DB 连接池：`api_db_pool_acquire_seconds` p99。
3. 若是上游 RPC 报 500 透传，回滚 api 至上一稳定版本。

### `WSDroppedFrames`（推送堆积）
- 多半是有慢消费端。`ws_subscribers_total` 与 `ws_dropped_total` 对比，
  按通道找出谁。客户端只需 `pong` 不及时就会被踢。

## 5. 灾难恢复

### 重建索引（数据丢失或不一致）
```bash
docker compose stop indexer
psql -c "TRUNCATE blocks, cosmos_txs, evm_txs, evm_logs,
                  token_transfers, validator_signatures CASCADE;"
docker compose start indexer       # 从 0 高度开始重放
```
全量重放当前数据集约 **10–15 分钟**（10 万块 / 单线程）。

### Postgres 备份/恢复
- 备份脚本：`explorer/deploy/backup/run.sh`，每天 02:00 跑 `pg_dump -Fc`，
  保留 14 份。文件落在卷 `pgbackup_data` 下。
- 恢复：
  ```bash
  pg_restore -h <host> -U <user> -d energychain_explorer \
      /backups/explorer_YYYY-MM-DD.dump
  ```

### Verifier 队列堵塞
- `verifier` 用 Docker 编译 Solidity，单 worker。
- 看 `verifier_queue_depth`，> 20 时手动起一个临时 worker：
  ```bash
  docker compose up -d --scale verifier=2
  ```

## 6. 巡检清单（每周）

- [ ] `indexer_last_height` 与链高度差 < 5
- [ ] `api_cache_hits_total / api_cache_lookups_total` 命中率 > 80%
- [ ] Postgres 表空间增长正常（`pg_total_relation_size`）
- [ ] 备份目录文件 = 14 份，最新一份 < 24h
- [ ] Grafana **Explorer Overview** 面板无红区
- [ ] 安全更新：基础镜像 + Go 版本 + Node 版本

## 7. 紧急联系

| 角色           | Slack         | 备注                       |
|----------------|---------------|----------------------------|
| 浏览器 oncall  | `#explorer-oncall` | 7×24                |
| 链 oncall      | `#chain-oncall`    | 共识层问题            |
| 数据库 DBA     | `#db-oncall`       | 慢查询 / 备份恢复     |
| 安全           | `#sec-oncall`      | 数据泄露 / DDoS       |
