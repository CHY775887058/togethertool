# TogetherTool 设计文档

> 无服务器、点对点、端到端加密的跨设备文件传输工具

## 1. 概述

TogetherTool 是一个桌面应用，用于两台设备之间互传文件和文件夹。每个运行 TogetherTool 的用户既是服务器也是客户端——分享文件时充当服务器等待连接，接收文件时充当客户端主动连接。

### 1.1 核心设计原则

- **无服务器**：不依赖任何中心服务器，数据不经第三方
- **连接卡驱动**：所有连接通过"连接卡"建立，不做自动发现，避免局域网多组用户混乱
- **用户即服务器**：每个用户的应用启动时自动监听端口，分享文件时生成连接卡等待对方连接，接收文件时用对方的连接卡主动连接
- **单向发起，一键反向**：连接卡单向（分享方→接收方），建立连接后可一键反向共享
- **最优路径**：自动探测网络环境，局域网优先，互联网次之
- **端到端加密**：所有传输数据 ECDH 密钥协商 + AES-256-GCM 加密
- **大文件友好**：分片传输、断点续传、文件夹传输
- **连接测速**：传输前可测试连接速度，帮助用户判断传输质量

### 1.2 术语定义

| 术语 | 定义 |
|------|------|
| 分享方 | 生成连接卡的一方，此时充当服务器等待对方连接 |
| 接收方 | 使用连接卡连接的一方，此时充当客户端主动连接 |
| 连接卡 (Connection Card) | 分享方生成的编码文本，包含地址和加密信息，是唯一建立连接的方式 |
| 反向共享 (Reverse Share) | 接收方一键变为分享方，让原分享方也能下载自己的文件 |
| 分片 (Chunk) | 文件按固定大小切割后的数据块 |

**注意**：分享方和接收方不是固定的角色。每个用户运行同一个应用，同一应用同时具备服务器能力（监听端口）和客户端能力（发起连接）。用户 A 分享文件给 B 时 A 是分享方，B 反向共享时 B 变成分享方。

## 2. 架构

### 2.1 整体架构

```
┌──────────────────────────────────────────────────────────┐
│                    TogetherTool                           │
│                  (Wails 桌面应用)                          │
│                                                          │
│  ┌────────────────────────────────────────────────────┐  │
│  │         React + TypeScript + Tailwind CSS          │  │
│  │                    Web UI                          │  │
│  └──────────────────────┬─────────────────────────────┘  │
│                         │ Wails Bindings                  │
│  ┌──────────────────────▼─────────────────────────────┐  │
│  │                   Go Core                          │  │
│  │                                                    │  │
│  │  ┌──────────────────────────────────────────────┐  │  │
│  │  │ Network Probe                                │  │  │
│  │  │  - STUN 探测公网IP/NAT类型                    │  │  │
│  │  │  - UPnP/PCP 端口映射                          │  │  │
│  │  │  - 网卡地址枚举                               │  │  │
│  │  ├──────────────────────────────────────────────┤  │  │
│  │  │ Connection Card Manager                      │  │  │
│  │  │  - 生成/解析/验证连接卡                        │  │  │
│  │  │  - Ed25519 签名/验签                          │  │  │
│  │  ├──────────────────────────────────────────────┤  │  │
│  │  │ Transport Layer                              │  │  │
│  │  │  - TCP Listener/Dialer  (局域网首选)          │  │  │
│  │  │  - QUIC Listener/Dialer (互联网首选)          │  │  │
│  │  ├──────────────────────────────────────────────┤  │  │
│  │  │ Session Manager                              │  │  │
│  │  │  - 加密通道管理                               │  │  │
│  │  │  - 消息收发                                   │  │  │
│  │  │  - 心跳保活                                   │  │  │
│  │  ├──────────────────────────────────────────────┤  │  │
│  │  │ Transfer Manager                             │  │  │
│  │  │  - 文件/文件夹清单                            │  │  │
│  │  │  - 分片传输 (64KB)                            │  │  │
│  │  │  - 断点续传                                   │  │  │
│  │  │  - 哈希校验                                   │  │  │
│  │  │  - 反向共享                                   │  │  │
│  │  │  - 连接测速                                   │  │  │
│  │  ├──────────────────────────────────────────────┤  │  │
│  │  │ Crypto Layer                                 │  │  │
│  │  │  - X25519 ECDH 密钥协商                      │  │  │
│  │  │  - AES-256-GCM 对称加密                      │  │  │
│  │  │  - Ed25519 签名                               │  │  │
│  │  └──────────────────────────────────────────────┘  │  │
│  └────────────────────────────────────────────────────┘  │
└──────────────────────────────────────────────────────────┘
```

### 2.2 技术栈

| 组件 | 技术 | 版本 | 说明 |
|------|------|------|------|
| 桌面框架 | Wails | v2 | Go + Web 前端，单二进制输出 |
| 前端 | React + TypeScript + Tailwind CSS | React 18, Tailwind 3 | 现代 UI |
| 局域网传输 | TCP | Go `net` 标准库 | 延迟最低，局域网首选 |
| 互联网传输 | QUIC | `quic-go` | 多路复用，内置 TLS 1.3，NAT 友好 |
| 加密原语 | `cloudflare/circl` | latest | X25519 ECDH + Ed25519 签名 |
| 对称加密 | `crypto/aes` + `crypto/cipher` | Go 标准库 | AES-256-GCM |
| STUN | 公共 STUN 服务器 | - | 探测公网 IP 和 NAT 类型 |
| UPnP | `ffgryz/go-upnp` | latest | 自动端口映射 |
| 哈希 | `crypto/sha256` + `hash/crc32` | Go 标准库 | 文件校验 |
| 压缩 | `klauspost/compress/zstd` | latest | 连接卡压缩 |
| 编码 | Base58 (自实现) | - | 连接卡编码 |
| 状态存储 | SQLite | `mattn/go-sqlite3` | 传输进度持久化 |
| 打包 | Wails build | - | 单可执行文件，开即用 |

### 2.3 默认端口

| 用途 | 端口 | 说明 |
|------|------|------|
| TCP 监听 | 9527 | 默认监听端口，可通过 UI 修改 |
| QUIC 监听 | 9527 | 与 TCP 同端口（QUIC 基于 UDP，不冲突） |
| UPnP 映射 | 9527 | 映射到路由器的公网端口 |

