import { useState, useEffect, useRef } from 'react';
import { IsReady, GenerateConnectionCard, ConnectByCard, GetNetworkStatus, AddShare, RemoveShare, RequestDownload, SelectFiles, SelectFolder, StartSpeedTest, GetDisconnectedPeers, Reconnect } from './wailsjs/go/main/App';
import { EventsOn } from './wailsjs/runtime/runtime';
import PeerView from './components/PeerView';
import SettingsModal from './components/SettingsModal';

interface FileEntry {
  index: number;
  relative_path: string;
  size: number;
  is_dir: boolean;
}

interface SharedItem {
  id: string;
  name: string;
  size: number;
  is_dir: boolean;
  file_count: number;
  path: string;
  files?: FileEntry[];
  progress?: number;
  speed?: string;
  status?: 'pending' | 'transferring' | 'done' | 'error';
  transfer_id?: string;
}

interface ConnInfo {
  remote_addr: string;
  network: string;
  protocol: string;
}

interface SpeedTestState {
  running: boolean;
  downloadSpeed?: number;
  uploadSpeed?: number;
}

interface Peer {
  id: string;
  deviceName: string;
  myShares: SharedItem[];
  theirShares: SharedItem[];
  connInfo?: ConnInfo;
  speedTest?: SpeedTestState;
}

interface NetInfo {
  status: 'green' | 'yellow' | 'red';
  device_name: string;
  listen_port: number;
  lan_addrs: string[];
  public_addr: string;
  nat_type: string;
  upnp_port?: number;
}

interface DisconnectedPeer {
  session_id: string;
  device_name: string;
  card_str: string;
}

