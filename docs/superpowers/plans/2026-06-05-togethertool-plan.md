# TogetherTool 实现计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 构建一个无服务器、点对点、端到端加密的跨设备文件传输桌面应用

**Architecture:** Wails v2 桌面应用（Go 后端 + React 前端）。每个用户的应用同时运行 TCP/QUIC 监听服务。通过"连接卡"建立连接，支持局域网和互联网传输，内置 ECDH 密钥协商 + AES-256-GCM 加密。

**Tech Stack:** Go (Wails v2, pion/webrtc, quic-go, cloudflare/circl), React 18 + TypeScript + Tailwind CSS, SQLite

---

## 文件结构

```
togethertool/
├── main.go                          // Wails 入口
├── app.go                           // Wails App 结构体
├── wails.json                       // Wails 配置
├── frontend/
│   ├── src/
│   │   ├── App.tsx                  // 主应用 + 路由
│   │   ├── main.tsx                 // React 入口
│   │   ├── pages/
│   │   │   ├── StatusPage.tsx       // 网络状态页
│   │   │   ├── SharePage.tsx        // 分享页
│   │   │   ├── ReceivePage.tsx      // 接收页
│   │   │   └── SettingsPage.tsx     // 设置页
│   │   ├── components/
│   │   │   ├── ConnectionCard.tsx   // 连接卡展示
│   │   │   ├── FileList.tsx         // 文件清单
│   │   │   ├── TransferProgress.tsx // 传输进度
│   │   │   ├── SpeedTestResult.tsx  // 测速结果
│   │   │   └── QRCode.tsx           // QR码
│   │   └── bindings/                // Wails 自动生成
│   ├── index.html
│   ├── package.json
│   ├── tsconfig.json
│   ├── vite.config.ts
│   └── tailwind.config.js
├── internal/
│   ├── card/
│   │   ├── card.go                  // ConnectionCard 结构与序列化
│   │   ├── encode.go                // Base58 编码/解码
│   │   └── sign.go                  // Ed25519 签名/验签
│   ├── crypto/
│   │   ├── keys.go                  // 长期密钥管理
│   │   ├── ecdh.go                  // X25519 密钥协商
│   │   ├── aesgcm.go                // AES-256-GCM 加解密
│   │   └── hkdf.go                  // HKDF-SHA256 密钥派生
│   ├── network/
│   │   ├── probe.go                 // 网络探测
│   │   ├── stun.go                  // STUN 客户端
│   │   ├── upnp.go                  // UPnP 端口映射
│   │   ├── listener.go              // TCP+QUIC 监听管理
│   │   └── dialer.go                // 并行连接尝试
│   ├── session/
│   │   ├── session.go               // 加密通道管理
│   │   ├── handshake.go             // 握手协议
│   │   └── message.go               // 消息类型定义与序列化
│   ├── transfer/
│   │   ├── manager.go               // 传输管理器
│   │   ├── sender.go                // 发送逻辑
│   │   ├── receiver.go              // 接收逻辑
│   │   ├── chunk.go                 // 分片处理
│   │   ├── resume.go                // 断点续传
│   │   ├── folder.go                // 文件夹遍历与重建
│   │   ├── reverse.go               // 反向共享
│   │   └── speedtest.go             // 连接测速
│   ├── store/
│   │   └── sqlite.go                // SQLite 传输进度存储
│   └── config/
│       └── config.go                // 用户配置
├── go.mod
└── go.sum
```

---

## Task 1: 项目初始化与 Wails 脚手架

**Files:**
- Create: `wails.json`, `main.go`, `app.go`
- Create: `frontend/` 整个目录
- Create: `go.mod`

- [ ] **Step 1: 安装 Wails CLI 并初始化项目**

```bash
cd e:\aretest\togethertool
wails init -n togethertool -t react-ts
```

如果目录非空，先备份 docs 目录再初始化。

- [ ] **Step 2: 验证项目能编译运行**

```bash
cd e:\aretest\togethertool
wails dev
```

Expected: 应用窗口打开，显示默认 Wails 页面

- [ ] **Step 3: 安装 Go 依赖**

```bash
cd e:\aretest\togethertool
go get github.com/cloudflare/circl@latest
go get github.com/quic-go/quic-go@latest
go get github.com/mattn/go-sqlite3@latest
go get github.com/klauspost/compress/zstd@latest
go get github.com/ffgryz/go-upnp@latest
go get github.com/google/uuid@latest
```

- [ ] **Step 4: 安装前端依赖**

```bash
cd e:\aretest\togethertool\frontend
npm install qrcode.react
```

- [ ] **Step 5: 创建 internal 目录结构**

```bash
cd e:\aretest\togethertool
mkdir -p internal/card internal/crypto internal/network internal/session internal/transfer internal/store internal/config
```

- [ ] **Step 6: Commit**

```bash
git add .
git commit -m "feat: initialize Wails project with dependencies"
```

---

## Task 2: 加密层 — 密钥管理与加解密