启动时若 9527 被占用，自动尝试 9528-9537，取首个可用端口。

**重要**：每个用户启动应用时都会自动绑定并监听端口，无论当前是分享方还是接收方。这确保了反向共享时对方可以直接连接回来，无需临时启动监听。

## 3. 连接卡（Connection Card）

连接卡是 TogetherTool 的核心概念，是唯一建立连接的方式。不做任何自动发现。

### 3.1 设计原则

- **单向**：分享方生成，接收方使用。分享方等待连接，接收方主动连接
- **自包含**：包含接收方建立连接所需的全部信息（地址、加密公钥、签名）
- **安全**：Ed25519 签名防篡改，ECDH 公钥用于密钥协商
- **可分享**：编码为短文本，可通过微信/电话/QR码等任意方式传递
- **永不过期**：连接卡只要分享方在线就始终有效，直到分享方主动取消共享或关闭应用

### 3.2 连接卡二进制结构

```go
// 连接卡协议版本
const CardVersion uint8 = 1

// NAT 类型枚举
const (
    NATPublic         uint8 = 0 // 公网IP，无NAT
    NATFullCone       uint8 = 1 // Full Cone NAT
    NATAddrRestricted uint8 = 2 // Address-Restricted Cone NAT
    NATPortRestricted uint8 = 3 // Port-Restricted Cone NAT
    NATSymmetric      uint8 = 4 // Symmetric NAT
    NATUnknown        uint8 = 5 // 未知（STUN探测失败）
)

// 传输协议位图
const (
    ProtoTCP  uint8 = 0x01 // bit0: TCP
    ProtoQUIC uint8 = 0x02 // bit1: QUIC
)

type ConnectionCard struct {
    // === 头部 ===
    Version    uint8  // 协议版本，固定为 1
    DeviceName string // UTF-8 设备名称，最长 32 字节

    // === 网络地址 ===
    ListenPort uint16   // 监听端口
    LANAddrs   []string // 局域网地址列表（仅 IP，端口用 ListenPort）
    // 示例: ["192.168.1.105", "10.0.0.5"]
    // 最多 4 个，每个最长 45 字节（IPv6 最长）

    PublicAddr string // 公网 IP（空字符串=无公网可达）
    // 示例: "203.0.113.42"

    NATType  uint8  // NAT 类型枚举
    UPnPPort uint16 // UPnP 映射的公网端口（0=未映射）

    // === 传输能力 ===
    Protocols uint8 // 协议位图: ProtoTCP | ProtoQUIC

    // === QUIC TLS ===
    TLSFingerprint [4]byte // QUIC 自签名证书公钥的 SHA-256 前 4 字节

    // === 加密 ===
    PublicKey [32]byte // X25519 ECDH 长期公钥（应用首次启动时生成，持久化存储）
    Signature [64]byte // Ed25519 签名，覆盖 Version 到 PublicKey 的所有字段
}
```

**签名范围**：Ed25519 签名覆盖 `Version` 到 `PublicKey`（含）的所有字段的二进制序列化结果，不包含 `Signature` 本身。

### 3.3 连接卡编码格式

连接卡编码为人类可读的短文本，流程如下：

```
ConnectionCard 结构体
  │
  ├─ 1. 二进制序列化（自定义紧凑格式，见 3.4）
  │     约 140-230 字节
  │
  ├─ 2. Zstd 压缩 (level 3)
  │     约 110-180 字节
  │
  ├─ 3. Base58 编码 (Bitcoin 字母表)
  │     约 150-240 字符
  │
  └─ 4. 格式化：每 5 字符插入连字符
        示例: 7XK3M-9QR4F-2B8N1-DP5HJ-6WTA3-YECA9-KSU7M-V2LRX-B4FQ8
```

最终约 45-50 个字符（含连字符），可通过微信/电话/口述传递。

### 3.4 二进制序列化格式

```
Offset  Size    Field
0       1       Version
1       1       DeviceNameLen (0-32)
2       N       DeviceName (UTF-8)
2+N     2       ListenPort (big-endian uint16)
4+N     1       LANAddrsCount (0-4)
5+N     [...]   LANAddrs: 每项 [1字节长度 + IP字符串]
?       1       PublicAddrLen (0-45)
?       M       PublicAddr (UTF-8)
?       1       NATType
?       2       UPnPPort (big-endian uint16)
?       1       Protocols
?       4       TLSFingerprint
?       32      PublicKey
?       64      Signature
```

所有多字节整数使用大端序（big-endian）。字符串为原始 UTF-8 字节，前缀 1 字节长度。

### 3.5 连接卡生命周期

```
分享方 (A)                               接收方 (B)
    │                                       │
    ├─ 1. 启动应用，自动探测网络              │
    ├─ 2. 自动启动 TCP+QUIC 监听             │
    ├─ 3. 选择"分享文件"                     │
    ├─ 4. 展示连接卡文本 + QR码              │
    │   (连接卡一直有效，直到A取消或关闭应用)   │
    │                                       │
    │  ══════ 用户通过任意渠道分享 ══════►     │
    │                                       ├─ 5. 选择"接收文件"
    │                                       ├─ 6. 输入/扫描连接卡
    │                                       ├─ 7. 解码并解析
    │                                       ├─ 8. 验证 Ed25519 签名
    │                                       ├─ 9. 按优先级尝试连接
    │                                       │    (见 4.3)
    │  ◄════════ TCP/QUIC 连接 ═════════     │
    │                                       │
    ├─ 10. 连接握手，交换 ECDH 公钥           ├─ 10. 连接握手
    ├─ 11. 双方完成 ECDH 密钥协商             ├─ 11. 双方完成密钥协商
    │                                       │
    ├─ 12. 加密通道建立完成                   ├─ 12. 加密通道建立完成
    │                                       │
    │  ══════ 可测速或传输文件 ══════         │
    │                                       │
    │  (A 取消共享或关闭应用 → 连接卡失效)     │
```

**连接卡失效条件**：
- 分享方关闭应用
- 分享方点击"取消共享"
- 分享方网络断开（接收方连不上自然失效）

**连接卡不会过期**：没有时间限制，只要分享方在线且未取消就始终有效。

## 4. 网络探测与连接建立

### 4.1 启动时探测流程

应用启动时自动执行以下探测，结果决定连接卡内容和 UI 状态提示：

