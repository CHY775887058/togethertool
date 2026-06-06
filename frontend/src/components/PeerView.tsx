import { useState } from 'react';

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

interface PeerViewProps {
  peer: Peer;
  onAddFiles: () => void;
  onAddFolder: () => void;
  onRemoveShare: (itemId: string) => void;
  onDownload: (itemIds: string[]) => void;
  onSpeedTest: () => void;
  addingFolder: boolean;
}

// 构建树形节点
interface TreeNode {
  name: string;
  fullPath: string;
  isDir: boolean;
  size: number;
  fileIndex: number;
  children: TreeNode[];
}

function buildTree(files: FileEntry[]): TreeNode[] {
  const root: TreeNode[] = [];
  for (const f of files) {
    const parts = f.relative_path.split('/');
    let current = root;
    for (let i = 0; i < parts.length; i++) {
      const part = parts[i];
      const isLast = i === parts.length - 1;
      const fullPath = parts.slice(0, i + 1).join('/');
      let existing = current.find((n) => n.name === part);
      if (!existing) {
        existing = {
          name: part,
          fullPath,
          isDir: isLast ? f.is_dir : true,
          size: isLast ? f.size : 0,
          fileIndex: f.index,
          children: [],
        };
        current.push(existing);
      }
      if (isLast) {
        existing.isDir = f.is_dir;
        existing.size = f.size;
        existing.fileIndex = f.index;
      }
      current = existing.children;
    }
  }
  // 排序：文件夹在前，文件在后
  const sortNodes = (nodes: TreeNode[]) => {
    nodes.sort((a, b) => {
      if (a.isDir !== b.isDir) return a.isDir ? -1 : 1;
      return a.name.localeCompare(b.name);
    });
    for (const n of nodes) sortNodes(n.children);
  };
  sortNodes(root);
  return root;
}