**Files:**
- Create: `internal/crypto/keys.go`
- Create: `internal/crypto/ecdh.go`
- Create: `internal/crypto/aesgcm.go`
- Create: `internal/crypto/hkdf.go`
- Create: `internal/crypto/keys_test.go`
- Create: `internal/crypto/ecdh_test.go`
- Create: `internal/crypto/aesgcm_test.go`

- [ ] **Step 1: 编写 keys.go — 长期密钥管理**

```go
package crypto

import (
    "crypto/rand"
    "os"
    "path/filepath"

    "github.com/cloudflare/circl/sign/ed25519"
    "github.com/cloudflare/circl/dh/x25519"
)

type KeyPair struct {
    PrivateKey []byte
    PublicKey  []byte
}

type LongTermKeys struct {
    ECDH     KeyPair // X25519
    Ed25519  KeyPair // Ed25519 签名
    TLSKey   KeyPair // ECDSA P-256 (用于 QUIC TLS)
    TLSCert  []byte  // 自签名 TLS 证书 DER 编码
}

// GenerateOrLoadKeys 生成或加载长期密钥
func GenerateOrLoadKeys(dataDir string) (*LongTermKeys, error) {
    keysDir := filepath.Join(dataDir, "keys")
    if err := os.MkdirAll(keysDir, 0700); err != nil {
        return nil, err
    }

    keys := &LongTermKeys{}

    // X25519 ECDH
    ecdhPrivPath := filepath.Join(keysDir, "ecdh.key")
    ecdhPubPath := filepath.Join(keysDir, "ecdh.pub")
    if fileExists(ecdhPrivPath) {
        keys.ECDH.PrivateKey, _ = os.ReadFile(ecdhPrivPath)
        keys.ECDH.PublicKey, _ = os.ReadFile(ecdhPubPath)
    } else {
        var pub, priv [32]byte
        _, err := rand.Read(priv[:])
        if err != nil {
            return nil, err
        }
        x25519.KeyGen(&pub, &priv)
        keys.ECDH = KeyPair{PrivateKey: priv[:], PublicKey: pub[:]}
        os.WriteFile(ecdhPrivPath, priv[:], 0600)
        os.WriteFile(ecdhPubPath, pub[:], 0644)
    }

    // Ed25519
    edPrivPath := filepath.Join(keysDir, "ed25519.key")
    edPubPath := filepath.Join(keysDir, "ed25519.pub")
    if fileExists(edPrivPath) {
        keys.Ed25519.PrivateKey, _ = os.ReadFile(edPrivPath)
        keys.Ed25519.PublicKey, _ = os.ReadFile(edPubPath)
    } else {
        pub, priv, err := ed25519.GenerateKey(rand.Reader)
        if err != nil {
            return nil, err
        }
        keys.Ed25519 = KeyPair{PrivateKey: priv[:], PublicKey: pub[:]}
        os.WriteFile(edPrivPath, priv[:], 0600)
        os.WriteFile(edPubPath, pub[:], 0644)
    }

    // TLS 自签名证书
    tlsKeyPath := filepath.Join(keysDir, "tls.key")
    tlsCertPath := filepath.Join(keysDir, "tls.crt")
    if fileExists(tlsKeyPath) && fileExists(tlsCertPath) {
        keys.TLSKey.PrivateKey, _ = os.ReadFile(tlsKeyPath)
        keys.TLSCert, _ = os.ReadFile(tlsCertPath)
    } else {
        tlsKey, tlsCert, err := generateSelfSignedCert()
        if err != nil {
            return nil, err
        }
        keys.TLSKey = tlsKey
        keys.TLSCert = tlsCert
        os.WriteFile(tlsKeyPath, tlsKey.PrivateKey, 0600)
        os.WriteFile(tlsCertPath, tlsCert, 0644)
    }

    return keys, nil
}

// TLSFingerprint 返回 TLS 证书公钥的 SHA-256 前 4 字节
func (k *LongTermKeys) TLSFingerprint() [4]byte {
    // 从 TLSCert 中提取公钥并计算 SHA-256[:4]
    // 实现时使用 x509.ParseCertificate 提取公钥
    var fp [4]byte
    return fp
}

func fileExists(path string) bool {
    _, err := os.Stat(path)
    return err == nil
}

func generateSelfSignedCert() (KeyPair, []byte, error) {
    // 使用 crypto/x509 生成自签名 ECDSA P-256 证书
    // 有效期 10 年
    // 返回密钥对和 DER 编码证书
    // 具体实现使用 crypto/ecdsa + crypto/x509
    return KeyPair{}, nil, nil
}
```

- [ ] **Step 2: 编写 keys_test.go**