```
App 启动
  │
  ├─ 1. 枚举本机所有网卡地址
  │     → 获取所有 IPv4/IPv6 地址
  │     → 过滤掉: 回环地址 (127.x, ::1)、链路本地 (169.254.x, fe80::)
  │     → 结果存入 LANAddrs
  │
  ├─ 2. 绑定并监听端口
  │     → 尝试绑定 9527 端口 (TCP + UDP)
  │     → 若被占用，依次尝试 9528-9537
  │     → 记录实际监听端口到 ListenPort
  │
  ├─ 3. STUN 探测（并行探测多个服务器）
  │     → STUN 服务器列表:
  │       - stun.l.google.com:19302
  │       - stun1.l.google.com:19302
  │       - stun.cloudflare.com:3478
  │       - stun.miwifi.com:3478
  │     → 发送 RFC 5389 Binding Request
  │     → 从 XOR-MAPPED-ADDRESS 提取公网 IP:Port
  │     → 通过 RFC 3489 兼容方法判断 NAT 类型:
  │       ├─ NATPublic (0)        → 公网IP，无NAT
  │       ├─ NATFullCone (1)      → 可被任意外网直连
  │       ├─ NATAddrRestricted (2) → 打洞后可连
  │       ├─ NATPortRestricted (3) → 打洞可能成功
  │       ├─ NATSymmetric (4)     → 无法打洞
  │       └─ NATUnknown (5)       → STUN 全部超时
  │     → 结果存入 PublicAddr 和 NATType
  │
  ├─ 4. UPnP/PCP 端口映射
  │     → 搜索局域网内的 IGD 设备 (Internet Gateway Device)
  │     → 请求映射: 内部端口 ListenPort → 外部端口 (优先同端口)
  │     → 映射描述: "TogetherTool"
  │     → 映射租期: 7200 秒 (2小时，定期续约)
  │     → 成功: 记录外部端口到 UPnPPort
  │     → 失败: UPnPPort = 0，静默降级
  │
  └─ 5. 生成网络状态报告，更新 UI
        ├─ 🟢 "可向任意网络传输"
        │     条件: NATType ∈ {0,1,2} 或 UPnPPort > 0
        │
        ├─ 🟡 "可向大部分网络传输"
        │     条件: NATType == 3 且 UPnPPort == 0
        │
        └─ 🔴 "仅局域网内可传输"
              条件: NATType ∈ {4,5} 且 UPnPPort == 0
```

### 4.2 NAT 类型与连接能力矩阵

| 分享方 NAT | 接收方 NAT | 直连结果 | 连接方式 |
|-----------|-----------|---------|---------|
| Public/FullCone | 任意 | ✅ 必成功 | 接收方直连分享方公网地址 |
| AddrRestricted | 任意 | ✅ 必成功 | 接收方先发探测包打洞，再连分享方 |
| PortRestricted | PortRestricted | ⚠️ 可能 | 双方同时打洞，约 80% 成功率 |
| PortRestricted | Symmetric | ❌ 失败 | 无法直连 |
| Symmetric | 任意(非局域网) | ❌ 失败 | 仅局域网可用 |
| 任意 + UPnP | 任意 | ✅ 必成功 | 通过 UPnP 映射端口直连 |
| 同一局域网 | 任意 | ✅ 必成功 | 局域网直连，不受 NAT 限制 |

### 4.3 连接建立优先级

接收方解析连接卡后，**并行**尝试所有可用地址，首个成功的连接被采用：

```
并行尝试（同时发起，3秒超时）:
  │
  ├─ 尝试1: 局域网 TCP
  │   对每个 LANAddrs 中的 IP:ListenPort 发起 TCP 连接
  │
  ├─ 尝试2: 局域网 QUIC
  │   对每个 LANAddrs 中的 IP:ListenPort 发起 QUIC 连接
  │
  ├─ 尝试3: 公网 TCP (UPnP)
  │   若 UPnPPort > 0: 连接 PublicAddr:UPnPPort (TCP)
  │
  ├─ 尝试4: 公网 QUIC (UPnP)
  │   若 UPnPPort > 0: 连接 PublicAddr:UPnPPort (QUIC)
  │
  └─ 尝试5: 公网 TCP (STUN 端口)
      若 NATType ∈ {0,1,2}: 连接 PublicAddr:ListenPort (TCP)

首个成功的连接 → 采用
其余连接 → 立即关闭
全部失败 → UI 提示错误原因
```

**选择优先级**：当多个连接同时成功时，按 TCP(局域网) > QUIC(局域网) > TCP(公网) > QUIC(公网) 优先级选择。

### 4.4 连接握手协议

TCP/QUIC 连接建立后，进行明文握手交换 ECDH 公钥，然后升级为加密通道：

```
接收方                                    分享方
  │                                          │
  ├─ ─ ─ HELLO ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ►│
  │  {                                      │
  │    version: 1,                          │
  │    card_fingerprint: SHA256(连接卡)[:4],│  ← 验证连接卡完整性
  │    public_key: [32字节 X25519 公钥]      │  ← 接收方的长期公钥
  │  }                                      │
  │                                          │
  │◄─ ─ ─ WELCOME ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ │
  │  {                                      │
  │    version: 1,                          │
  │    status: "ok",                        │
  │    public_key: [32字节 X25519 公钥]      │  ← 分享方的长期公钥
  │    session_id: [16字节随机]              │
  │  }                                      │
  │                                          │
  │  ══════ 双方计算共享密钥 ══════          │
  │  shared_secret = X25519(自己的私钥, 对方公钥)│
  │  encryption_key = HKDF-SHA256(           │
  │    shared_secret,                        │
  │    info="TogetherTool-v1",               │
  │    salt=session_id,                      │
  │    length=32                             │
  │  )                                       │
  │                                          │
  ├─ ─ ─ ENCRYPTED_READY ─ ─ ─ ─ ─ ─ ─ ─►│
  │  (AES-256-GCM 加密)                     │
  │  { type: "ready" }                      │
  │                                          │
  │◄─ ─ ─ ENCRYPTED_ACK ─ ─ ─ ─ ─ ─ ─ ─ │
  │  (AES-256-GCM 加密)                     │
  │  { type: "ack" }                        │
  │                                          │
  │  ══════ 加密通道已建立 ══════            │
```