function PeerView({ peer, onAddFiles, onAddFolder, onRemoveShare, onDownload, onSpeedTest, addingFolder }: PeerViewProps) {
  const [expandedFolders, setExpandedFolders] = useState<Set<string>>(new Set());
  const [selectedFiles, setSelectedFiles] = useState<Set<string>>(new Set());

  const fmt = (b: number) => {
    if (b === 0) return '';
    if (b < 1024) return `${b} B`;
    if (b < 1048576) return `${(b / 1024).toFixed(1)} KB`;
    if (b < 1073741824) return `${(b / 1048576).toFixed(1)} MB`;
    return `${(b / 1073741824).toFixed(1)} GB`;
  };

  const fmtSpeed = (bps: number) => {
    if (bps >= 1073741824) return `${(bps / 1073741824).toFixed(1)} GB/s`;
    if (bps >= 1048576) return `${(bps / 1048576).toFixed(1)} MB/s`;
    if (bps >= 1024) return `${(bps / 1024).toFixed(1)} KB/s`;
    return `${bps} B/s`;
  };

  const handleDownloadAll = () => {
    const ids = peer.theirShares.map((f) => f.id);
    if (ids.length > 0) onDownload(ids);
  };

  const handleDownloadOne = (id: string) => {
    onDownload([id]);
  };

  const toggleFolder = (itemId: string) => {
    setExpandedFolders((prev) => {
      const next = new Set(prev);
      if (next.has(itemId)) {
        next.delete(itemId);
      } else {
        next.add(itemId);
      }
      return next;
    });
  };

  const toggleFileSelection = (fileKey: string) => {
    setSelectedFiles((prev) => {
      const next = new Set(prev);
      if (next.has(fileKey)) {
        next.delete(fileKey);
      } else {
        next.add(fileKey);
      }
      return next;
    });
  };

  const handleSelectiveDownload = () => {
    const itemIds = new Set<string>();
    for (const key of selectedFiles) {
      const itemId = key.split(':')[0];
      itemIds.add(itemId);
    }
    if (itemIds.size > 0) {
      onDownload(Array.from(itemIds));
    }
  };

  const connLabel = peer.connInfo
    ? ` · ${peer.connInfo.protocol} · ${peer.connInfo.network === 'LAN' ? '局域网' : '广域网'} · ${peer.connInfo.remote_addr}`
    : '';

  const speedTestLabel = peer.speedTest?.running
    ? '测速中...'
    : peer.speedTest?.downloadSpeed || peer.speedTest?.uploadSpeed
      ? `↓${fmtSpeed(peer.speedTest?.downloadSpeed || 0)} ↑${fmtSpeed(peer.speedTest?.uploadSpeed || 0)}`
      : null;

  return (
    <div className="h-full flex">
      {/* 左栏：我的分享 */}
      <div className="w-1/2 flex flex-col border-r border-accent/[0.03] min-w-0">
        <div className="flex items-center justify-between px-5 py-3 border-b border-accent/[0.03]">
          <div className="flex items-center gap-2 min-w-0">
            <span className="text-xs font-medium text-ink truncate">我的分享{connLabel}</span>
            {peer.myShares.length > 0 && (
              <span className="text-xs text-muted flex-shrink-0">{peer.myShares.length} 项</span>
            )}
          </div>
          <div className="flex gap-1.5 flex-shrink-0">
            <button onClick={onAddFiles} className="btn-sm btn">添加文件</button>
            <button onClick={onAddFolder} disabled={addingFolder} className="btn-sm btn">
              {addingFolder ? '扫描中...' : '添加文件夹'}
            </button>
          </div>
        </div>
        <div className="flex-1 overflow-y-auto px-5 py-3">
          {peer.myShares.length === 0 ? (
            <div className="h-full flex items-center justify-center">
              <p className="text-xs text-muted">选择文件或文件夹开始分享</p>
            </div>
          ) : (
            <div className="space-y-1.5">
              {peer.myShares.map((f) => (
                <ShareRow key={f.id} item={f} fmt={fmt} onRemove={() => onRemoveShare(f.id)} />
              ))}
            </div>
          )}
        </div>
      </div>

      {/* 右栏：对方的分享 */}
      <div className="w-1/2 flex flex-col min-w-0">
        <div className="flex items-center justify-between px-5 py-3 border-b border-accent/[0.03]">
          <div className="flex items-center gap-2 min-w-0">
            <span className="text-xs font-medium text-ink truncate">{peer.deviceName} 的分享</span>
            {peer.theirShares.length > 0 && (
              <span className="text-xs text-muted flex-shrink-0">{peer.theirShares.length} 项</span>
            )}
            {speedTestLabel && (
              <span className="text-xs text-accent font-mono flex-shrink-0">{speedTestLabel}</span>
            )}
          </div>
          <div className="flex gap-1.5 items-center flex-shrink-0">
            <button onClick={onSpeedTest} disabled={peer.speedTest?.running} className="btn-sm btn">
              {peer.speedTest?.running ? '测速中...' : '测速'}
            </button>
            {peer.theirShares.length > 0 && (
              selectedFiles.size > 0 ? (
                <button onClick={handleSelectiveDownload} className="btn-sm btn success">
                  选择下载 ({selectedFiles.size})
                </button>
              ) : (
                <button onClick={handleDownloadAll} className="btn-sm btn success">全部下载</button>
              )
            )}
          </div>
        </div>
        <div className="flex-1 overflow-y-auto px-5 py-3">
          {peer.theirShares.length === 0 ? (
            <div className="h-full flex items-center justify-center">
              <p className="text-xs text-muted">等待对方分享文件</p>
            </div>
          ) : (
            <div className="space-y-1.5">
              {peer.theirShares.map((f) => (
                <PeerShareRow
                  key={f.id}
                  item={f}
                  fmt={fmt}
                  onDownload={() => handleDownloadOne(f.id)}
                  expanded={expandedFolders.has(f.id)}
                  onToggleExpand={() => toggleFolder(f.id)}
                  selectedFiles={selectedFiles}
                  onToggleFile={toggleFileSelection}
                />
              ))}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

function ShareRow({ item, fmt, onRemove }: { item: SharedItem; fmt: (b: number) => string; onRemove: () => void }) {
  return (
    <div className="flex items-center gap-2.5 px-2.5 py-2 rounded-md hover:bg-white/[0.015] transition-colors group">
      <span className="text-muted text-xs flex-shrink-0">{item.is_dir ? '◈' : '◇'}</span>
      <div className="flex-1 min-w-0">
        <div className="flex items-center justify-between gap-2">
          <span className="font-mono text-xs text-ink truncate">{item.name}</span>
          <div className="flex items-center gap-2 flex-shrink-0">
            {item.file_count > 0 && <span className="text-xs text-muted">{item.file_count} 文件</span>}
            {fmt(item.size) && <span className="font-mono text-xs text-muted">{fmt(item.size)}</span>}
          </div>
        </div>
        {item.status === 'transferring' && item.progress !== undefined && (
          <div className="mt-1">
            <div className="progress-track">
              <div className="progress-fill" style={{ width: `${Math.min(item.progress, 100)}%` }} />
            </div>
            <div className="flex justify-between mt-0.5">
              <span className="font-mono text-xs text-muted">{item.speed || ''}</span>
              <span className="font-mono text-xs text-accent/40">{Math.round(item.progress)}%</span>
            </div>
          </div>
        )}
        {item.status === 'done' && (
          <span className="text-xs text-mint">已完成</span>
        )}
        {item.status === 'error' && (
          <span className="text-xs text-danger">传输失败</span>
        )}
      </div>
      <button
        onClick={onRemove}
        className="text-muted hover:text-danger text-xs opacity-0 group-hover:opacity-100 transition-opacity flex-shrink-0"
        title="取消共享"
      >
        ✕
      </button>
    </div>
  );
}

// 树形节点渲染
function TreeNodeRow({
  node,
  itemId,
  depth,
  selectedFiles,
  onToggleFile,
}: {
  node: TreeNode;
  itemId: string;
  depth: number;
  selectedFiles: Set<string>;
  onToggleFile: (key: string) => void;
}) {
  const fileKey = `${itemId}:${node.fileIndex}`;
  const isSelected = selectedFiles.has(fileKey);

  return (
    <>
      <div
        className="flex items-center gap-1.5 px-1.5 py-0.5 rounded hover:bg-white/[0.01] transition-colors"
        style={{ paddingLeft: `${depth * 16 + 6}px` }}
      >
        {!node.isDir && (
          <input
            type="checkbox"
            checked={isSelected}
            onChange={() => onToggleFile(fileKey)}
            className="w-3 h-3 accent-[#4fd1c5] cursor-pointer flex-shrink-0"
          />
        )}
        <span className="text-muted text-xs flex-shrink-0">{node.isDir ? '◈' : '◇'}</span>
        <span className={`font-mono text-xs truncate flex-1 min-w-0 ${node.isDir ? 'text-ink/70' : 'text-ink'}`}>
          {node.name}
        </span>
        {!node.isDir && node.size > 0 && (
          <span className="font-mono text-xs text-muted flex-shrink-0">{formatSize(node.size)}</span>
        )}
      </div>
      {node.children.map((child) => (
        <TreeNodeRow
          key={child.fullPath}
          node={child}
          itemId={itemId}
          depth={depth + 1}
          selectedFiles={selectedFiles}
          onToggleFile={onToggleFile}
        />
      ))}
    </>
  );
}

function formatSize(b: number): string {
  if (b < 1024) return `${b} B`;
  if (b < 1048576) return `${(b / 1024).toFixed(1)} KB`;
  if (b < 1073741824) return `${(b / 1048576).toFixed(1)} MB`;
  return `${(b / 1073741824).toFixed(1)} GB`;
}

function PeerShareRow({
  item,
  fmt,
  onDownload,
  expanded,
  onToggleExpand,
  selectedFiles,
  onToggleFile,
}: {
  item: SharedItem;
  fmt: (b: number) => string;
  onDownload: () => void;
  expanded: boolean;
  onToggleExpand: () => void;
  selectedFiles: Set<string>;
  onToggleFile: (key: string) => void;
}) {
  const isFolder = item.is_dir && item.files && item.files.length > 0;
  const tree = isFolder && expanded ? buildTree(item.files!) : null;

  return (
    <div>
      <div className="flex items-center gap-2.5 px-2.5 py-2 rounded-md hover:bg-white/[0.015] transition-colors">
        <span
          className={`text-muted text-xs cursor-pointer select-none flex-shrink-0 ${isFolder ? 'hover:text-ink' : ''}`}
          onClick={isFolder ? onToggleExpand : undefined}
        >
          {isFolder ? (expanded ? '▾' : '▸') : (item.is_dir ? '◈' : '◇')}
        </span>
        <div className="flex-1 min-w-0">
          <div className="flex items-center justify-between gap-2">
            <span
              className={`font-mono text-xs text-ink truncate ${isFolder ? 'cursor-pointer hover:text-accent' : ''}`}
              onClick={isFolder ? onToggleExpand : undefined}
            >
              {item.name}
            </span>
            <div className="flex items-center gap-2 flex-shrink-0">
              {item.file_count > 0 && <span className="text-xs text-muted">{item.file_count} 文件</span>}
              {fmt(item.size) && <span className="font-mono text-xs text-muted">{fmt(item.size)}</span>}
            </div>
          </div>
          {item.status === 'transferring' && item.progress !== undefined && (
            <div className="mt-1">
              <div className="progress-track">
                <div className="progress-fill" style={{ width: `${Math.min(item.progress, 100)}%` }} />
              </div>
              <div className="flex justify-between mt-0.5">
                <span className="font-mono text-xs text-muted">{item.speed || ''}</span>
                <span className="font-mono text-xs text-accent/40">{Math.round(item.progress)}%</span>
              </div>
            </div>
          )}
          {item.status === 'done' && (
            <span className="text-xs text-mint">已完成</span>
          )}
        </div>
        {(!item.status || item.status === 'pending') && (
          <button onClick={onDownload} className="btn-sm btn success text-xs flex-shrink-0">下载</button>
        )}
      </div>
      {/* 树形展开 */}
      {isFolder && expanded && tree && (
        <div className="ml-4 border-l border-accent/[0.04] py-0.5 overflow-x-hidden">
          {tree.map((node) => (
            <TreeNodeRow
              key={node.fullPath}
              node={node}
              itemId={item.id}
              depth={0}
              selectedFiles={selectedFiles}
              onToggleFile={onToggleFile}
            />
          ))}
        </div>
      )}
    </div>
  );
}

export default PeerView;