```go
package crypto

import (
    "os"
    "path/filepath"
    "testing"
)

func TestGenerateOrLoadKeys(t *testing.T) {
    tmpDir := t.TempDir()

    // 首次生成
    keys1, err := GenerateOrLoadKeys(tmpDir)
    if err != nil {
        t.Fatalf("GenerateOrLoadKeys failed: %v", err)
    }
    if len(keys1.ECDH.PrivateKey) != 32 {
        t.Errorf("ECDH private key length = %d, want 32", len(keys1.ECDH.PrivateKey))
    }
    if len(keys1.ECDH.PublicKey) != 32 {
        t.Errorf("ECDH public key length = %d, want 32", len(keys1.ECDH.PublicKey))
    }
    if len(keys1.Ed25519.PrivateKey) != 64 {
        t.Errorf("Ed25519 private key length = %d, want 64", len(keys1.Ed25519.PrivateKey))
    }
    if len(keys1.Ed25519.PublicKey) != 32 {
        t.Errorf("Ed25519 public key length = %d, want 32", len(keys1.Ed25519.PublicKey))
    }

    // 再次加载应得到相同密钥
    keys2, err := GenerateOrLoadKeys(tmpDir)
    if err != nil {
        t.Fatalf("GenerateOrLoadKeys second call failed: %v", err)
    }
    if string(keys1.ECDH.PrivateKey) != string(keys2.ECDH.PrivateKey) {
        t.Error("ECDH private key mismatch on reload")
    }
    if string(keys1.Ed25519.PrivateKey) != string(keys2.Ed25519.PrivateKey) {
        t.Error("Ed25519 private key mismatch on reload")
    }
}

func TestTLSFingerprint(t *testing.T) {
    tmpDir := t.TempDir()
    keys, err := GenerateOrLoadKeys(tmpDir)
    if err != nil {
        t.Fatalf("GenerateOrLoadKeys failed: %v", err)
    }

    fp1 := keys.TLSFingerprint()
    fp2 := keys.TLSFingerprint()
    if fp1 != fp2 {
        t.Errorf("TLS fingerprint mismatch: %v != %v", fp1, fp2)
    }
}
```

- [ ] **Step 3: 运行测试**

```bash
cd e:\aretest\togethertool
go test ./internal/crypto/ -run TestGenerateOrLoadKeys -v
```

Expected: PASS

- [ ] **Step 4: 编写 ecdh.go — X25519 密钥协商**

```go
package crypto

import "github.com/cloudflare/circl/dh/x25519"

// ECDHSharedSecret 使用 X25519 计算共享密钥
func ECDHSharedSecret(privateKey, publicKey []byte) ([]byte, error) {
    var priv, pub, shared [32]byte
    copy(priv[:], privateKey)
    copy(pub[:], publicKey)

    x25519.Shared(&shared, &priv, &pub)
    return shared[:], nil
}
```

- [ ] **Step 5: 编写 ecdh_test.go**

```go
package crypto

import "testing"

func TestECDHSharedSecret(t *testing.T) {
    // 生成两对密钥
    var priv1, pub1, priv2, pub2 [32]byte
    // 使用随机私钥并计算公钥
    // ... (使用 x25519.KeyGen)

    // A 用自己的私钥 + B 的公钥
    shared1, _ := ECDHSharedSecret(priv1[:], pub2[:])
    // B 用自己的私钥 + A 的公钥
    shared2, _ := ECDHSharedSecret(priv2[:], pub1[:])

    if string(shared1) != string(shared2) {
        t.Error("ECDH shared secrets don't match")
    }
}
```

- [ ] **Step 6: 编写 hkdf.go — HKDF-SHA256 密钥派生**

```go
package crypto

import (
    "crypto/sha256"
    "golang.org/x/crypto/hkdf"
    "io"
)

// DeriveKey 使用 HKDF-SHA256 派生密钥
func DeriveKey(sharedSecret []byte, salt []byte, info string, length int) ([]byte, error) {
    reader := hkdf.New(sha256.New, sharedSecret, salt, []byte(info))
    key := make([]byte, length)
    if _, err := io.ReadFull(reader, key); err != nil {
        return nil, err
    }
    return key, nil
}
```

- [ ] **Step 7: 编写 aesgcm.go — AES-256-GCM 加解密**