**card_fingerprint 的作用**：分享方收到 HELLO 后，将 `card_fingerprint` 与自己当前活跃连接卡的 SHA-256 前 4 字节比对。如果不匹配，说明接收方使用的连接卡不是当前有效的（可能是旧的或被篡改的），分享方回复 `WELCOME {status: "card_not_found"}`。

**握手失败处理**：
- `card_fingerprint` 不匹配 → 分享方回复 `WELCOME {status: "card_not_found"}`，接收方提示连接卡无效
- 版本不匹配 → 分享方回复 `WELCOME {status: "version_mismatch"}`，接收方提示版本不兼容
- 3 秒内未收到 WELCOME → 连接超时，尝试下一个地址

### 4.5 QUIC TLS 处理

QUIC 强制要求 TLS。由于没有 CA 签发的证书，采用自签名证书 + 公钥指纹验证方案：

1. 应用首次启动时生成自签名 TLS 证书（ECDSA P-256），持久化存储
2. 证书公钥的 SHA-256 哈希前 4 字节作为 `TLSFingerprint` 编码进连接卡
3. 接收方连接 QUIC 时，跳过系统 CA 验证，改为比对 `TLSFingerprint`
4. 指纹不匹配则拒绝连接

## 5. 传输协议

### 5.1 消息格式

加密通道建立后，所有消息使用以下统一格式。**消息长度和消息类型在加密层之外**，消息体在加密层之内：

```
传输格式（线上字节流）:
┌──────────────────────────────────────────────────────────┐
│ [4字节 总长度] [2字节 消息类型] [16字节 GCM tag] [密文]   │
│                                                          │
│ 总长度 = 2(消息类型) + 16(tag) + len(密文)                │
│ 消息类型: 明文传输，用于消息分发                           │
│ 密文 = AES-256-GCM(明文消息体, key, nonce, aad=消息类型)  │
│ Nonce: 12字节 = session_id[:4] + 8字节递增计数器          │
│   发送方向: 偶数计数器 (0, 2, 4, ...)                     │
│   接收方向: 奇数计数器 (1, 3, 5, ...)                     │
└──────────────────────────────────────────────────────────┘
```

**为什么消息类型在加密层外**：接收方需要根据消息类型分发给不同的处理逻辑（文件传输、测速、心跳等），在加密层外可以高效分发，消息体仍然受加密保护。

### 5.2 消息类型定义

```go
const (
    MsgHandshake       uint16 = 0x0001 // 握手（已在 4.4 定义，加密后不再使用）
    MsgReady           uint16 = 0x0002 // 加密通道就绪确认
    MsgHeartbeat       uint16 = 0x0003 // 心跳，每 15 秒发送一次
    MsgHeartbeatAck    uint16 = 0x0004 // 心跳回复

    // 文件传输
    MsgTransferOffer   uint16 = 0x0100 // 分享方发送文件/文件夹清单
    MsgTransferAccept  uint16 = 0x0101 // 接收方接受传输（可选择性接受部分文件）
    MsgTransferReject  uint16 = 0x0102 // 接收方拒绝传输
    MsgChunkData       uint16 = 0x0103 // 分片数据
    MsgChunkAck        uint16 = 0x0104 // 分片确认（批量）
    MsgTransferComplete uint16 = 0x0105 // 单文件传输完成
    MsgTransferVerify  uint16 = 0x0106 // 整文件 SHA-256 校验结果
    MsgTransferCancel  uint16 = 0x0107 // 取消传输

    // 断点续传
    MsgResumeRequest   uint16 = 0x0200 // 请求续传，包含已接收分片位图
    MsgResumeAccept    uint16 = 0x0201 // 同意续传

    // 反向共享
    MsgReverseOffer    uint16 = 0x0300 // 接收方请求反向共享
    MsgReverseAccept   uint16 = 0x0301 // 分享方接受反向共享
    MsgReverseReject   uint16 = 0x0302 // 分享方拒绝反向共享

    // 连接测速
    MsgSpeedTestRequest  uint16 = 0x0400 // 请求测速
    MsgSpeedTestAccept   uint16 = 0x0401 // 同意测速
    MsgSpeedTestData     uint16 = 0x0402 // 测速数据块
    MsgSpeedTestResult   uint16 = 0x0403 // 测速结果
)
```

### 5.3 文件/文件夹清单（TransferOffer）

分享方选择文件或文件夹后，发送 `MsgTransferOffer`：

```go
type TransferOffer struct {
    TransferID string     // 传输唯一ID (UUID v4)
    TotalSize  int64      // 所有文件总大小
    TotalFiles int32      // 文件总数（不含空目录）
    ChunkSize  int32      // 分片大小（默认 65536 = 64KB）
    Files      []FileItem // 文件列表
}

type FileItem struct {
    FileIndex    int32  // 文件序号（0起始）
    RelativePath string // 相对路径，保留目录结构
    // 单文件传输: "report.pdf"
    // 文件夹传输: "project/src/main.go"
    Size         int64  // 文件大小（字节），目录为 0
    SHA256       string // 十六进制 SHA-256 哈希（64字符），目录为空
    ChunkCount   int32  // 分片总数，目录为 0
    IsDir        bool   // 是否为目录
}
```

**文件夹传输规则**：
- 递归遍历文件夹，所有文件和空目录都包含在 `Files` 中
- `RelativePath` 以文件夹名为根，如 `myproject/src/main.go`
- 空目录: `IsDir=true`, `Size=0`, `SHA256=""`, `ChunkCount=0`
- 符号链接: 跳过不传输
- 隐藏文件: 正常传输（以 `.` 开头的文件/目录）

### 5.4 接收方接受传输（TransferAccept）

接收方收到 `TransferOffer` 后，UI 展示文件清单，用户可全选或部分选择：

```go
type TransferAccept struct {
    TransferID     string  // 对应的 TransferID
    AcceptedFiles  []int32 // 接受的 FileIndex 列表
    // 空列表 = 全部接受
    DownloadDir    string  // 下载目标目录的绝对路径
}
```

### 5.5 分片传输

