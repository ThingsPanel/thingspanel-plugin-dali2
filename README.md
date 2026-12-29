# ThingsPanel DALI-2 连接器

本连接器通过 TCP 连接 [daliserver](https://github.com/onitake/daliserver)，由 daliserver 使用 Tridonic DALI USB 适配器访问 DALI 总线。连接器扫描控制齿轮短地址，并读取 IEC 62386-102 的状态、实际亮度、组成员和场景值。灯光控制默认关闭，显式授权后支持绑定设备的开关、调光、场景调用及组控。

## 支持矩阵

| 能力 | 当前支持范围 |
| --- | --- |
| 网桥 | daliserver v2 TCP 四字节协议，默认端口55825 |
| 控制齿轮 | 0至63短地址发现，绑定到独立平台设备 |
| 状态和亮度 | Query Status、Query Actual Level读取，另支持授权控制 |
| 灯组 | Query Groups 0–7及8–15，输出成员组号 |
| 场景 | Query Scene Level 0–15，输出已设置的原始场景值 |
| 输入设备、D4i | 当前范围外 |
| 硬件验证 | 已完成协议模拟测试，真实USB适配器与灯具需按项目验证 |

## 接入范围

- 通过 daliserver v2 四字节协议访问一个 DALI 总线，默认 TCP 端口为 `55825`。
- 扫描短地址 `0..63`，发现响应 Query Status 的控制齿轮。设备 ID 固定为 `short-00` 至 `short-63`。
- 遥测包含 DALI Query Status 故障/状态标志、短地址、组成员列表、已设置场景的原始亮度值，以及控制齿轮支持响应时的实际亮度原始值和百分比。
- 组成员通过 Query Groups 0–7 / 8–15 只读查询；场景值通过 Query Scene Level 0–15 只读查询。场景响应 `0xFF` 表示未设置，因此不放入 `scene_levels_raw`。
- 不发现 DALI-2 输入设备实例，不读取 D4i 能耗/诊断内存，控制需要接入点显式授权，也不承诺特定灯具固件一定支持 Query Actual Level。
- daliserver 项目说明当前适配 Tridonic DALI USB。其他 USB/串口接口不可直接假定兼容。

## 安装与启动

在能够连接 DALI USB 适配器的 Linux 主机上安装并启动 daliserver。项目 README 提供 Debian/Ubuntu 编译依赖和安装流程。比如从源码构建

```sh
git clone https://github.com/onitake/daliserver.git
cd daliserver
autoreconf -i
./configure
make
./src/daliserver
```

若构建产物不在 `./src/daliserver`，按本机 `make install` 位置启动。daliserver 默认监听 `127.0.0.1:55825`。连接器容器和 daliserver 不在同一主机时，需要让 daliserver 监听容器可达的受控网络接口，并设置防火墙限制。daliserver 原生协议没有认证或加密，不要直接暴露到不可信网络。

构建连接器

```sh
GOMAXPROCS=2 go test -p 2 ./...
GOMAXPROCS=2 go build -p 2 -o dali2-connector .
```

容器/平台运行时沿用 ThingsPanel Device Connector SDK 配置。DALI 接入点表单参数如下

| 字段 | 必填 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `bridge_host` | 是 | 无 | daliserver 主机名或 IP |
| `bridge_port` | 否 | `55825` | daliserver TCP 端口 |
| `source_id` | 是 | 无 | 稳定的接入点编号，用于设备编号作用域 |
| `timeout_ms` | 否 | `1200` | 每条 DALI 请求的连接/读写超时，范围 100–10000 |
| `max_short_address` | 否 | `63` | 扫描上限，范围 0–63，可用于小范围验证 |

每个发现的控制齿轮遥测字段包括 `group_memberships`（组号整数数组）和 `scene_levels_raw`（场景号字符串到 DALI 原始亮度值的映射）。例如 `{"group_memberships":[0,7,9],"scene_levels_raw":{"0":96}}`。ThingsPanel 绑定发现结果后，平台负责服务配置、设备绑定和 MQTT 上报。不要把 `source_id` 在绑定后改成另一个值，否则平台设备编号会改变。

## 使用示例

安装插件并创建服务接入点，填写实际网桥地址。以下是配置格式示例，主机名需替换成部署网络可达的 daliserver 地址。

```json
{
  "bridge_host": "dali-bridge.example.local",
  "bridge_port": 55825,
  "source_id": "building-a-bus-1",
  "timeout_ms": 1200,
  "max_short_address": 15
}
```

执行设备发现，将 `short-NN` 结果绑定到平台设备。连接器每10秒触发采集并将遥测发布到绑定设备的 `devices/telemetry`。平台运行环境须提供后端地址、MQTT地址和托管运行身份，安装清单中的镜像地址为示例，部署时需使用实际可用镜像。多条总线使用不同且固定的 `source_id`。

## 遥测字段

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `short_address` | 整数 | 控制齿轮短地址，0至63 |
| `actual_level_raw` | 整数 | 收到实际亮度响应时提供的原始值 |
| `actual_level_percent` | 数值 | 原始值乘100/254，表示原始调光等级比例，不代表实测光通量 |
| `gear_failure`、`lamp_failure`、`power_failure` | 布尔 | 当前实现从Query Status解析的故障标志 |
| `lamp_on`、`limit_error`、`fade_running` | 布尔 | 当前实现解析的灯开启、限值和渐变标志 |
| `reset_state`、`missing_short_address` | 布尔 | 当前实现解析的复位和短地址缺失标志 |
| `group_memberships` | 整数数组 | 控制齿轮所属组，组号0至15 |
| `scene_levels_raw` | 对象 | 场景号字符串到原始值的映射，未设置场景的MASK值255被省略 |

未应答的可选查询不会生成对应亮度值。组或场景查询无应答时，当前实现返回空集合或省略对应场景，不能据此确认设备没有配置。任一传输错误会使该轮采集失败。实际亮度响应255的语义及具体灯具故障位仍需在目标设备上核对，当前实现按原始值换算。

## 安全与运行限制

daliserver TCP协议没有身份认证和传输加密，应部署在受控网络并限制可连接的客户端。运行身份由平台注入，设备凭据由绑定过程提供。使用环境变量或挂载文件管理凭据，避免把真实凭据写入配置样例。

每个控制齿轮采集需要状态、亮度、2条组查询和16条场景查询，共20次请求。较大总线或慢响应设备可能超过单轮15秒采集窗口，应结合实际点量与响应时间配置扫描上限。通过多个接入点访问同一总线前需确认网桥并发和总线负载。

## 排障

| 现象 | 检查方法 |
| --- | --- |
| 网桥连接失败 | 核对主机名、端口、路由和daliserver监听接口 |
| 发现不到设备 | 核对USB权限、总线供电、短地址和扫描上限 |
| 状态有值而亮度缺失 | 确认控制齿轮是否响应Query Actual Level |
| 组或场景为空 | 通过厂家工具核对配置和查询应答，空集合也可能来自无应答 |
| 平台没有遥测 | 检查设备绑定、托管运行身份、MQTT连接和采集是否超时 |
| 修改source_id后编号改变 | 恢复原接入点编号，再核对已有绑定 |

## 离线样本与测试

`testdata/daliserver-v2-sample.md` 记录可人工核对的请求/响应帧。`driver_test.go` 启动本地 TCP 假 daliserver，只复现真实协议边界，不连接设备；它验证短地址编码、发现、状态位、实际亮度、无效配置、坏帧和传输失败。该测试不能代替 USB 适配器、总线布线和真实灯具验收。

运行检查

```sh
GOMAXPROCS=2 go test -p 2 ./...
GOMAXPROCS=2 go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOMAXPROCS=2 go build -p 2 -o /dev/null .
```

## 参考和许可证

- [DALI Alliance DALI-2 与 DALI v1 对比](https://www.dali-alliance.org/dali2/comparison.html)，说明 DALI 由 IEC 62386 多部分标准定义，DALI-2 覆盖控制齿轮、控制设备等范围。
- [DALI Alliance FAQ](https://www.dali-alliance.org/about-us/faqs.html)，说明 DALI-2 对控制设备的支持范围。
- [python-dali](https://github.com/sde1000/python-dali)，成熟 Python DALI 协议库，当前上游要求 Python 3.10+，LGPL-3.0-or-later。此连接器没有将其作为运行时依赖。
- [daliserver](https://github.com/onitake/daliserver)，本连接器采用其 README 记录的 v2 TCP 帧格式。上游仓库标明 BSD-2-Clause。其硬件实现针对 Tridonic DALI USB 适配器。

上游核对记录和新增代码授权见 [`LICENSES.md`](LICENSES.md)。新增查询命令仅依据公开 IEC 命令编号及语义独立实现，没有复制 python-dali 源码、文档、样例或测试材料。

Go 连接器直接依赖 ThingsPanel Device Connector SDK `v1.1.0` 与 Eclipse Paho MQTT `v1.5.0`。传递依赖包括 Gorilla WebSocket `v1.5.3`、`golang.org/x/net v0.27.0` 和 `golang.org/x/sync v0.7.0`，精确版本与校验和记录在 `go.mod`/`go.sum`。Paho 上游标注 EPL-2.0/EDL-1.0，Gorilla WebSocket 与 `golang.org/x/*` 上游使用 BSD 许可。SDK v1.1.0 的官方 Apache-2.0 追溯授权与范围声明保存在 licenses/device-connector-sdk-go/。安装前仍应按组织依赖治理流程复核完整传递依赖和许可证。

## 尚待验证

当前环境没有连接真实 DALI 总线。需在目标环境验证 daliserver 适配器权限、总线时序、至少一种控制齿轮的状态/亮度应答、扫描耗时、ThingsPanel 绑定及 MQTT 遥测。daliserver README 记载的设备支持范围有限，其他总线适配器需单独验证兼容性。

## 开关、调光和场景控制

接入点新增布尔字段 `enable_control`，默认 `false`。需要控制时由接入点配置显式设为 `true`，完成设备发现与绑定后使用命令主题。客户端会在首次成功采集并建立设备MQTT连接后订阅命令。绑定配置或来源改变后，旧订阅收到的命令会被拒绝。

实际订阅主题为 `plugin/dali2/devices/command/<平台device_number>/<message_id>`，QoS 1。回执主题为 `devices/command/response/<message_id>`。消息体使用 `{"method":"set_level","params":{"level":120}}`。每次操作使用新的message_id，进程运行期间最多记录10000条消息标识，达到上限后拒绝新增控制。重启会清空此表，发布端须禁用retain并避免跨重启重放。

| method | params | 行为 |
| --- | --- | --- |
| `off` | `{}` | 向绑定短地址发送OFF并回读0 |
| `on` | `{}` | 查询MAX LEVEL，发送RECALL MAX LEVEL并核对实际亮度 |
| `set_level` | `{"level":120}` | DAPC原始等级0至254，回读实际亮度 |
| `recall_scene` | `{"scene":0}` | 查询场景0至15，拒绝未设置场景，发送GO TO SCENE并回读 |
| `set_level` | `{"level":80,"group":0}` | 组0至15的绑定成员逐灯调光并逐灯回读 |
| `off` | `{"group":0}` | 组成员逐灯关闭并逐灯回读 |

组控会查询全部64个短地址的组成员，确认发起设备属于该组。所有响应的成员必须在相同网桥、source_id和平台接入范围内绑定且授权控制，否则发送写入前拒绝整个请求。实现采用逐灯短地址操作，操作期间组成员发生变化和整组原子性无法保证。某灯写入或回读失败时返回失败，之前灯具可能已改变，需要重新查询和人工确认。

ACK中 `result=0` 仅表示独立Query Actual Level已匹配目标，`result=1` 表示拒绝、传输失败或未确认。读回确认后另发 `devices/telemetry`，包含 `short_address` 与 `actual_level_raw`，周期完整遥测继续运行。场景渐变或亮度被设备最小/最大值限制时，可能无法在回读窗口匹配，连接器不会据此报成功。

当前控制仅接受绑定短地址，拒绝外部指定地址和未知参数。保留消息、重复message_id、未授权接入点、过期绑定、越界亮度或场景均不执行。控制请求按连接器串行处理，10秒总时限，单灯最多20次回读、间隔100ms。失败不会自动重发写操作。

控制编码依据[Microchip DALI命令说明](https://onlinedocs.microchip.com/oxy/GUID-0CDBB4BA-5972-4F58-98B2-3F0408F3E10B-en-US-1/GUID-DA5EBBA5-6A56-4135-AF78-FB1F780EF475.html)与[Crestron DIN-DALI-2公开命令表](https://www.crestron.com/getmedia/d66bfe27-dd33-44a8-a7b0-c6599a58ff4d/mg_pg_din-dali-2)。OFF为0x00、RECALL MAX LEVEL为0x05、GO TO SCENE为0x10加场景号，DAPC使用地址选择位0。代码独立实现，新增内容沿用MIT授权记录。

## 本轮控制代码许可

原Apache-2.0范围保持不变，见LICENSE、LICENSE_SCOPE.md与PROVENANCE.md。新增control.go以其SPDX声明使用MIT，完整文本见licenses/first-party-additions-MIT.txt；原有查询新增授权与第三方许可分别保留。