function App() {
  const [ready, setReady] = useState(false);
  const [initError, setInitError] = useState('');
  const [cardText, setCardText] = useState('');
  const [netInfo, setNetInfo] = useState<NetInfo | null>(null);
  const [showNetDetail, setShowNetDetail] = useState(false);
  const netRef = useRef<HTMLDivElement>(null);
  const [peers, setPeers] = useState<Peer[]>([]);
  const [activePeer, setActivePeer] = useState<string>('');
  const [showConnect, setShowConnect] = useState(false);
  const [connectInput, setConnectInput] = useState('');
  const [connecting, setConnecting] = useState(false);
  const [connectError, setConnectError] = useState('');
  const [showSettings, setShowSettings] = useState(false);
  const [copied, setCopied] = useState(false);
  const [disconnectedPeers, setDisconnectedPeers] = useState<DisconnectedPeer[]>([]);
  const [addingFolder, setAddingFolder] = useState(false);

  // 点击外部关闭网络详情
  useEffect(() => {
    if (!showNetDetail) return;
    const handler = (e: MouseEvent) => {
      if (netRef.current && !netRef.current.contains(e.target as Node)) {
        setShowNetDetail(false);
      }
    };
    document.addEventListener('mousedown', handler);
    return () => document.removeEventListener('mousedown', handler);
  }, [showNetDetail]);

  useEffect(() => {
    IsReady().then((r) => { if (r) onReady(); });

    EventsOn('app:ready', () => { onReady(); });
    EventsOn('app:error', (data: any) => { setInitError(data?.message || '初始化失败'); });

    EventsOn('session:connected', (data: any) => {
      const peerId = data?.session_id || Date.now().toString();
      const newPeer: Peer = {
        id: peerId,
        deviceName: data?.device_name || '未知设备',
        myShares: [],
        theirShares: [],
      };
      setPeers((prev) => [...prev, newPeer]);
      setActivePeer(peerId);
      setShowConnect(false);
    });

    EventsOn('session:info', (data: any) => {
      const sid = data?.session_id;
      if (!sid) return;
      setPeers((prev) => prev.map((p) =>
        p.id === sid ? { ...p, connInfo: { remote_addr: data.remote_addr || '', network: data.network || '', protocol: data.protocol || '' } } : p
      ));
    });

    EventsOn('peer:info', (data: any) => {
      const sid = data?.session_id;
      if (!sid) return;
      setPeers((prev) => prev.map((p) =>
        p.id === sid ? { ...p, deviceName: data?.device_name || p.deviceName } : p
      ));
    });

    EventsOn('session:disconnected', async (data: any) => {
      const id = data?.session_id;
      const name = data?.device_name || '未知设备';
      setPeers((prev) => prev.filter((p) => p.id !== id));
      // 从后端获取断开连接的 peer 列表（含 card_str）
      try {
        const dps = await GetDisconnectedPeers();
        if (dps) {
          setDisconnectedPeers(dps.map((dp: any) => ({
            session_id: dp.session_id || '',
            device_name: dp.device_name || '未知设备',
            card_str: dp.card_str || '',
          })));
        }
      } catch {
        setDisconnectedPeers((prev) => {
          if (prev.some((dp) => dp.session_id === id)) return prev;
          return [...prev, { session_id: id, device_name: name, card_str: '' }];
        });
      }
    });

    EventsOn('share:update', (data: any) => {
      const sid = data?.session_id;
      if (!sid) return;
      const action = data?.action;
      const items: SharedItem[] = (data?.items || []).map((item: any) => ({
        id: item.id || '',
        name: item.name || '未知文件',
        size: item.size || 0,
        is_dir: item.is_dir || false,
        file_count: item.file_count || 0,
        path: item.path || '',
        files: item.files || undefined,
      }));

      setPeers((prev) => prev.map((p) => {
        if (p.id !== sid) return p;
        if (action === 'add') {
          return { ...p, theirShares: [...p.theirShares.filter((t) => !items.some((n) => n.id === t.id)), ...items] };
        }
        if (action === 'remove') {
          const removeIDs = new Set(items.map((i) => i.id));
          return { ...p, theirShares: p.theirShares.filter((t) => !removeIDs.has(t.id)) };
        }
        return p;
      }));
    });

    EventsOn('share:rejected', (data: any) => {
      const sid = data?.session_id;
      if (!sid) return;
      const rejectedIDs = new Set(data?.item_ids || []);
      setPeers((prev) => prev.map((p) => {
        if (p.id !== sid) return p;
        return { ...p, myShares: p.myShares.map((s) => rejectedIDs.has(s.id) ? { ...s, status: 'error' as const } : s) };
      }));
    });

    EventsOn('transfer:start', (data: any) => {
      const sid = data?.session_id;
      const tid = data?.transfer_id || '';
      const itemIds: string[] = data?.item_ids || [];
      if (!tid || itemIds.length === 0) return;
      setPeers((prev) => prev.map((p) => {
        if (sid && p.id !== sid) return p;
        return {
          ...p,
          myShares: p.myShares.map((s) =>
            itemIds.includes(s.id) ? { ...s, transfer_id: tid, status: 'transferring' as const } : s
          ),
        };
      }));
    });

    EventsOn('transfer:progress', (data: any) => {
      const sid = data?.session_id;
      const tid = data?.transfer_id || '';
      setPeers((prev) => prev.map((p) => {
        if (sid && p.id !== sid) return p;
        const progress = (data?.progress || 0) * 100;
        const speedBps = data?.speed_bps || 0;
        const speedText = speedBps ? `${(speedBps / 1048576).toFixed(1)} MB/s` : '';
        return {
          ...p,
          myShares: p.myShares.map((s) =>
            s.transfer_id === tid ? { ...s, progress, speed: speedText, status: 'transferring' as const } : s
          ),
          theirShares: p.theirShares.map((s) =>
            s.transfer_id === tid ? { ...s, progress, speed: speedText, status: 'transferring' as const } : s
          ),
        };
      }));
    });

    EventsOn('transfer:complete', (data: any) => {
      const sid = data?.session_id;
      const tid = data?.transfer_id || '';
      setPeers((prev) => prev.map((p) => {
        if (sid && p.id !== sid) return p;
        return {
          ...p,
          myShares: p.myShares.map((s) =>
            s.transfer_id === tid ? { ...s, progress: 100, status: 'done' as const } : s
          ),
          theirShares: p.theirShares.map((s) =>
            s.transfer_id === tid ? { ...s, progress: 100, status: 'done' as const } : s
          ),
        };
      }));
    });

    EventsOn('network:status', (data: any) => {
      if (data?.status) {
        setNetInfo((prev) => prev ? { ...prev, status: data.status } : null);
      }
      if (data?.card_changed) {
        GenerateConnectionCard().then((c) => { if (c) setCardText(c); }).catch(() => {});
      }
    });

    // Speed test events - auto-accept handled by backend
    EventsOn('speedtest:result', (data: any) => {
      setPeers((prev) => prev.map((p) => {
        const dir = data?.direction || 'download';
        const speedBps = data?.speed_bps || 0;
        const dl = dir === 'download' ? speedBps : p.speedTest?.downloadSpeed;
        const ul = dir === 'upload' ? speedBps : p.speedTest?.uploadSpeed;
        // 双向测速会收到两个结果，两个方向都收到后才标记完成
        const done = (dl !== undefined && dl !== null) && (ul !== undefined && ul !== null);
        return {
          ...p,
          speedTest: {
            running: !done,
            downloadSpeed: dl,
            uploadSpeed: ul,
          },
        };
      }));
    });

    EventsOn('speedtest:progress', (_data: any) => {
      setPeers((prev) => prev.map((p) => {
        return {
          ...p,
          speedTest: { ...p.speedTest, running: true } as SpeedTestState,
        };
      }));
    });
  }, []);

  const onReady = async () => {
    setReady(true);
    try { const c = await GenerateConnectionCard(); if (c) setCardText(c); } catch {}
    try { const s = await GetNetworkStatus(); if (s) setNetInfo(s as NetInfo); } catch {}
  };

  const handleCopy = async () => {
    try { await navigator.clipboard.writeText(cardText); setCopied(true); setTimeout(() => setCopied(false), 1500); } catch {}
  };

  const handleConnect = async () => {
    if (!connectInput.trim()) return;
    try {
      setConnecting(true);
      setConnectError('');
      const clean = connectInput.trim().replace(/[\r\n]+/g, '').replace(/\s+/g, '');
      await ConnectByCard(clean);
    } catch (e: any) {
      setConnectError(e?.toString() || '连接失败');
    } finally {
      setConnecting(false);
    }
  };

  const handleAddFiles = async () => {
    if (!activePeer) return;
    try {
      const files = await SelectFiles();
      if (files && files.length > 0) {
        const items = await AddShare(activePeer, files);
        if (items && items.length > 0) {
          setPeers((prev) => prev.map((p) =>
            p.id === activePeer ? { ...p, myShares: [...p.myShares, ...items] } : p
          ));
        }
      }
    } catch {}
  };

  const handleAddFolder = async () => {
    if (!activePeer) return;
    try {
      setAddingFolder(true);
      const folder = await SelectFolder();
      if (folder) {
        const items = await AddShare(activePeer, [folder]);
        if (items && items.length > 0) {
          setPeers((prev) => prev.map((p) =>
            p.id === activePeer ? { ...p, myShares: [...p.myShares, ...items] } : p
          ));
        }
      }
    } catch {} finally {
      setAddingFolder(false);
    }
  };

  const handleRemoveShare = async (itemId: string) => {
    if (!activePeer) return;
    try {
      await RemoveShare(activePeer, [itemId]);
      setPeers((prev) => prev.map((p) =>
        p.id === activePeer ? { ...p, myShares: p.myShares.filter((s) => s.id !== itemId) } : p
      ));
    } catch {}
  };

  const handleDownload = async (itemIds: string[]) => {
    if (!activePeer) return;
    try {
      await RequestDownload(activePeer, itemIds);
    } catch {}
  };

  const handleSpeedTest = async () => {
    try {
      setPeers((prev) => prev.map((p) =>
        p.id === activePeer ? { ...p, speedTest: { running: true, downloadSpeed: undefined, uploadSpeed: undefined } } : p
      ));
      await StartSpeedTest();
    } catch {
      setPeers((prev) => prev.map((p) =>
        p.id === activePeer ? { ...p, speedTest: { running: false } } : p
      ));
    }
  };

  const handleReconnect = async (sessionId: string) => {
    try {
      await Reconnect(sessionId);
      // 重连成功后从断开列表移除
      setDisconnectedPeers((prev) => prev.filter((dp) => dp.session_id !== sessionId));
    } catch (e: any) {
      // 重连失败，保留在列表中
    }
  };

  const currentPeer = peers.find((p) => p.id === activePeer);
  const statusColor = netInfo?.status || 'red';
  const statusLabel = statusColor === 'green' ? '全网可达' : statusColor === 'yellow' ? '部分可达' : '仅局域网';

  const natLabel: Record<string, string> = {
    'public': '公网 IP',
    'full_cone': '完全锥形 NAT',
    'addr_restricted': '地址受限 NAT',
    'port_restricted': '端口受限 NAT',
    'symmetric': '对称型 NAT',
    'unknown': '未知',
  };

  if (!ready) {
    return (
      <div className="h-screen flex items-center justify-center relative z-10">
        <div className="text-center">
          <div className="w-8 h-8 mx-auto mb-4 border border-accent/20 rotate-45 rounded-[2px] flex items-center justify-center">
            <div className="w-3 h-3 border border-accent/40 rounded-[1px] animate-pulse" />
          </div>
          {initError ? (
            <>
              <p className="text-sm text-danger mb-2">初始化失败</p>
              <p className="text-xs text-muted max-w-xs">{initError}</p>
            </>
          ) : (
            <>
              <p className="text-sm text-ink mb-1">正在初始化</p>
              <p className="text-xs text-muted">生成密钥 · 探测网络 · 启动监听</p>
            </>
          )}
        </div>
      </div>
    );
  }

  return (
    <div className="h-screen flex flex-col relative z-10">
      {/* 顶部栏 */}
      <header className="flex items-center gap-4 px-5 py-3 border-b border-accent/[0.04] bg-deep/30">
        <div className="w-5 h-5 border border-accent/25 rotate-45 rounded-[2px] flex-shrink-0" />

        <div className="flex-1 flex items-center gap-2 min-w-0">
          {cardText ? (
            <>
              <div className="font-mono text-xs text-accent/50 truncate max-w-[200px]" title={cardText}>
                {cardText.slice(0, 30)}...
              </div>
              <button onClick={handleCopy} className="btn-sm btn">
                {copied ? '已复制' : '复制'}
              </button>
            </>
          ) : (
            <span className="text-xs text-muted">正在生成连接码...</span>
          )}
        </div>

        {/* 网络状态 - 可点击查看详情 */}
        <div className="relative" ref={netRef}>
          <button
            onClick={() => setShowNetDetail(!showNetDetail)}
            className="flex items-center gap-1.5 hover:bg-white/[0.02] rounded px-2 py-1 transition-colors"
          >
            <div className={`dot ${statusColor}`} />
            <span className="text-xs text-ink font-medium">{statusLabel}</span>
            <span className="text-xs text-muted">▾</span>
          </button>

          {showNetDetail && netInfo && (
            <div className="net-detail">
              <div className="text-xs text-ink font-medium mb-2">网络详情</div>
              <div className="net-detail-row">
                <span className="net-detail-label">NAT 类型</span>
                <span className="net-detail-value">{natLabel[netInfo.nat_type] || netInfo.nat_type}</span>
              </div>
              <div className="net-detail-row">
                <span className="net-detail-label">监听端口</span>
                <span className="net-detail-value">{netInfo.listen_port}</span>
              </div>
              {netInfo.upnp_port ? (
                <div className="net-detail-row">
                  <span className="net-detail-label">UPnP 映射</span>
                  <span className="net-detail-value text-mint">已开启 ({netInfo.upnp_port})</span>
                </div>
              ) : (
                <div className="net-detail-row">
                  <span className="net-detail-label">UPnP 映射</span>
                  <span className="net-detail-value text-warn">未开启</span>
                </div>
              )}
              {netInfo.public_addr ? (
                <div className="net-detail-row">
                  <span className="net-detail-label">公网地址</span>
                  <span className="net-detail-value">{netInfo.public_addr}</span>
                </div>
              ) : (
                <div className="net-detail-row">
                  <span className="net-detail-label">公网地址</span>
                  <span className="net-detail-value text-warn">未检测到</span>
                </div>
              )}
              {netInfo.lan_addrs.length > 0 && (
                <div className="mt-2 pt-2 border-t border-accent/[0.04]">
                  <div className="text-xs text-muted mb-1">局域网地址</div>
                  {netInfo.lan_addrs.map((addr) => (
                    <div key={addr} className="font-mono text-xs text-ink">{addr}</div>
                  ))}
                </div>
              )}
              {statusColor === 'yellow' && (
                <div className="mt-2 pt-2 border-t border-accent/[0.04]">
                  <p className="text-xs text-warn leading-relaxed">
                    当前 NAT 类型为 {natLabel[netInfo.nat_type]}，公网直连可能受限。
                    局域网内传输不受影响。
                  </p>
                </div>
              )}
              {statusColor === 'red' && (
                <div className="mt-2 pt-2 border-t border-accent/[0.04]">
                  <p className="text-xs text-danger leading-relaxed">
                    对称型 NAT 无法建立公网直连。仅限局域网内使用，或尝试开启路由器 UPnP 功能。
                  </p>
                </div>
              )}
            </div>
          )}
        </div>

        <button onClick={() => setShowConnect(true)} className="btn-sm btn primary">
          连接
        </button>

        <button onClick={() => setShowSettings(true)} className="text-muted hover:text-ink transition-colors text-sm">
          ⚙
        </button>
      </header>

      {/* Peer 标签栏 */}
      {peers.length > 0 && (
        <div className="flex items-center gap-1 px-5 py-1.5 border-b border-accent/[0.03] bg-deep/20">
          {peers.map((p) => (
            <button
              key={p.id}
              onClick={() => setActivePeer(p.id)}
              className={`
                px-3 py-1 rounded text-xs font-medium transition-all duration-150
                ${activePeer === p.id
                  ? 'bg-accent/[0.08] text-accent border border-accent/15'
                  : 'text-muted hover:text-ink border border-transparent'
                }
              `}
            >
              {p.deviceName}
            </button>
          ))}
        </div>
      )}

      {/* 主内容区 */}
      <main className="flex-1 overflow-hidden">
        {currentPeer ? (
          <PeerView
            peer={currentPeer}
            onAddFiles={handleAddFiles}
            onAddFolder={handleAddFolder}
            onRemoveShare={handleRemoveShare}
            onDownload={handleDownload}
            onSpeedTest={handleSpeedTest}
            addingFolder={addingFolder}
          />
        ) : (
          <EmptyState
            onConnect={() => setShowConnect(true)}
            disconnectedPeers={disconnectedPeers}
            onReconnect={handleReconnect}
          />
        )}
      </main>

      {/* 连接弹窗 */}
      {showConnect && (
        <div className="fixed inset-0 bg-void/80 flex items-center justify-center z-50" onClick={() => setShowConnect(false)}>
          <div className="panel p-5 w-96 max-w-[90vw]" onClick={(e) => e.stopPropagation()}>
            <div className="field-label mb-3">输入连接码</div>
            <textarea
              value={connectInput}
              onChange={(e) => { setConnectInput(e.target.value); setConnectError(''); }}
              placeholder="粘贴对方的连接码..."
              className="input-field h-20 resize-none mb-3"
            />
            {connectError && <div className="text-xs text-danger mb-2">{connectError}</div>}
            <div className="flex gap-2 justify-end">
              <button onClick={() => setShowConnect(false)} className="btn text-xs">取消</button>
              <button onClick={handleConnect} disabled={connecting || !connectInput.trim()} className="btn primary text-xs">
                {connecting ? '连接中...' : '连接'}
              </button>
            </div>
          </div>
        </div>
      )}

      {showSettings && <SettingsModal onClose={() => setShowSettings(false)} />}
    </div>
  );
}