```
分享方                                         接收方
  │                                              │
  ├─ MsgTransferOffer ──────────────────────────►│
  │                                              ├─ UI 展示清单，用户确认
  │◄────────────────────── MsgTransferAccept ────│
  │                                              │
  │  ══════ 开始分片传输 ══════                   │
  │                                              │
  │  对每个 AcceptedFile:                         │
  │    对每个 Chunk (0..ChunkCount-1):            │
  │      读取文件 offset = chunkIndex * chunkSize │
  │      读取长度 = min(chunkSize, remaining)     │
  │      计算 CRC32                              │
  │                                              │
  ├─ MsgChunkData ──────────────────────────────►│
  │  {                                          │
  │    transfer_id: "...",                      │
  │    file_index: 0,                           │
  │    chunk_index: 42,                         │
  │    data: [二进制数据],                        │
  │    crc32: 0xABCD1234                        │
  │  }                                          │
  │                                              ├─ CRC32 校验
  │                                              ├─ 写入临时文件
  │                                              ├─ 更新进度到 SQLite
  │                                              │
  │    每 64 个分片:                              │
  │◄────────────────── MsgChunkAck ──────────────│
  │  {                                          │
  │    transfer_id: "...",                      │
  │    file_index: 0,                           │
  │    last_chunk: 105,  // 最后确认的分片序号    │
  │    received_count: 106  // 已确认总分片数     │
  │  }                                          │
  │                                              │
  │  ══════ 单文件传输完成 ══════                 │
  │                                              │
  ├─ MsgTransferComplete ───────────────────────►│
  │  { transfer_id, file_index, sha256 }        │
  │                                              ├─ 整文件 SHA-256 校验
  │                                              ├─ 校验通过: 重命名临时文件为最终文件
  │                                              ├─ 校验失败: 请求重传
  │◄────────────────── MsgTransferVerify ────────│
  │  { transfer_id, file_index, verified: true }│
  │                                              │
  │  ══════ 下一个文件 ══════                     │
```

**分片细节**：
- 默认分片大小: 64KB (65536 字节)
- 最后一个分片可能不足 64KB
- 流控: 发送方维护 `in_flight_chunks` 计数器，未确认分片超过 128 个时暂停发送
- 重传超时: 发送方发出分片后 5 秒未收到包含该分片序号的 ACK，重传该分片
- 临时文件: 下载到 `DownloadDir/.togethertool_tmp/` 目录，校验通过后移到目标路径
- 文件夹重建: 接收方按 `RelativePath` 创建目录结构，再写入文件

### 5.6 断点续传

**进度持久化**：接收方每接收一个分片，将进度写入 SQLite：

```sql
CREATE TABLE IF NOT EXISTS transfer_progress (
    transfer_id  TEXT NOT NULL,
    file_index   INTEGER NOT NULL,
    chunk_bitmap BLOB NOT NULL,    -- 位图，每 bit 对应一个分片，1=已接收
    file_sha256  TEXT NOT NULL,    -- 原始文件 SHA-256，用于验证文件未变
    download_dir TEXT NOT NULL,    -- 下载目录
    created_at   INTEGER NOT NULL, -- 创建时间
    PRIMARY KEY (transfer_id, file_index)
);
```

**续传流程**：

```
连接中断 → 接收方重新输入连接卡 → 连接建立 → 加密通道就绪

接收方                                    分享方
  │                                          │
  ├─ MsgResumeRequest ──────────────────────►│
  │  {                                      │
  │    transfer_id: "原传输ID",              │
  │    file_index: 0,                       │
  │    chunk_bitmap: [位图数据],             │
  │    file_sha256: "原文件哈希"             │
  │  }                                      │
  │                                          ├─ 验证 transfer_id 存在
  │                                          ├─ 验证 file_sha256 未变
  │                                          │  (文件可能已修改，则拒绝续传)
  │◄────────────────── MsgResumeAccept ──────│
  │  { transfer_id, file_index,             │
  │    next_chunk_index: 106 }              │
  │                                          │
  │  ══════ 从 chunk 106 继续传输 ══════     │
```

**续传条件**：
- 分享方仍在线且未取消共享
- 原文件未修改（SHA-256 不变）
- 临时文件仍存在

不满足条件时，作为全新传输开始。

### 5.7 传输状态机

```
                    ┌──────────────────────────────┐
                    │                              │
                    ▼                              │
  IDLE ──offer──► OFFERED ──accept──► TRANSFERRING ──complete──► COMPLETED
                     │                   │                              │
                   reject             cancel                         verify
                     │                   │                             fail
                     ▼                   ▼                              │
                   CANCELLED         CANCELLED                    RETRY ──►
                                       │
                                    disconnect
                                       │
                                       ▼
                                    PAUSED ──resume──► TRANSFERRING
```

## 6. 连接测速

### 6.1 设计目标

在传输文件之前，用户可以测试与对方的连接速度，包括下载速度、上传速度和延迟。帮助用户判断当前网络质量，预估传输时间。

### 6.2 测速原理

测速通过在加密通道中传输固定大小的随机数据块来测量实际吞吐量，使用与文件传输相同的分片和加密机制，确保测速结果反映真实传输性能。

### 6.3 测速流程

```
接收方 (发起方)                           分享方 (响应方)
  │                                          │
  ├─ MsgSpeedTestRequest ───────────────────►│
  │  {                                      │
  │    direction: "download",               │
  │    duration_ms: 5000,                   │
  │    chunk_size: 65536                    │
  │  }                                      │
  │                                          ├─ UI 弹窗: "对方请求测速"
  │                                          │  [接受] [拒绝]
  │◄────────────────── MsgSpeedTestAccept ──│
  │  { accepted: true }                     │
  │                                          │
  │  ══════ 下载测速 (分享方→接收方) ══════   │
  │                                          │
  │     分享方连续发送随机数据块:              │
  │◄── MsgSpeedTestData ────────────────────│
  │◄── MsgSpeedTestData ────────────────────│
  │◄── MsgSpeedTestData ────────────────────│
  │  ... (持续 duration_ms 毫秒)             │
  │                                          │
  │  接收方记录:                              │
  │  - 收到的总字节数                         │
  │  - 每个数据块的发送/接收时间戳            │
  │  - 计算延迟 (单次往返时间 / 2)            │
  │                                          │
  │◄────────────────── MsgSpeedTestResult ──│
  │  {                                      │
  │    direction: "download",               │
  │    total_bytes: 52428800,               │
  │    duration_ms: 5012,                   │
  │    speed_bps: 10462321,                 │
  │    latency_ms: 3,                       │
  │    jitter_ms: 1                         │
  │  }                                      │
  │                                          │
  │  ══════ 上传测速 (接收方→分享方) ══════   │
  │  (流程相同，方向互换)                     │
  │                                          │
  │  ══════ 双方显示测速结果 ══════           │
```

