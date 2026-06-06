import { useState, useEffect } from 'react';
import { GetConfig, SaveConfig } from '../wailsjs/go/main/App';

function SettingsModal({ onClose }: { onClose: () => void }) {
  const [deviceName, setDeviceName] = useState('');
  const [listenPort, setListenPort] = useState(0);
  const [downloadDir, setDownloadDir] = useState('');
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);

  useEffect(() => {
    const load = async () => {
      try {
        const c = await GetConfig();
        setDeviceName(c?.device_name || '');
        setListenPort(c?.listen_port || 0);
        setDownloadDir(c?.download_dir || '');
      } catch {}
    };
    load();
  }, []);

  const handleSave = async () => {
    try { setSaving(true); await SaveConfig(deviceName, listenPort, downloadDir); setSaved(true); setTimeout(() => setSaved(false), 1500); }
    catch {} finally { setSaving(false); }
  };

  return (
    <div className="fixed inset-0 bg-void/80 flex items-center justify-center z-50" onClick={onClose}>
      <div className="panel p-5 w-80 max-w-[90vw]" onClick={(e) => e.stopPropagation()}>
        <div className="flex items-center justify-between mb-4">
          <span className="text-sm font-medium text-ink">设置</span>
          <button onClick={onClose} className="text-subtle hover:text-muted transition-colors text-xs">✕</button>
        </div>
        <div className="space-y-4">
          <div>
            <div className="field-label mb-1">设备名称</div>
            <input type="text" value={deviceName} onChange={(e) => setDeviceName(e.target.value)} className="input-field" />
          </div>
          <div>
            <div className="field-label mb-1">监听端口</div>
            <input type="number" value={listenPort || ''} onChange={(e) => setListenPort(parseInt(e.target.value) || 0)} className="input-field" placeholder="0 = 自动" />
          </div>
          <div>
            <div className="field-label mb-1">下载目录</div>
            <input type="text" value={downloadDir} onChange={(e) => setDownloadDir(e.target.value)} className="input-field" />
          </div>
        </div>
        <div className="mt-5 flex items-center gap-2">
          <button onClick={handleSave} disabled={saving} className="btn primary text-xs">
            {saving ? '保存中...' : '保存'}
          </button>
          {saved && <span className="text-xs text-mint">已保存</span>}
        </div>
      </div>
    </div>
  );
}

export default SettingsModal;