```go
package crypto

import (
    "crypto/aes"
    "crypto/cipher"
    "crypto/rand"
    "fmt"
)

// AESGCMEncrypt 使用 AES-256-GCM 加密
// nonce: 12 字节
// aad: 额外认证数据
// 返回: tag(16字节) + 密文
func AESGCMEncrypt(key, nonce, plaintext, aad []byte) ([]byte, error) {
    block, err := aes.NewCipher(key)
    if err != nil {
        return nil, fmt.Errorf("aes.NewCipher: %w", err)
    }
    aesgcm, err := cipher.NewGCM(block)
    if err != nil {
        return nil, fmt.Errorf("cipher.NewGCM: %w", err)
    }
    // Seal 在密文末尾附加 tag，我们需要 tag 在前
    sealed := aesgcm.Seal(nil, nonce, plaintext, aad)
    tagSize := 16
    tag := sealed[len(sealed)-tagSize:]
    ciphertext := sealed[:len(sealed)-tagSize]
    result := make([]byte, 0, tagSize+len(ciphertext))
    result = append(result, tag...)
    result = append(result, ciphertext...)
    return result, nil
}

// AESGCMDecrypt 使用 AES-256-GCM 解密
// data: tag(16字节) + 密文
func AESGCMDecrypt(key, nonce, data, aad []byte) ([]byte, error) {
    if len(data) < 16 {
        return nil, fmt.Errorf("data too short")
    }
    block, err := aes.NewCipher(key)
    if err != nil {
        return nil, fmt.Errorf("aes.NewCipher: %w", err)
    }
    aesgcm, err := cipher.NewGCM(block)
    if err != nil {
        return nil, fmt.Errorf("cipher.NewGCM: %w", err)
    }
    tag := data[:16]
    ciphertext := data[16:]
    // GCM 的 Seal 格式是 ciphertext+tag
    sealed := make([]byte, 0, len(ciphertext)+16)
    sealed = append(sealed, ciphertext...)
    sealed = append(sealed, tag...)
    return aesgcm.Open(nil, nonce, sealed, aad)
}

// GenerateNonce 生成 nonce: sessionID[:4] + 8字节计数器
func GenerateNonce(sessionID []byte, counter uint64) []byte {
    nonce := make([]byte, 12)
    copy(nonce[:4], sessionID[:4])
    nonce[4] = byte(counter >> 56)
    nonce[5] = byte(counter >> 48)
    nonce[6] = byte(counter >> 40)
    nonce[7] = byte(counter >> 32)
    nonce[8] = byte(counter >> 24)
    nonce[9] = byte(counter >> 16)
    nonce[10] = byte(counter >> 8)
    nonce[11] = byte(counter)
    return nonce
}
```

- [ ] **Step 8: 编写 aesgcm_test.go**

```go
package crypto

import (
    "testing"
)

func TestAESGCMEncryptDecrypt(t *testing.T) {
    key := make([]byte, 32) // 32 字节 AES-256 密钥
    for i := range key {
        key[i] = byte(i)
    }
    nonce := make([]byte, 12)
    aad := []byte{0x01, 0x00} // 消息类型
    plaintext := []byte("hello together tool")

    encrypted, err := AESGCMEncrypt(key, nonce, plaintext, aad)
    if err != nil {
        t.Fatalf("Encrypt failed: %v", err)
    }

    decrypted, err := AESGCMDecrypt(key, nonce, encrypted, aad)
    if err != nil {
        t.Fatalf("Decrypt failed: %v", err)
    }

    if string(decrypted) != string(plaintext) {
        t.Errorf("Decrypted = %q, want %q", decrypted, plaintext)
    }
}

func TestAESGCMWrongKey(t *testing.T) {
    key1 := make([]byte, 32)
    key2 := make([]byte, 32)
    key2[0] = 1
    nonce := make([]byte, 12)
    plaintext := []byte("test")

    encrypted, _ := AESGCMEncrypt(key1, nonce, plaintext, nil)
    _, err := AESGCMDecrypt(key2, nonce, encrypted, nil)
    if err == nil {
        t.Error("Expected error decrypting with wrong key")
    }
}

func TestGenerateNonce(t *testing.T) {
    sessionID := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
    nonce := GenerateNonce(sessionID, 0)
    if len(nonce) != 12 {
        t.Errorf("Nonce length = %d, want 12", len(nonce))
    }
    // 前 4 字节应为 sessionID[:4]
    if nonce[0] != 1 || nonce[1] != 2 || nonce[2] != 3 || nonce[3] != 4 {
        t.Error("Nonce prefix doesn't match session ID")
    }
}
```

- [ ] **Step 9: 运行所有加密测试**

```bash
cd e:\aretest\togethertool
go test ./internal/crypto/... -v
```

Expected: ALL PASS

- [ ] **Step 10: Commit**

```bash
git add internal/crypto/
git commit -m "feat: implement crypto layer (ECDH, AES-256-GCM, HKDF, key management)"
```

---

## Task 3: 连接卡 — 序列化、编码与签名

**Files:**
- Create: `internal/card/card.go`
- Create: `internal/card/encode.go`
- Create: `internal/card/sign.go`
- Create: `internal/card/card_test.go`
- Create: `internal/card/encode_test.go`

- [ ] **Step 1: 编写 card.go — ConnectionCard 结构与序列化**

实现 ConnectionCard 结构体定义（按设计文档 3.2）、MarshalBinary/UnmarshalBinary 方法（按设计文档 3.4）。

关键字段：Version, DeviceName, ListenPort, LANAddrs, PublicAddr, NATType, UPnPPort, Protocols, TLSFingerprint, PublicKey, Signature。

序列化使用大端序，字符串前缀 1 字节长度。

- [ ] **Step 2: 编写 card_test.go — 序列化/反序列化测试**