### 6.4 测速参数

| 参数 | 默认值 | 说明 |
|------|--------|------|
| duration_ms | 5000 | 单方向测速持续时间（毫秒） |
| chunk_size | 65536 | 测速数据块大小，与文件分片大小一致 |
| direction | "both" | 测速方向: "download"(下载)、"upload"(上传)、"both"(双向) |

### 6.5 测速消息定义

```go
type SpeedTestRequest struct {
    Direction  string // "download", "upload", "both"
    DurationMs int32  // 单方向持续时间（毫秒），默认 5000
    ChunkSize  int32  // 数据块大小，默认 65536
}

type SpeedTestAccept struct {
    Accepted bool // 是否接受测速
}

type SpeedTestData struct {
    Sequence   int32  // 数据块序号（0起始）
    SendTimeNs int64  // 发送方纳秒时间戳，用于计算延迟
    Data       []byte // 随机数据，长度 = ChunkSize
}

type SpeedTestResult struct {
    Direction  string // "download" 或 "upload"
    TotalBytes int64  // 传输的总字节数
    DurationMs int64  // 实际持续时间（毫秒）
    SpeedBps   int64  // 速度（字节/秒）
    LatencyMs  float64 // 平均延迟（毫秒）
    JitterMs   float64 // 延迟抖动（毫秒，标准差）
}
```

### 6.6 测速结果计算

- **速度** = `total_bytes / (duration_ms / 1000)`，单位 字节/秒
- **延迟** = 每个数据块的 `(receive_time - send_time) / 2` 的平均值，单位 毫秒
- **抖动** = 延迟的标准差，单位 毫秒
- UI 显示时转换为人类可读单位: 速度用 MB/s 或 KB/s，延迟用 ms

### 6.7 测速规则

- 任意一方均可发起测速，不限于分享方或接收方
- 对方需确认后才执行测速，避免未经同意占用带宽
- 测速数据使用随机填充，不读取磁盘文件，不影响磁盘 I/O
- 测速期间如果正在传输文件，测速数据与文件数据共享带宽，结果反映真实可用带宽
- 测速完成后双方均显示结果

## 7. 反向共享

### 7.1 设计目标

连接卡是单向的（分享方→接收方），但实际使用中双方经常需要互传文件。反向共享允许接收方一键变为分享方，让原分享方也能下载自己的文件。

### 7.2 反向共享流程

```
阶段1：初始连接（A 是分享方，B 是接收方）

  A 生成连接卡 → B 输入连接卡 → B 连接 A → A 发文件给 B

阶段2：一键反向共享

  B 点击"反向共享"按钮
    │
    ├─ 1. B 已在启动时启动了 TCP+QUIC 监听
    │     B 复用启动时的网络探测结果
    │
    ├─ 2. B 在已建立的加密通道中发送 MsgReverseOffer
    │     包含 B 的网络地址、ECDH 公钥、签名
    │
    ├─ 3. A 收到 MsgReverseOffer，UI 弹窗:
    │     "B-PC 请求反向共享，是否接受？"
    │     [接受] [拒绝]
    │
    ├─ 4a. A 点击"接受" → 发送 MsgReverseAccept
    │     A 使用 ReverseOffer 中的地址信息，主动连接 B
    │     连接握手流程与 4.4 相同（角色互换：A 变成接收方，B 变成分享方）
    │     A 和 B 之间建立第二条加密通道
    │
    ├─ 4b. A 点击"拒绝" → 发送 MsgReverseReject
    │     B 收到后 UI 提示"对方拒绝了反向共享"
    │
    └─ 5. 反向连接建立后，A 可浏览和下载 B 的文件
         B 在反向连接中充当分享方角色
```

### 7.3 反向共享消息

```go
type ReverseOffer struct {
    // 网络地址（复用 B 启动时的探测结果）
    ListenPort uint16
    LANAddrs   []string // B 的局域网 IP 列表
    PublicAddr string   // B 的公网 IP
    NATType    uint8    // B 的 NAT 类型
    UPnPPort   uint16   // B 的 UPnP 映射端口
    Protocols  uint8    // B 支持的协议

    // 加密（使用 B 的长期公钥，与正向通道独立协商）
    PublicKey      [32]byte // B 的 X25519 ECDH 长期公钥
    TLSFingerprint [4]byte  // B 的 QUIC TLS 证书指纹
    Signature      [64]byte // B 的 Ed25519 签名
}
```

### 7.4 反向共享的关键规则

- **复用已有通道**：`MsgReverseOffer` 通过已建立的加密通道发送，无需额外信令
- **A 自动连接**：A 接受后，使用 `ReverseOffer` 中的地址自动连接 B，无需手动输入
- **双向并行**：正向和反向连接可同时存在，互不影响，各自独立加密通道
- **角色互换**：反向共享时，原接收方 B 变成分享方，原分享方 A 变成接收方
- **永不过期**：反向共享同样没有时间限制，只要 B 在线且未取消就有效

## 8. 加密设计

### 8.1 密钥体系

```
┌─────────────────────────────────────────────────────────┐
│                    密钥体系                              │
│                                                         │
│  长期密钥 (应用首次启动时生成，持久化到本地文件):          │
│  ├── X25519 ECDH 密钥对                                │
│  │   用途: 与对方的公钥协商出共享密钥                     │
│  │   生命周期: 永久（除非用户重置）                       │
│  │   存储: %APPDATA%/TogetherTool/keys/ecdh.key         │
│  │                                                      │
│  ├── Ed25519 签名密钥对                                 │
│  │   用途: 签名连接卡、反向共享令牌                       │
│  │   生命周期: 永久（除非用户重置）                       │
│  │   存储: %APPDATA%/TogetherTool/keys/ed25519.key      │
│  │                                                      │
│  └── QUIC TLS 自签名证书密钥对 (ECDSA P-256)            │
│      用途: QUIC 连接的 TLS 握手                         │
│      生命周期: 永久（除非用户重置）                       │
│      存储: %APPDATA%/TogetherTool/keys/tls.key          │
│                                                         │
│  会话密钥 (每次连接协商生成):                             │
│  └── AES-256-GCM 密钥                                   │
│      由双方长期 ECDH 公钥协商得出:                        │
│      shared_secret = X25519(自己私钥, 对方公钥)          │
│      encryption_key = HKDF-SHA256(                       │
│        ikm=shared_secret,                               │
│        salt=session_id,                                 │
│        info="TogetherTool-v1",                          │
│        length=32                                        │
│      )                                                  │
│      → 32 字节 AES-256-GCM 密钥                         │
│      生命周期: 单次连接                                  │
└─────────────────────────────────────────────────────────┘
```

