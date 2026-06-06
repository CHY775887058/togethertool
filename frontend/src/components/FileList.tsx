import { useState } from 'react';

function FileList({ files, onSelectionChange }: {
  files: { id: string; name: string; size: number; isDir: boolean }[];
  onSelectionChange: (ids: string[]) => void;
}) {
  const [selected, setSelected] = useState<Set<string>>(new Set());

  const toggle = (id: string) => {
    const next = new Set(selected);
    if (next.has(id)) next.delete(id); else next.add(id);
    setSelected(next);
    onSelectionChange(Array.from(next));
  };

  const toggleAll = () => {
    if (selected.size === files.length) { setSelected(new Set()); onSelectionChange([]); }
    else { const all = new Set(files.map((f) => f.id)); setSelected(all); onSelectionChange(Array.from(all)); }
  };

  const fmt = (b: number) => {
    if (b === 0) return '—';
    if (b < 1024) return `${b} B`;
    if (b < 1048576) return `${(b / 1024).toFixed(1)} KB`;
    if (b < 1073741824) return `${(b / 1048576).toFixed(1)} MB`;
    return `${(b / 1073741824).toFixed(1)} GB`;
  };

  return (
    <div>
      <div className="flex items-center justify-between mb-1.5">
        <span className="text-xs text-subtle">{files.length} 个文件</span>
        <button onClick={toggleAll} className="text-xs text-accent/30 hover:text-accent/60 transition-colors">
          {selected.size === files.length ? '取消全选' : '全选'}
        </button>
      </div>
      <div className="space-y-0.5">
        {files.map((f) => (
          <button key={f.id} onClick={() => toggle(f.id)}
            className={`w-full flex items-center gap-2.5 px-2.5 py-1.5 rounded-md transition-all duration-150 text-left
              ${selected.has(f.id) ? 'bg-accent/[0.06] border border-accent/15' : 'border border-transparent hover:bg-white/[0.02]'}`}
          >
            <div className={`w-3 h-3 rounded border flex items-center justify-center flex-shrink-0 transition-colors
              ${selected.has(f.id) ? 'border-accent bg-accent/15' : 'border-white/10'}`}>
              {selected.has(f.id) && <div className="w-1.5 h-1.5 bg-accent rounded-sm" />}
            </div>
            <span className="text-subtle text-xs flex-shrink-0">{f.isDir ? '◈' : '◇'}</span>
            <span className="font-mono text-xs text-muted truncate flex-1">{f.name}</span>
            <span className="font-mono text-xs text-subtle flex-shrink-0">{fmt(f.size)}</span>
          </button>
        ))}
      </div>
    </div>
  );
}

export default FileList;