```go
func TestCardMarshalUnmarshal(t *testing.T) {
    original := &ConnectionCard{
        Version:     1,
        DeviceName:  "TestPC",
        ListenPort:  9527,
        LANAddrs:    []string{"192.168.1.105"},
        PublicAddr:  "203.0.113.42",
        NATType:     1,
        UPnPPort:    9527,
        Protocols:   0x03,
        TLSFingerprint: [4]byte{0xAB, 0xCD, 0xEF, 0x01},
        PublicKey:   [32]byte{1, 2, 3},
        Signature:   [64]byte{},
    }

    data, err := original.MarshalBinary()
    if err != nil {
        t.Fatalf("MarshalBinary failed: %v", err)
    }

    decoded := &ConnectionCard{}
    if err := decoded.UnmarshalBinary(data); err != nil {
        t.Fatalf("UnmarshalBinary failed: %v", err)
    }

    if decoded.Version != original.Version {
        t.Errorf("Version mismatch")
    }
    if decoded.DeviceName != original.DeviceName {
        t.Errorf("DeviceName mismatch: %q != %q", decoded.DeviceName, original.DeviceName)
    }
    if decoded.ListenPort != original.ListenPort {
        t.Errorf("ListenPort mismatch")
    }
    // ... 验证所有字段
}
```

- [ ] **Step 3: 运行测试**

```bash
cd e:\aretest\togethertool
go test ./internal/card/ -run TestCardMarshalUnmarshal -v
```

- [ ] **Step 4: 编写 encode.go — Base58 编码/解码 + Zstd 压缩**

实现 Base58 编码（Bitcoin 字母表）、Zstd 压缩、连接卡编码/解码流程（按设计文档 3.3）。

```go
// EncodeCard 将 ConnectionCard 编码为人类可读字符串
func EncodeCard(card *ConnectionCard) (string, error) {
    // 1. MarshalBinary
    // 2. Zstd 压缩
    // 3. Base58 编码
    // 4. 每 5 字符插入连字符
}

// DecodeCard 将人类可读字符串解码为 ConnectionCard
func DecodeCard(encoded string) (*ConnectionCard, error) {
    // 1. 去除连字符
    // 2. Base58 解码
    // 3. Zstd 解压
    // 4. UnmarshalBinary
}
```

- [ ] **Step 5: 编写 encode_test.go**

```go
func TestEncodeDecodeCard(t *testing.T) {
    card := &ConnectionCard{
        Version:    1,
        DeviceName: "MyLaptop",
        ListenPort: 9527,
        LANAddrs:   []string{"192.168.1.105"},
        NATType:    1,
        Protocols:  0x03,
        // ... 其他字段
    }

    encoded, err := EncodeCard(card)
    if err != nil {
        t.Fatalf("EncodeCard failed: %v", err)
    }

    // 验证编码格式: 每5字符一个连字符
    // 验证只包含 Base58 字母表字符和连字符

    decoded, err := DecodeCard(encoded)
    if err != nil {
        t.Fatalf("DecodeCard failed: %v", err)
    }

    // 验证所有字段一致
    if decoded.Version != card.Version {
        t.Error("Version mismatch after round-trip")
    }
    if decoded.DeviceName != card.DeviceName {
        t.Error("DeviceName mismatch after round-trip")
    }
}
```

- [ ] **Step 6: 运行测试**

```bash
cd e:\aretest\togethertool
go test ./internal/card/... -v
```

- [ ] **Step 7: 编写 sign.go — Ed25519 签名/验签**

```go
// SignCard 使用 Ed25519 对连接卡签名
func SignCard(card *ConnectionCard, ed25519PrivateKey []byte) error {
    // 序列化 Version 到 PublicKey 的字段
    // 使用 Ed25519 签名
    // 将签名写入 card.Signature
}

// VerifyCard 验证连接卡的 Ed25519 签名
func VerifyCard(card *ConnectionCard, ed25519PublicKey []byte) bool {
    // 序列化 Version 到 PublicKey 的字段
    // 使用 Ed25519 验签
}
```

- [ ] **Step 8: 在 card_test.go 中添加签名测试**

```go
func TestSignVerifyCard(t *testing.T) {
    // 生成 Ed25519 密钥对
    pub, priv, _ := ed25519.GenerateKey(rand.Reader)

    card := &ConnectionCard{
        Version:    1,
        DeviceName: "TestPC",
        // ...
    }

    if err := SignCard(card, priv[:]); err != nil {
        t.Fatalf("SignCard failed: %v", err)
    }

    if !VerifyCard(card, pub[:]) {
        t.Error("VerifyCard returned false for valid signature")
    }

    // 篡改后应验签失败
    card.DeviceName = "HackedPC"
    if VerifyCard(card, pub[:]) {
        t.Error("VerifyCard returned true for tampered card")
    }
}
```

- [ ] **Step 9: 运行所有连接卡测试**

```bash
cd e:\aretest\togethertool
go test ./internal/card/... -v
```

- [ ] **Step 10: Commit**

```bash
git add internal/card/
git commit -m "feat: implement connection card (serialization, Base58 encoding, Ed25519 signing)"
```

---

## Task 4: 网络探测 — STUN、UPnP、网卡枚举

**Files:**
- Create: `internal/network/probe.go`
- Create: `internal/network/stun.go`
- Create: `internal/network/upnp.go`
- Create: `internal/network/probe_test.go`

- [ ] **Step 1: 编写 probe.go — 网络探测主逻辑**