**简化说明**：
- 每个用户只有一套长期密钥对，应用首次启动时生成，持久化存储
- 连接卡中的 `PublicKey` 就是用户的长期 X25519 公钥
- 每次连接通过不同的 `session_id` 派生出不同的 AES 密钥，保证不同会话的密钥不同
- 无需临时密钥对、无需密钥轮换、无需过期机制

### 8.2 传输加密细节

- **算法**: AES-256-GCM
- **密钥**: 32 字节，由 HKDF-SHA256 派生
- **Nonce**: 12 字节 = `session_id[:4]` + 8 字节大端递增计数器
  - 发送方向: 偶数计数器 (0, 2, 4, ...)
  - 接收方向: 奇数计数器 (1, 3, 5, ...)
  - 防止双方 nonce 冲突
- **AAD (Additional Authenticated Data)**: 消息类型 (2 字节大端 uint16)
- **计数器溢出保护**: 当计数器接近 2^63 时，主动断开并重新连接

### 8.3 连接卡签名

- 签名算法: Ed25519
- 签名范围: `Version` 到 `PublicKey`（含）的所有字段的二进制序列化
- 不签名字段: `Signature`
- 验证时机: 接收方解析连接卡后立即验证
- 验证失败: 拒绝连接，UI 提示"连接卡无效或已被篡改"

## 9. UI 设计

### 9.1 整体布局

应用为单窗口桌面应用，左侧为导航，右侧为内容区。

```
┌─────────────────────────────────────────────────────────────┐
│  TogetherTool                                        ─ □ ✕  │
├──────────┬──────────────────────────────────────────────────┤
│          │                                                  │
│  🌐 状态  │  ┌────────────────────────────────────────────┐ │
│  🟢 可传  │  │  网络状态                                   │ │
│          │  │  🟢 可向任意网络传输                          │ │
│  ──────  │  │  设备名: MyLaptop    监听端口: 9527          │ │
│  📤 分享  │  │  局域网: 192.168.1.105                      │ │
│  📥 接收  │  │  公网:   203.0.113.42 (UPnP)               │ │
│  ⚙ 设置  │  └────────────────────────────────────────────┘ │
│          │                                                  │
│          │  ─── 分享文件页面 ───                              │
│          │                                                  │
│          │  连接卡:                                          │
│          │  ┌────────────────────────────────────────────┐ │
│          │  │ 7XK3M-9QR4F-2B8N1-DP5HJ-6WTA3-YECA9      │ │
│          │  └────────────────────────────────────────────┘ │
│          │  [📋 复制] [📱 生成QR码] [❌ 取消共享]            │
│          │                                                  │
│          │  状态: 等待对方连接...                             │
│          │                                                  │
│          │  ─── 对方已连接 ───                               │
│          │                                                  │
│          │  已连接: B-PC                                     │
│          │  [⚡ 测速]                                        │
│          │                                                  │
│          │  [📄 选择文件] [📁 选择文件夹]                    │
│          │                                                  │
│          │  传输列表:                                        │
│          │  📁 project/   ━━━━━━━━░░  75%  1.2GB/1.6GB    │
│          │     📄 main.go ━━━━━━━━━━ 100% ✓                │
│          │     📄 utils.go ━━━━━━━░░░  67%  45KB/67KB      │
│          │  📄 report.pdf ━━━━━━━━━━ 100% ✓                │
│          │                                                  │
│          │  ┌────────────────────────────────────────────┐ │
│          │  │ 🔔 B-PC 请求反向共享    [接受] [拒绝]       │ │
│          │  └────────────────────────────────────────────┘ │
│          │                                                  │
└──────────┴──────────────────────────────────────────────────┘
```

### 9.2 测速结果 UI

```
┌─────────────────────────────────────────────────────────────┐
│  连接测速 - B-PC                                             │
├─────────────────────────────────────────────────────────────┤
│                                                             │
│  下载速度:  ████████████████░░░░  12.5 MB/s                │
│  上传速度:  ██████████████░░░░░░  10.2 MB/s                │
│  延迟:      3 ms                                            │
│  抖动:      ±1 ms                                          │
│                                                             │
│  预估: 1.6 GB 文件约需 2 分 8 秒                            │
│                                                             │
│  [重新测速]  [关闭]                                         │
│                                                             │
└─────────────────────────────────────────────────────────────┘
```

### 9.3 页面说明

| 页面 | 功能 |
|------|------|
| 状态 | 网络探测结果、设备名、IP 地址、NAT 类型、监听端口 |
| 分享 | 生成连接卡、等待连接、选择文件/文件夹、传输进度、测速、处理反向共享请求 |
| 接收 | 输入连接卡（文本框 + QR 扫描）、预览文件清单、接收进度、测速、发起反向共享 |
| 设置 | 设备名修改、监听端口修改、下载目录、关于 |

### 9.4 核心交互流程

**分享方流程**：
1. 进入"分享"页面 → 自动生成连接卡
2. 点击"复制"或"生成QR码"分享给对方
3. 对方连接后 → 页面显示"已连接: [设备名]"
4. 可点击"测速"测试连接质量
5. 点击"选择文件"或"选择文件夹" → 系统文件选择器
6. 文件清单发送给对方 → 等待对方确认
7. 传输过程中显示: 每个文件的进度条、速度、剩余时间
8. 收到反向共享请求 → 弹窗确认
9. 收到测速请求 → 弹窗确认
10. 点击"取消共享" → 连接卡失效，断开连接

**接收方流程**：
1. 进入"接收"页面 → 输入连接卡文本或扫描 QR 码
2. 点击"连接" → 自动尝试连接
3. 连接成功 → 显示对方发来的文件清单
4. 可点击"测速"测试连接质量
5. 可全选或勾选部分文件/文件夹 → 点击"开始接收"
6. 选择下载目录 → 开始传输
7. 传输过程中显示进度
8. 随时可点击"反向共享"按钮

### 9.5 状态提示