function EmptyState({ onConnect, disconnectedPeers, onReconnect }: { onConnect: () => void; disconnectedPeers: DisconnectedPeer[]; onReconnect: (id: string) => void }) {
  return (
    <div className="h-full flex items-center justify-center">
      <div className="text-center">
        <div className="w-12 h-12 mx-auto mb-4 border border-accent/10 rounded-xl flex items-center justify-center">
          <span className="text-lg text-accent/30">◇</span>
        </div>
        <p className="text-sm text-ink mb-1">暂无连接</p>
        <p className="text-xs text-muted mb-5">将连接码发给对方，或输入对方的连接码</p>
        <button onClick={onConnect} className="btn primary">输入连接码</button>

        {disconnectedPeers.length > 0 && (
          <div className="mt-6 pt-5 border-t border-accent/[0.04]">
            <p className="text-xs text-muted mb-3">历史设备</p>
            <div className="space-y-2">
              {disconnectedPeers.map((dp) => (
                <div key={dp.session_id} className="flex items-center justify-between gap-3 px-3 py-2 rounded-md bg-white/[0.01]">
                  <div className="flex items-center gap-2">
                    <div className="dot red" style={{ width: 5, height: 5 }} />
                    <span className="text-xs text-ink">{dp.device_name}</span>
                  </div>
                  <button onClick={() => onReconnect(dp.session_id)} className="btn-sm btn text-xs">
                    重连
                  </button>
                </div>
              ))}
            </div>
          </div>
        )}
      </div>
    </div>
  );
}

export default App;
