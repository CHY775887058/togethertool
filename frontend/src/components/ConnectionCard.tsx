import { useState } from 'react';
import { QRCodeSVG } from 'qrcode.react';

function ConnectionCard({ cardText }: { cardText: string }) {
  const [showQR, setShowQR] = useState(false);
  const [copied, setCopied] = useState(false);

  const handleCopy = async () => {
    try { await navigator.clipboard.writeText(cardText); setCopied(true); setTimeout(() => setCopied(false), 2000); } catch {}
  };

  return (
    <div className="panel p-5">
      <div className="field-label mb-2">连接卡片</div>
      <div className="bg-void/50 rounded-lg p-3 mb-3 border border-accent/[0.04]">
        <div className="font-mono text-xs text-accent/60 leading-relaxed break-all max-h-20 overflow-y-auto">
          {cardText}
        </div>
      </div>
      <div className="flex gap-2.5">
        <button onClick={handleCopy} className="btn text-xs flex-1">{copied ? '已复制' : '复制'}</button>
        <button onClick={() => setShowQR(!showQR)} className="btn text-xs flex-1">{showQR ? '隐藏二维码' : '显示二维码'}</button>
      </div>
      {showQR && (
        <div className="mt-4 flex justify-center">
          <div className="bg-white p-2.5 rounded-lg">
            <QRCodeSVG value={cardText} size={140} level="M" />
          </div>
        </div>
      )}
    </div>
  );
}

export default ConnectionCard;