| 网络状态 | 图标 | 含义 |
|---------|------|------|
| 可向任意网络传输 | 🟢 | 公网可达，任何网络环境的对方都能连上 |
| 可向大部分网络传输 | 🟡 | Port Restricted NAT，大部分情况可连 |
| 仅局域网内可传输 | 🔴 | 对称NAT + UPnP 不可用，仅同局域网可连 |

## 10. 错误处理

| 场景 | 触发条件 | 处理方式 |
|------|---------|---------|
| 连接卡签名无效 | Ed25519 验签失败 | 拒绝连接，提示"连接卡无效或已被篡改" |
| 连接卡版本不匹配 | `Version != 1` | 拒绝连接，提示"版本不兼容，请更新应用" |
| 分享方不在线 | 所有并行连接尝试超时 | 提示"无法连接，请确认: 1)连接卡正确 2)对方在线 3)网络可达" |
| NAT 穿透失败 | 对称NAT + 无UPnP | 提示"对方网络不支持直连，请在同一局域网内使用" |
| 传输中断 | TCP/QUIC 连接断开 | 自动保存进度，提示"连接断开，可重新连接续传" |
| 分片 CRC32 校验失败 | 接收方 CRC32 不匹配 | 丢弃该分片，不发送 ACK，分享方 5 秒超时后重传 |
| 整文件 SHA-256 校验失败 | 传输完成后哈希不匹配 | 提示具体文件，自动请求重传失败文件 |
| 磁盘空间不足 | 传输前检查剩余空间 | 传输前提示"磁盘空间不足，需要 X GB，剩余 Y GB" |
| 对方拒绝反向共享 | 收到 MsgReverseReject | 提示"对方拒绝了反向共享请求" |
| 对方拒绝测速 | 收到 SpeedTestAccept{accepted:false} | 提示"对方拒绝了测速请求" |
| UPnP 不可用 | 路由器不支持 UPnP | 静默降级，连接卡中 UPnPPort=0，不影响局域网使用 |
| 心跳超时 | 30 秒内未收到心跳回复 | 判定连接断开，触发传输中断处理 |
| 分享方取消共享 | 分享方点击"取消共享" | 接收方收到断开消息，提示"对方已取消共享" |

## 11. 项目结构

```
togethertool/
├── main.go                     // Wails 入口
├── app.go                      // Wails App 结构体，绑定前端调用
├── wails.json                  // Wails 配置
├── frontend/                   // React 前端
│   ├── src/
│   │   ├── App.tsx             // 主应用
│   │   ├── pages/
│   │   │   ├── StatusPage.tsx  // 网络状态页
│   │   │   ├── SharePage.tsx   // 分享页
│   │   │   ├── ReceivePage.tsx // 接收页
│   │   │   └── SettingsPage.tsx// 设置页
│   │   ├── components/
│   │   │   ├── ConnectionCard.tsx   // 连接卡展示组件
│   │   │   ├── FileList.tsx         // 文件清单组件
│   │   │   ├── TransferProgress.tsx // 传输进度组件
│   │   │   ├── SpeedTestResult.tsx  // 测速结果组件
│   │   │   └── QRCode.tsx           // QR码组件
│   │   └── bindings/           // Wails 自动生成的 Go 绑定
│   ├── index.html
│   ├── package.json
│   ├── tsconfig.json
│   └── tailwind.config.js
├── internal/
│   ├── card/                   // 连接卡
│   │   ├── card.go             // ConnectionCard 结构与序列化
│   │   ├── encode.go           // Base58 编码/解码
│   │   └── sign.go             // Ed25519 签名/验签
│   ├── crypto/                 // 加密
│   │   ├── keys.go             // 长期密钥管理（生成、加载、持久化）
│   │   ├── ecdh.go             // X25519 密钥协商
│   │   ├── aesgcm.go           // AES-256-GCM 加解密
│   │   └── hkdf.go             // HKDF-SHA256 密钥派生
│   ├── network/                // 网络
│   │   ├── probe.go            // 网络探测（STUN/UPnP/网卡）
│   │   ├── stun.go             // STUN 客户端
│   │   ├── upnp.go             // UPnP 端口映射
│   │   ├── listener.go         // TCP+QUIC 监听管理
│   │   └── dialer.go           // 并行连接尝试
│   ├── session/                // 会话管理
│   │   ├── session.go          // 加密通道管理
│   │   ├── handshake.go        // 握手协议
│   │   └── message.go          // 消息类型定义与序列化
│   ├── transfer/               // 文件传输
│   │   ├── manager.go          // 传输管理器
│   │   ├── sender.go           // 发送逻辑
│   │   ├── receiver.go         // 接收逻辑
│   │   ├── chunk.go            // 分片处理
│   │   ├── resume.go           // 断点续传
│   │   ├── folder.go           // 文件夹遍历与重建
│   │   ├── reverse.go          // 反向共享
│   │   └── speedtest.go        // 连接测速
│   ├── store/                  // 持久化
│   │   └── sqlite.go           // SQLite 传输进度存储
│   └── config/                 // 配置
│       └── config.go           // 用户配置（设备名、端口、下载目录）
├── go.mod
├── go.sum
└── docs/
    └── superpowers/
        └── specs/
            └── 2026-06-05-togethertool-design.md  // 本文档
```

## 12. 限制与已知约束

1. **对称 NAT 双方无法直连**：如果双方都在对称 NAT 后且 UPnP 均不可用，无法建立互联网连接。这是无服务器架构的硬限制，UI 会明确提示
2. **无中继**：没有 TURN 服务器，穿透失败即无法传输。未来可考虑可选的自建中继
3. **连接卡传递依赖用户**：用户需通过其他渠道（微信/电话/QR码）分享连接卡
4. **不支持多对多**：当前设计为一对一传输，不支持一对多广播
5. **不支持传输中追加文件**：传输开始后不能追加新文件，需等当前传输完成或取消后重新发起
6. **文件锁定**：传输过程中分享方不应修改正在传输的文件，否则 SHA-256 校验会失败
7. **长期密钥安全**：密钥持久化存储在本地，用户需保护好自己的设备安全
8. **测速占用带宽**：测速期间会占用带宽，可能影响正在进行的传输

## 13. 未来扩展

- 可选自建中继服务器（解决对称 NAT 问题）
- 传输历史记录
- 跨平台移动端支持
- 多文件并行传输优化（当前为串行传输多个文件）
- 传输限速
