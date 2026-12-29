# contrib

Go 服务组件库，包含 SQL、GORM、内存缓存、Redis 队列、服务发现、HTTP/gRPC 服务和链路追踪。模块路径为 `github.com/donetkit/contrib`。

## 从 Go 1.19 版本升级

本次修改涉及公开接口，建议作为不兼容版本发布。本版本的 `go.mod` 要求 **Go 1.27.5** 或更高版本。升级前先编译所有使用方，再切换服务。

| 使用位置 | 迁移方式 |
| --- | --- |
| Redis | 改为 `github.com/redis/go-redis/v9`，更新消息、流水线和 Hook 类型。旧的 `BeforeProcess` 等回调改用 v9 Hook。 |
| 缓存 | 通用操作使用 `cache.Store`。内存缓存返回 `cache.IMemoryCache`，Redis 队列、流和锁使用 `cache.ICache`。原来只会 panic 的内存 Redis 方法已移除。分片缓存的 `Delete(keys...)` 返回删除数量。 |
| Redis 生命周期 | `New` 按需建连接。启动探活请显式调用原生客户端的 `Ping`。保留 `WithContext` 返回值，结束时对根缓存调用 `Close()`。同一实例的所有视图共享关闭状态。 |
| 清库和锁 | `Flush()` 仅清空选中的数据库。获取锁需要正的租期，释放锁仅在令牌匹配且删除成功时返回 true。 |
| 延迟队列 | `TransferAsync` 将 `<topic>:Delay` 的到期消息移至 `<topic>` 列表。使用 Redis 脚本和同一实例上的两个键。`TakeOne` 和 `TakeOneBlock` 默认或传 0 时持续等待，负数只查一次。 |
| 可靠队列 | `Consume` 回调返回正数才确认并删除消息，返回零或负数时保留待重试。空字符串也会交给回调。退出前调用 `Close()`。 |
| Redis Stream | `FromLastOffset` 只在新建消费组时生效，重启不会跳过积压消息。可取消的阻塞读取使用分段等待，使用 `$` 时需允许 `XREVRANGE`。 |
| HTTP 服务 | `webserve.WithHttpServer` 改传 `*http.Server`。服务收到关闭请求后 `Run()` 返回，由主程序决定何时退出。检查 `cmuxserve.New` 的空返回值。 |
| HTTP 客户端 | 默认客户端验证服务器证书。使用内部 CA 时，通过 `NewHTTPClient` 提供配好信任根的客户端。默认响应头等待时间为 30 秒。 |
| gRPC 和主机信息 | 网关导入路径改为 `github.com/grpc-ecosystem/grpc-gateway/v2/runtime`，同步更新生成的网关代码并核对 JSON 映射。关闭服务时最多等待 5 秒后强制断开 gRPC 连接，混合服务与 HTTP 共用这 5 秒。主机类型改为 `github.com/shirou/gopsutil/v4/host`。 |
| 追踪 | `NewTracerProvider` 使用 OTLP/HTTP。旧 UDP 端口 6831 和 6832 返回错误。示例使用本机 4318 和 `/v1/traces`。远端默认 HTTPS。需要配置自定义证书、地址或请求头时用 `NewOTLPProvider`。原 Jaeger 请求头传播器仍可用。参见 [Jaeger 接收接口](https://www.jaegertracing.io/docs/latest/apis/)。 |
| 加密数据 | 新数据可用 `EncryptGCM`、`DecryptGCM` 和独立密钥。保留 `EnCrypt`、`DeCrypt` 读取及写入旧 CBC 格式。两种格式请在业务层区分，已有数据不会自动迁移。 |
| 反转编号 | 普通 `GenCodeReverse` 编码不变。末尾带零等无法往返的非零编号改用 14 位补零的 Base34 直接编码，需检查字段宽度。旧版已丢失的末尾零无法仅凭原编码恢复。 |
| Consul | 客户端已迁移到 `github.com/hashicorp/consul/api/v2`。gRPC 检查通过 `WithCheckGrpc(nil, "服务名")` 指定服务，省略名称时检查整个服务端。启用 `WithEnableHealthyStatus()` 后由 Consul 根据连续失败次数判定健康状态，组件不再调用 `os.Exit(3)`。 |
| YAML | 直接使用 YAML 节点类型的调用方需改为 `go.yaml.in/yaml/v4`。保存时在目标目录创建临时文件后替换原文件，进程需具备该目录的写入权限。 |

## 本地验证

```sh
go mod verify
go mod tidy -diff
go vet ./...
go test -count=1 -timeout 90s ./...
go build ./...
```

支持 cgo 且已配置相应 C 编译器的环境还可运行 `go test -race ./...`。Redis 测试使用独立的 miniredis，HTTP 和追踪测试使用本地临时服务。图片测试使用确定性生成的像素数据，不需要下载测试样本。

上线前请在预发布环境核对真实 Redis 的脚本权限、队列投递、数据库驱动、Consul 注册和注销、证书信任链及追踪数据入库。灰度期间避免混用旧版的全库清空逻辑。