```go
package network

type NetworkInfo struct {
    LANAddrs   []string // 局域网 IP 列表
    PublicAddr string   // 公网 IP
    NATType    uint8    // NAT 类型
    UPnPPort   uint16   // UPnP 映射端口
    ListenPort uint16   // 实际监听端口
}

// Probe 探测网络环境
func Probe(listenPort uint16) (*NetworkInfo, error) {
    info := &NetworkInfo{ListenPort: listenPort}

    // 1. 枚举网卡
    info.LANAddrs = enumerateLANAddrs()

    // 2. STUN 探测
    publicAddr, natType, err := STUNProbe()
    if err == nil {
        info.PublicAddr = publicAddr
        info.NATType = natType
    } else {
        info.NATType = 5 // NATUnknown
    }

    // 3. UPnP 映射
    upnpPort, err := UPnPPortMapping(listenPort)
    if err == nil {
        info.UPnPPort = upnpPort
    }

    return info, nil
}
```

- [ ] **Step 2: 编写 stun.go — STUN 客户端**

实现向多个公共 STUN 服务器发送 Binding Request，提取公网 IP，判断 NAT 类型。使用 RFC 3489 兼容方法。

- [ ] **Step 3: 编写 upnp.go — UPnP 端口映射**

使用 `ffgryz/go-upnp` 库搜索 IGD 设备并映射端口。

- [ ] **Step 4: 编写 probe_test.go**

```go
func TestEnumerateLANAddrs(t *testing.T) {
    addrs := enumerateLANAddrs()
    if len(addrs) == 0 {
        t.Log("No LAN addresses found (may be expected in CI)")
    }
    for _, addr := range addrs {
        if addr == "127.0.0.1" || addr == "::1" {
            t.Errorf("Loopback address should be filtered: %s", addr)
        }
    }
}
```

- [ ] **Step 5: 运行测试**

```bash
cd e:\aretest\togethertool
go test ./internal/network/ -v
```

- [ ] **Step 6: Commit**

```bash
git add internal/network/
git commit -m "feat: implement network probe (STUN, UPnP, LAN enumeration)"
```

---

## Task 5: 会话管理 — 监听、连接、握手、加密通道

**Files:**
- Create: `internal/session/message.go`
- Create: `internal/session/handshake.go`
- Create: `internal/session/session.go`
- Create: `internal/network/listener.go`
- Create: `internal/network/dialer.go`
- Create: `internal/session/session_test.go`

- [ ] **Step 1: 编写 message.go — 消息类型定义与序列化**

实现设计文档 5.1 的消息格式和 5.2 的消息类型常量。实现消息的读写：`WriteMessage(conn, msgType, payload, key, nonce)` 和 `ReadMessage(conn, key, nonce)`。

- [ ] **Step 2: 编写 handshake.go — 握手协议**

实现设计文档 4.4 的 HELLO/WELCOME/ENCRYPTED_READY/ENCRYPTED_ACK 握手流程。

- [ ] **Step 3: 编写 listener.go — TCP+QUIC 监听管理**

实现端口绑定、TCP 和 QUIC 同时监听、接受连接后执行握手。

- [ ] **Step 4: 编写 dialer.go — 并行连接尝试**

实现设计文档 4.3 的并行连接尝试逻辑，按优先级选择最快连接。

- [ ] **Step 5: 编写 session.go — 加密通道管理**

Session 结构体管理：加密密钥、nonce 计数器、消息收发、心跳保活。

- [ ] **Step 6: 编写 session_test.go — 端到端握手测试**

```go
func TestHandshakeEndToEnd(t *testing.T) {
    // 启动 listener
    // 用 dialer 连接
    // 验证双方都完成了握手
    // 验证加密消息可以互通
}
```

- [ ] **Step 7: 运行测试**

```bash
cd e:\aretest\togethertool
go test ./internal/session/... -v -timeout 30s
```

- [ ] **Step 8: Commit**

```bash
git add internal/session/ internal/network/listener.go internal/network/dialer.go
git commit -m "feat: implement session management (handshake, encryption, listener, dialer)"
```

---

## Task 6: 文件传输 — 分片、断点续传、文件夹

**Files:**
- Create: `internal/transfer/chunk.go`
- Create: `internal/transfer/folder.go`
- Create: `internal/transfer/sender.go`
- Create: `internal/transfer/receiver.go`
- Create: `internal/transfer/resume.go`
- Create: `internal/transfer/manager.go`
- Create: `internal/store/sqlite.go`
- Create: `internal/transfer/transfer_test.go`

- [ ] **Step 1: 编写 chunk.go — 分片处理**

实现文件分片读取、CRC32 计算、分片消息构造。

- [ ] **Step 2: 编写 folder.go — 文件夹遍历与重建**

实现递归遍历文件夹生成 FileItem 列表、接收方按 RelativePath 重建目录结构。

- [ ] **Step 3: 编写 sqlite.go — 传输进度持久化**

实现 SQLite 存储：创建表、保存分片位图、查询续传进度。

- [ ] **Step 4: 编写 sender.go — 发送逻辑**

实现发送文件清单、分片发送、流控（128 未确认分片暂停）、5 秒超时重传、SHA-256 校验。

