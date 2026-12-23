# IEC 生态中间件（Kafka + EMQX + Filebeat + Kafdrop）

业务应用编排与中间件分离：应用服务统一放在 [`../docker-compose.yml`](../docker-compose.yml)，本目录只负责 IEC 104 链路依赖的 Kafka、EMQX、日志采集 Filebeat 与 Kafka 管理界面 Kafdrop。

## 文件说明

| 文件 | 作用 |
| --- | --- |
| `docker-compose.yaml` | Kafka、EMQX、Filebeat、Kafdrop 编排 |
| `data/` | Kafka / EMQX 数据持久化目录（gitignore，不入库） |

## 快速开始

```bash
cd deploy/middleware

# 必须设置为客户端可访问的宿主机 IP 或域名，未设置时 compose 会直接校验失败
export KAFKA_ADVERTISE_HOST=<宿主机IP或域名>
# 可选：修改 EMQX Dashboard 默认密码（默认 public，生产环境必须修改）
export EMQX_DASHBOARD_PASSWORD=<强密码>

docker compose -f docker-compose.yaml config
docker compose -f docker-compose.yaml up -d
```

启动后确认：

```bash
docker ps --filter name=kafka --filter name=emqx --filter name=filebeat --filter name=kafdrop
# Kafdrop：http://<宿主机IP>:39000
# EMQX Dashboard：http://<宿主机IP>:18083
```

## 端口与连接

| 端口 | 用途 |
| --- | --- |
| 容器网络内 `kafka:9092` | 仅 compose 内部访问（Filebeat、Kafdrop），不映射到宿主机 |
| `9094`（`KAFKA_EXTERNAL_PORT`） | 宿主机及 `network_mode: host` 应用访问 Kafka（广播地址为 `${KAFKA_ADVERTISE_HOST}:9094`） |
| `1883`（`MQTT_PORT`） | EMQX MQTT TCP，`ieccaller` 配置 `tcp://127.0.0.1:1883` |
| `8883`（`MQTT_SSL_PORT`） | EMQX MQTT SSL |
| `8083`（`MQTT_WS_PORT`） | EMQX MQTT WebSocket |
| `8084`（`MQTT_WSS_PORT`） | EMQX MQTT WebSocket SSL |
| `18083`（`EMQX_DASHBOARD_PORT`） | EMQX Dashboard，默认账号 `admin` / `${EMQX_DASHBOARD_PASSWORD}` |
| `39000`（`KAFDROP_HOST_PORT`） | Kafdrop Web 管理界面 |

## 环境变量

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `KAFKA_ADVERTISE_HOST` | 无（必填） | Kafka 对外广播地址，填写客户端可访问的宿主机 IP/域名 |
| `KAFKA_EXTERNAL_PORT` | `9094` | 宿主机访问 Kafka 端口 |
| `KAFKA_DATA_DIR` | `./data/kafka/data` | Kafka 数据持久化目录 |
| `KAFKA_MEM_LIMIT` | `4G` | Kafka 容器内存上限，需与 `KAFKA_HEAP_OPTS` 匹配 |
| `KAFKA_HEAP_OPTS` | `-Xms2g -Xmx2g` | Kafka JVM 堆参数，大流量场景固定 2G 堆 |
| `KAFKA_NUM_PARTITIONS` | `12` | 自动创建 topic 的默认分区数；12 分区理论消费约 48k 条/秒，按峰值 2 倍余量约 24k 条/秒 |
| `KAFKA_LOG_RETENTION_HOURS` | `24` | Kafka 消息保留小时数，避免高吞吐下磁盘被历史数据写满 |
| `KAFKA_LOG_RETENTION_BYTES` | `53687091200` | Kafka 消息保留总字节上限（默认 50 GiB），与时间保留任一触发即清理 |
| `MQTT_PORT` | `1883` | EMQX MQTT TCP 宿主机端口 |
| `MQTT_SSL_PORT` | `8883` | EMQX MQTT SSL 宿主机端口 |
| `MQTT_WS_PORT` | `8083` | EMQX MQTT WebSocket 宿主机端口 |
| `MQTT_WSS_PORT` | `8084` | EMQX MQTT WebSocket SSL 宿主机端口 |
| `EMQX_DASHBOARD_PORT` | `18083` | EMQX Dashboard 宿主机端口 |
| `EMQX_DASHBOARD_PASSWORD` | `public` | EMQX Dashboard `admin` 密码，生产环境必须修改 |
| `EMQX_DATA_DIR` | `./data/emqx` | EMQX 数据持久化目录 |
| `KAFDROP_HOST_PORT` | `39000` | Kafdrop 宿主机端口 |
| `FILEBEAT_CONFIG` | `../filebeat/conf/filebeat.yml` | Filebeat 配置文件路径 |
| `BRIDGEDUMP_DIR` | `/home/root/bridgedump` | bridgedump 输出目录，Filebeat 采集源 |
| `DOCKER_CONTAINERS_DIR` | `/var/lib/docker/containers` | Docker 容器日志目录，Filebeat 采集容器元数据 |

## 大流量 IEC 104 分区说明

- Kafka 默认分区数已调整为 `12`，单 `iecstash` 实例需同步把 `KafkaASDUConfig.Conns` 调整为 `12`，否则多余分区不会被消费。
- 若已存在旧的 `asdu` topic（例如之前按 3 分区创建），修改环境变量不会改变已有 topic 分区数，需要执行扩容：

```bash
docker exec kafka /opt/kafka/bin/kafka-topics.sh \
  --bootstrap-server kafka:9092 --alter --topic asdu --partitions 12
```

- 分区扩容会改变 key 到分区的映射，同一点位可能短暂迁移分区，建议在业务低峰或维护窗口执行。

## 与应用的启动顺序

1. 先部署基础依赖（`deploy/mysql` / `deploy/tdengine` 等）与本目录中间件；
2. 再启动业务应用（`deploy/docker-compose.yml`）；
3. 应用服务使用 `network_mode: host`，通过宿主机 `9094` 连接 Kafka、通过 `1883` 连接 EMQX。
