TogetherTool — P2P 端到端加密文件传输工具
项目概述
TogetherTool 是一款基于 P2P 架构的桌面文件传输应用，支持端到端加密、NAT 穿透、双通道传输和实时测速。用户通过交换连接码即可建立安全连接，无需注册账号、无需中心服务器中转文件数据。

技术栈
层级	技术
框架	Wails v2 (Go + React + TypeScript)
后端	Go 1.25
前端	React + TypeScript + Tailwind CSS
加密	X25519 ECDH + HKDF-SHA256 + AES-256-GCM
传输	QUIC (quic-go) + TCP 双通道
NAT 穿透	STUN 探测 + UPnP 端口映射
数据库	SQLite (modernc.org/sqlite，纯 Go 无 CGO)
连接码	Zstd 压缩 + Base58 编码
核心功能
1. 连接码驱动的 P2P 连接
生成自签名 TLS 证书（ECDSA P-256）用于 QUIC
连接卡包含：Version、ListenPort、LANAddrs（最多 4 个）、PublicAddr、TLSFingerprint、PublicKey
连接码经 Zstd 压缩 + Base58 编码，方便文本分享
宽松连接策略：ServerHandshake 不校验 card fingerprint，仅匹配版本号即可建立连接
双向交换连接码（MsgPeerInfo），双方均可发起重连
2. 端到端加密
密钥交换：X25519 ECDH，双方各自生成临时密钥对
密钥派生：HKDF-SHA256(sharedSecret, sessionID, "TogetherTool-v1", 32)
加密传输：AES-256-GCM，每条消息独立 nonce
Nonce 生成：sessionID[:4] + 8 字节大端序 counter
Counter 隔离：客户端 send=0,2,4.../recv=1,3,5...，服务端 send=1,3,5.../recv=0,2,4...，确保 nonce 不重叠
Counter 溢出保护：超过 2^62 自动关闭会话
AAD 认证：消息类型（2 字节）作为附加认证数据，防止类型篡改
3. NAT 穿透
STUN 探测：自动检测 NAT 类型（公网/完全锥形/地址受限/端口受限/对称型）
UPnP：自动尝试端口映射
LAN 地址过滤：仅包含 IPv4 私有地址（10/8, 172.16/12, 192.168/16）和 IPv6 ULA（fc00::/7），排除公网 IPv6 和虚拟网卡
IPv4 优先连接：DialParallel 并行拨号，优先选择 IPv4 LAN 地址
4. 双通道传输
QUIC：主通道，基于 quic-go，自签名 TLS
TCP：备通道，AES-256-GCM 加密
并行拨号，自动选择最优路径（LAN > WAN）
5. 文件传输
分片：64KB chunk，base64 编码后 JSON 传输
校验：每个 chunk CRC32 校验 + 整文件 SHA256 校验
流控：每 64 chunk 发送一次 ACK，最大 128 unacked chunk
断点续传：bitmap 持久化到 SQLite，重连后可恢复
文件夹传输：递归扫描目录，保留完整层级结构
路径安全：接收端校验 RelativePath，拒绝 .. 和绝对路径，防止路径遍历
6. 共享清单协议
发送方维护共享列表，控制可下载文件
移除共享项立即终止相关传输并拒绝新请求
下载请求 → 验证共享 → 拒绝不可用项 → 启动传输
7. 双向测速
核心原理：只有接收端能准确测量速度（实际收到字节数 / 实际接收时间）
Initiator 先发后收，Responder 先收后发
速度 = totalBytes * 1000 / (lastRecvAt - firstRecvAt) → bytes/s
对方 "download" 翻转为我方 "upload"
流控 ACK：每 8 chunk 一次，防止发送端跑满缓冲区
300ms grace period 覆盖在途数据
8. 心跳保活
每 15 秒发送 MsgHeartbeat
30 秒无消息自动关闭会话
收到心跳自动回复 MsgHeartbeatAck
项目结构

Plain Text

