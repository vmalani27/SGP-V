'use client';

import { useState } from 'react';
import { usePathname } from 'next/navigation';
import { Package, Copy, Check, X, ChevronDown, ChevronUp, RefreshCw } from 'lucide-react';
import { useAppUpdate } from '@/lib/app-update-context';

export default function AppUpdateNotifier() {
  const pathname = usePathname();
  const { status, hasUpdate, dismissed, checking, pullingLabs, pullError, dismiss, checkNow, pullLabs } =
    useAppUpdate();
  const [copied, setCopied] = useState(false);
  const [showDetails, setShowDetails] = useState(false);

  const isHomeScreen = pathname === '/' || pathname === '/dashboard';
  if (!hasUpdate || dismissed || !isHomeScreen || !status) return null;

  const pendingImages = status.images.filter((img) => img.update_available);
  const updateCmd = status.update_command || 'labops stop && labops update && labops start';
  const labOnly = status.has_lab_updates && !status.requires_app_restart;

  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(updateCmd);
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch {}
  };

  return (
    <div className="pointer-events-auto w-[360px] max-w-[calc(100vw-2.5rem)] rounded-xl border border-amber-500/35 bg-[#14120e]/95 p-3.5 text-xs shadow-2xl text-zinc-200 backdrop-blur-md animate-in fade-in slide-in-from-bottom-3 select-none">
      <div className="flex items-start gap-2.5">
        <div className="mt-0.5 flex h-7 w-7 shrink-0 items-center justify-center rounded-lg border border-amber-500/30 bg-amber-500/15 text-amber-400">
          <Package className="h-4 w-4" />
        </div>
        <div className="min-w-0 flex-1">
          <div className="flex items-center justify-between gap-2">
            <div className="flex items-center gap-1.5 min-w-0">
              <span className="font-semibold text-white">Application Update</span>
              <span className="rounded border border-amber-500/30 bg-amber-500/15 px-1.5 py-0.5 font-mono text-[10px] text-amber-300">
                {status.release_version ? status.release_version : status.channel}
              </span>
            </div>
            <button
              type="button"
              onClick={dismiss}
              className="rounded p-0.5 text-zinc-500 hover:bg-white/[0.06] hover:text-zinc-200 cursor-pointer"
              aria-label="Dismiss application update notification"
            >
              <X className="h-3.5 w-3.5" />
            </button>
          </div>
          <p className="mt-1 text-[11px] leading-relaxed text-zinc-400">
            {labOnly
              ? `${pendingImages.length} lab image${pendingImages.length === 1 ? '' : 's'} behind upstream.`
              : `Upstream release has ${pendingImages.length} updated container image${pendingImages.length === 1 ? '' : 's'}.`}
          </p>
        </div>
      </div>

      <div className="mt-2.5 flex items-center justify-between gap-2 rounded-lg border border-white/[0.08] bg-black/40 px-2.5 py-1.5 font-mono text-[11px] text-amber-200">
        <span className="truncate">{updateCmd}</span>
        <button
          type="button"
          onClick={handleCopy}
          className="flex shrink-0 items-center gap-1 rounded px-1.5 py-0.5 text-[10px] font-sans font-medium text-zinc-300 hover:bg-white/[0.08] hover:text-white cursor-pointer"
          title="Copy CLI update command"
        >
          {copied ? <Check className="h-3 w-3 text-emerald-400" /> : <Copy className="h-3 w-3" />}
          {copied ? 'Copied' : 'Copy'}
        </button>
      </div>

      {pullError && (
        <p className="mt-2 text-[11px] text-red-400">{pullError}</p>
      )}

      {showDetails && pendingImages.length > 0 && (
        <div className="mt-2.5 max-h-32 space-y-1 overflow-y-auto rounded-lg border border-white/[0.06] bg-black/25 p-2">
          {pendingImages.map((img) => (
            <div key={img.key} className="flex items-center justify-between gap-2 text-[11px]">
              <span className="truncate text-zinc-300">{img.name}</span>
              <span className="shrink-0 rounded bg-amber-500/15 px-1.5 py-0.5 font-mono text-[10px] text-amber-300">
                {img.status}
              </span>
            </div>
          ))}
        </div>
      )}

      <div className="mt-2.5 flex items-center justify-between gap-2">
        <button
          type="button"
          onClick={() => setShowDetails((v) => !v)}
          className="flex items-center gap-1 text-[11px] text-zinc-400 hover:text-zinc-200 cursor-pointer"
        >
          {showDetails ? <ChevronUp className="h-3 w-3" /> : <ChevronDown className="h-3 w-3" />}
          {showDetails ? 'Hide images' : `${pendingImages.length} image${pendingImages.length === 1 ? '' : 's'}`}
        </button>

        <div className="flex items-center gap-1.5">
          <button
            type="button"
            onClick={checkNow}
            disabled={checking || pullingLabs}
            className="flex items-center gap-1 rounded-lg border border-white/[0.08] px-2.5 py-1 text-[11px] font-medium text-zinc-300 hover:bg-white/[0.06] disabled:opacity-50 cursor-pointer"
          >
            <RefreshCw className={`h-3 w-3 ${checking ? 'animate-spin' : ''}`} />
            Re-check
          </button>
          {labOnly && (
            <button
              type="button"
              onClick={pullLabs}
              disabled={pullingLabs || checking}
              className="rounded-lg bg-amber-500 px-2.5 py-1 text-[11px] font-medium text-zinc-950 hover:bg-amber-400 disabled:opacity-50 cursor-pointer"
            >
              {pullingLabs ? 'Pulling...' : 'Update Labs'}
            </button>
          )}
        </div>
      </div>
    </div>
  );
}