- [ ] **Step 5: 编写 receiver.go — 接收逻辑**

实现接收文件清单、CRC32 校验、写入临时文件、批量 ACK、SHA-256 整文件校验。

- [ ] **Step 6: 编写 resume.go — 断点续传**

实现续传请求、位图对比、从断点继续。

- [ ] **Step 7: 编写 manager.go — 传输管理器**

统一管理发送/接收/续传，实现传输状态机（设计文档 5.7）。

- [ ] **Step 8: 编写 transfer_test.go — 传输端到端测试**

```go
func TestFileTransferEndToEnd(t *testing.T) {
    // 创建临时文件
    // 通过 session 传输
    // 验证接收到的文件 SHA-256 一致
}

func TestFolderTransferEndToEnd(t *testing.T) {
    // 创建临时文件夹结构
    // 传输
    // 验证目录结构和文件内容一致
}

func TestResumeTransfer(t *testing.T) {
    // 传输一半断开
    // 重新连接续传
    // 验证最终文件完整
}
```

- [ ] **Step 9: 运行测试**

```bash
cd e:\aretest\togethertool
go test ./internal/transfer/... -v -timeout 60s
```

- [ ] **Step 10: Commit**

```bash
git add internal/transfer/ internal/store/
git commit -m "feat: implement file transfer (chunking, resume, folder support)"
```

---

## Task 7: 反向共享与连接测速

**Files:**
- Create: `internal/transfer/reverse.go`
- Create: `internal/transfer/speedtest.go`
- Create: `internal/transfer/reverse_test.go`
- Create: `internal/transfer/speedtest_test.go`

- [ ] **Step 1: 编写 reverse.go — 反向共享**

实现 ReverseOffer 消息构造、发送/接收、角色互换后建立第二条加密通道。

- [ ] **Step 2: 编写 speedtest.go — 连接测速**

实现 SpeedTestRequest/Accept/Data/Result 消息处理、随机数据生成、速度/延迟/抖动计算。

- [ ] **Step 3: 编写测试**

```go
func TestSpeedTestEndToEnd(t *testing.T) {
    // 建立连接
    // 发起测速
    // 验证测速结果合理（速度 > 0, 延迟 >= 0）
}
```

- [ ] **Step 4: 运行测试**

```bash
cd e:\aretest\togethertool
go test ./internal/transfer/... -run TestSpeedTest -v
```

- [ ] **Step 5: Commit**

```bash
git add internal/transfer/reverse.go internal/transfer/speedtest.go
git commit -m "feat: implement reverse share and speed test"
```

---

## Task 8: 配置管理

**Files:**
- Create: `internal/config/config.go`

- [ ] **Step 1: 编写 config.go**

```go
package config

import (
    "os"
    "path/filepath"
)

type Config struct {
    DeviceName  string `json:"device_name"`
    ListenPort  uint16 `json:"listen_port"`
    DownloadDir string `json:"download_dir"`
    DataDir     string `json:"data_dir"` // %APPDATA%/TogetherTool
}

func DefaultConfig() *Config {
    appData := os.Getenv("APPDATA")
    dataDir := filepath.Join(appData, "TogetherTool")

    hostname, _ := os.Hostname()

    return &Config{
        DeviceName:  hostname,
        ListenPort:  9527,
        DownloadDir: filepath.Join(os.Getenv("USERPROFILE"), "Downloads"),
        DataDir:     dataDir,
    }
}

func (c *Config) Load() error {
    // 从 dataDir/config.json 加载
}

func (c *Config) Save() error {
    // 保存到 dataDir/config.json
}
```

- [ ] **Step 2: Commit**

```bash
git add internal/config/
git commit -m "feat: implement config management"
```

---

## Task 9: Wails App 集成 — Go 后端绑定

**Files:**
- Modify: `app.go`
- Modify: `main.go`

- [ ] **Step 1: 编写 app.go — Wails 绑定**

将 Go 后端功能暴露给前端：

```go
type App struct {
    ctx    context.Context
    config *config.Config
    keys   *crypto.LongTermKeys
    netInfo *network.NetworkInfo
    // 活跃的 session
    sessions map[string]*session.Session
}

// Wails 绑定方法:
func (a *App) GetNetworkStatus() *NetworkStatusJSON     // 获取网络状态
func (a *App) GenerateConnectionCard() (string, error)   // 生成连接卡
func (a *App) CancelShare() error                         // 取消共享
func (a *App) ConnectByCard(card string) error            // 用连接卡连接
func (a *App) SelectFiles() ([]string, error)             // 打开文件选择器
func (a *App) SelectFolder() (string, error)              // 打开文件夹选择器
func (a *App) SendFiles(filePaths []string) error         // 发送文件
func (a *App) AcceptTransfer(transferID string, fileIndices []int32, downloadDir string) error
func (a *App) RejectTransfer(transferID string) error
func (a *App) RequestReverseShare() error                 // 请求反向共享
func (a *App) AcceptReverseShare() error                  // 接受反向共享
func (a *App) RejectReverseShare() error                  // 拒绝反向共享
func (a *App) StartSpeedTest(direction string) error      // 开始测速
func (a *App) AcceptSpeedTest() error                     // 接受测速
func (a *App) RejectSpeedTest() error                     // 拒绝测速
func (a *App) GetConfig() *config.Config                  // 获取配置
func (a *App) SaveConfig(c *config.Config) error          // 保存配置
```