1
2
3
4
5
6
7
8
9
10
11
12
13
14
15
16
17
18
19
20
21
22
23
24
25
26
27
28
29
30
31
32
33
34
35
36
37
38
39
40
41
42
43
44
45
46
47
togethertool/
├── app.go                          # Wails 应用主入口，事件分发
├── internal/
│   ├── card/                       # 连接卡：编码/解码/签名
│   │   ├── card.go                 #   ConnectionCard 结构定义
│   │   ├── encode.go               #   Zstd+Base58 编解码
│   │   └── sign.go                 #   no-op 签名（宽松策略）
│   ├── config/                     # 配置管理
│   │   └── config.go               #   DataDir、DownloadDir 等
│   ├── crypto/                     # 加密原语
│   │   ├── keys.go                 #   密钥对生成
│   │   ├── ecdh.go                 #   X25519 ECDH 共享密钥
│   │   ├── hkdf.go                 #   HKDF-SHA256 密钥派生
│   │   └── aesgcm.go               #   AES-256-GCM 加解密 + Nonce 生成
│   ├── network/                    # 网络层
│   │   ├── probe.go                #   STUN NAT 探测 + LAN 地址枚举
│   │   ├── dialer.go               #   并行拨号（IPv4 优先）
│   │   ├── listener.go             #   TCP/QUIC 监听器
│   │   ├── stun.go                 #   STUN 协议交互
│   │   └── upnp.go                 #   UPnP SSDP 端口映射
│   ├── session/                    # 会话层
│   │   ├── session.go              #   加密会话管理 + 心跳
│   │   ├── handshake.go            #   Client/Server 握手
│   │   └── message.go              #   消息读写 + 线格式定义
│   ├── store/                      # 持久化
│   │   └── sqlite.go               #   SQLite 进度存储
│   └── transfer/                   # 传输层
│       ├── manager.go              #   传输管理器（回调分发）
│       ├── sender.go               #   文件发送 + 流控
│       ├── receiver.go             #   文件接收 + 校验 + 路径安全
│       ├── chunk.go                #   分片编解码 + CRC32
│       ├── folder.go               #   目录扫描 + 结构重建
│       ├── share.go                #   共享清单管理
│       ├── speedtest.go            #   双向测速
│       ├── reverse.go              #   反向连接协商
│       └── resume.go               #   断点续传
├── frontend/
│   └── src/
│       ├── App.tsx                 # 主界面 + 事件处理
│       ├── components/
│       │   ├── PeerView.tsx        # 对方视图（树形文件列表 + 进度）
│       │   ├── ConnectionCard.tsx  # 连接码显示
│       │   ├── SettingsModal.tsx   # 设置面板
│       │   ├── SpeedTestResult.tsx # 测速结果
│       │   └── TransferProgress.tsx# 传输进度
│       └── wailsjs/                # Wails 自动生成的绑定
└── build/bin/togethertool.exe      # 构建产物
消息协议
消息类型	代码	方向	说明
MsgReady	0x0002	双向	握手完成确认
MsgHeartbeat	0x0003	双向	心跳
MsgHeartbeatAck	0x0004	双向	心跳回复
MsgPeerInfo	0x0500	双向	交换设备名和连接码
MsgShareUpdate	0x0600	双向	共享列表更新
MsgDownloadRequest	0x0601	请求→提供	请求下载
MsgDownloadReject	0x0602	提供→请求	拒绝下载
MsgTransferOffer	0x0100	发送→接收	传输提议
MsgTransferAccept	0x0101	接收→发送	接受传输
MsgTransferReject	0x0102	接收→发送	拒绝传输
MsgChunkData	0x0103	发送→接收	文件分片数据
MsgChunkAck	0x0104	接收→发送	分片确认
MsgTransferComplete	0x0105	发送→接收	传输完成
MsgTransferVerify	0x0106	接收→发送	校验确认
MsgTransferCancel	0x0107	双向	取消传输
MsgSpeedTestRequest	0x0400	发起→响应	测速请求
MsgSpeedTestAccept	0x0401	响应→发起	测速接受
MsgSpeedTestData	0x0402	发送→接收	测速数据
MsgSpeedTestAck	0x0404	接收→发送	测速确认
MsgSpeedTestResult	0x0403	接收→发送	测速结果
MsgReverseOffer	0x0300	双向	反向连接提议
安全设计
端到端加密：所有数据经 AES-256-GCM 加密，中间人无法解密
前向安全：每次连接使用临时 X25519 密钥对，连接关闭后密钥失效
认证加密：GCM 模式同时提供加密和完整性保护
路径遍历防护：接收端校验所有 RelativePath，拒绝 .. 和绝对路径
全零共享密钥检测：X25519 结果为全零时拒绝连接
消息大小限制：握手消息 1MB 上限，数据消息 16MB 上限
共享清单控制：下载方只能下载发送方主动共享的内容
构建与运行

Bash

1
2
3
4
5
6
7
8
# 开发模式
wails dev

# 生产构建
wails build

# 输出
build/bin/togethertool.exe
系统要求
Windows 10/11（WebView2 运行时）
网络环境：至少一方可达（LAN 直连或公网/锥形 NAT）
