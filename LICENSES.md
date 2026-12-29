# DALI-2 连接器许可与上游核对

## 本次新增内容

本次新增的组成员查询、场景只读查询及其测试代码按 MIT 许可提供。没有更改或覆盖连接器已有文件的许可声明，也没有把第三方实现或文档重新授权为 MIT。此文件只记录本次新增部分，不代表对整个目录或其既有内容作新的授权声明。

## 上游与依赖

| 项目 | 核对结果 | 用途及限制 |
| --- | --- | --- |
| [onitake/daliserver](https://github.com/onitake/daliserver) | 2026-12-29 查询到 HEAD `6dce5c28e3480a7dd5f7594e5a3b4042ceaac937`。仓库 LICENSE 声明 BSD-2-Clause。README 写明协议 v2、4 字节帧，默认 TCP 端口 55825，硬件目标为 Tridonic DALI USB。README 另指出 `m4/` 宏有单独许可，本连接器未使用或复制该目录内容。 | 运行时桥接。协议本身用来发送 DALI 查询。服务端无认证/加密时只能置于受控网络。 |
| [sde1000/python-dali](https://github.com/sde1000/python-dali) | README 当前内容要求 Python 3.10+，称部分模块属实验性且 API 可能变化，并声明 LGPL-3.0-or-later。上游文档引用 IEC 62386-102:2014，覆盖范围不等于完整标准。核查时 GitHub 文档可读取；本环境的 `git ls-remote` 两次遇到 TLS 错误，因此未记录其精确 HEAD。 | 仅对照公开功能名称和查询语义。没有复制其代码、说明、样例或测试，也没有加入运行时依赖。 |
| IEC 62386-102 | 场景查询 `QUERY SCENE LEVEL` 为 `0xB0` 至 `0xBF`，组查询分为 `QUERY GROUPS 0-7` `0xC0` 和 `QUERY GROUPS 8-15` `0xC1`。未设置场景的返回值 `0xFF` 按 MASK 处理。 | 仅实现只读查询。标准全文及适用版本仍需按项目合规流程取得和核实。 |

本连接器 Go 直接依赖 ThingsPanel Device Connector SDK `v1.1.0` 与 Eclipse Paho MQTT `v1.5.0`，传递依赖及已知许可见 `README.zh-CN.md`。SDK 的官方 Apache-2.0 追溯授权覆盖 v1.1.0，见 `licenses/device-connector-sdk-go/`。

本次新增查询部分的 MIT 完整文本见 `licenses/first-party-additions-MIT.txt`。既有 Apache-2.0 授权及第三方范围保持不变。