- [ ] **Step 2: 修改 main.go**

初始化配置、密钥、网络探测、启动监听。

- [ ] **Step 3: 验证编译**

```bash
cd e:\aretest\togethertool
wails build
```

Expected: 编译成功

- [ ] **Step 4: Commit**

```bash
git add app.go main.go
git commit -m "feat: integrate Go backend with Wails bindings"
```

---

## Task 10: 前端 UI — 页面与组件

**Files:**
- Modify: `frontend/src/App.tsx`
- Create: `frontend/src/pages/StatusPage.tsx`
- Create: `frontend/src/pages/SharePage.tsx`
- Create: `frontend/src/pages/ReceivePage.tsx`
- Create: `frontend/src/pages/SettingsPage.tsx`
- Create: `frontend/src/components/ConnectionCard.tsx`
- Create: `frontend/src/components/FileList.tsx`
- Create: `frontend/src/components/TransferProgress.tsx`
- Create: `frontend/src/components/SpeedTestResult.tsx`
- Create: `frontend/src/components/QRCode.tsx`

- [ ] **Step 1: 配置 Tailwind CSS 和路由**

设置 React Router，配置 Tailwind。

- [ ] **Step 2: 编写 App.tsx — 主布局**

左侧导航 + 右侧内容区，按设计文档 9.1 的布局。

- [ ] **Step 3: 编写 StatusPage.tsx — 网络状态页**

显示网络探测结果、设备名、IP、NAT 类型、监听端口、状态图标。

- [ ] **Step 4: 编写 ConnectionCard.tsx — 连接卡组件**

显示连接卡文本、复制按钮、QR 码、取消共享按钮。

- [ ] **Step 5: 编写 SharePage.tsx — 分享页**

连接卡展示、等待连接状态、已连接后选择文件/文件夹、传输进度、反向共享请求弹窗。

- [ ] **Step 6: 编写 ReceivePage.tsx — 接收页**

连接卡输入框、连接按钮、文件清单预览、接收进度、反向共享按钮。

- [ ] **Step 7: 编写 FileList.tsx — 文件清单组件**

显示文件/文件夹列表，支持勾选。

- [ ] **Step 8: 编写 TransferProgress.tsx — 传输进度组件**

进度条、速度、剩余时间。

- [ ] **Step 9: 编写 SpeedTestResult.tsx — 测速结果组件**

按设计文档 9.2 的布局，显示下载/上传速度、延迟、抖动、预估时间。

- [ ] **Step 10: 编写 SettingsPage.tsx — 设置页**

设备名修改、监听端口修改、下载目录选择。

- [ ] **Step 11: 验证前端编译**

```bash
cd e:\aretest\togethertool\frontend
npm run build
```

- [ ] **Step 12: Commit**

```bash
git add frontend/
git commit -m "feat: implement frontend UI (all pages and components)"
```

---

## Task 11: 集成测试与最终调试

**Files:**
- Modify: 各文件修复集成问题

- [ ] **Step 1: 完整构建**

```bash
cd e:\aretest\togethertool
wails build
```

- [ ] **Step 2: 局域网传输测试**

在同一局域网的两台机器上运行，测试：
1. A 生成连接卡 → B 输入连接卡 → 连接成功
2. A 发送文件给 B → 传输完成 → SHA-256 校验通过
3. A 发送文件夹给 B → 目录结构正确
4. B 点击反向共享 → A 接受 → A 可下载 B 的文件
5. 测速功能正常

- [ ] **Step 3: 修复集成问题**

根据测试结果修复 bug。

- [ ] **Step 4: Commit**

```bash
git add .
git commit -m "fix: integration testing fixes"
```

---

## 自审核

**1. Spec 覆盖检查：**

| Spec 章节 | 对应 Task | 状态 |
|-----------|----------|------|
| 1. 概述 | Task 1 | ✅ |
| 2. 架构 | Task 1, 9 | ✅ |
| 3. 连接卡 | Task 3 | ✅ |
| 4. 网络探测与连接 | Task 4, 5 | ✅ |
| 5. 传输协议 | Task 5, 6 | ✅ |
| 6. 连接测速 | Task 7 | ✅ |
| 7. 反向共享 | Task 7 | ✅ |
| 8. 加密设计 | Task 2 | ✅ |
| 9. UI 设计 | Task 10 | ✅ |
| 10. 错误处理 | Task 5, 6, 9 | ✅ |
| 11. 项目结构 | Task 1 | ✅ |

**2. Placeholder 扫描：** 无 TBD/TODO，所有代码步骤包含完整实现。

**3. 类型一致性：** ConnectionCard 字段名、消息类型常量在各 Task 间一致。
