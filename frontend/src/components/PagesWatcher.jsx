import { useCallback, useEffect, useRef, useState } from 'react';
import { FileText, X } from 'lucide-react';
import { api } from '../lib/api';
import { useWorldStore } from '../store/useWorldStore';
import PagesLinkModal from './PagesLinkModal';

const POLL_MS = 10_000;

/**
 * Keeps the app in step with Apple Pages while it's open beside it: when the
 * Shortcut syncs a document, chapters reload; when a new document arrives,
 * a banner asks where it goes.
 */
export default function PagesWatcher() {
  const reloadWriting = useWorldStore(s => s.reloadWriting);
  const lastSync = useRef(null);
  const [waiting, setWaiting] = useState([]);
  const [hidden, setHidden] = useState(false);
  const [linking, setLinking] = useState(null);

  const check = useCallback(async () => {
    if (document.visibilityState !== 'visible') return;
    let status;
    try { status = await api.pagesStatus(); } catch { return; }
    if (lastSync.current !== null && status.lastSync && status.lastSync !== lastSync.current) {
      await reloadWriting();
      window.dispatchEvent(new CustomEvent('wb-save-flash', { detail: { label: 'Updated from Pages' } }));
    }
    lastSync.current = status.lastSync || 0;
    if (status.inbox > 0) {
      const { items } = await api.pagesInbox().catch(() => ({ items: [] }));
      setWaiting(items || []);
    } else {
      setWaiting([]);
    }
  }, [reloadWriting]);

  useEffect(() => {
    const first = setTimeout(check, 1500); // after the first screen is up
    const id = setInterval(check, POLL_MS);
    const onVisible = () => { if (document.visibilityState === 'visible') check(); };
    document.addEventListener('visibilitychange', onVisible);
    window.addEventListener('focus', check);
    return () => {
      clearTimeout(first);
      clearInterval(id);
      document.removeEventListener('visibilitychange', onVisible);
      window.removeEventListener('focus', check);
    };
  }, [check]);

  const first = waiting[0];
  return (
    <>
      {first && !hidden && !linking && (
        <div className="fixed z-40 right-4 bottom-4 max-md:left-4 max-md:bottom-[calc(env(safe-area-inset-bottom)+4.5rem)] md:w-96 card shadow-md p-3 flex items-center gap-3 animate-menu">
          <FileText size={18} className="shrink-0 text-muted-foreground" />
          <div className="flex-1 min-w-0">
            <p className="text-sm font-medium text-foreground truncate">“{first.name}” arrived from Pages</p>
            <p className="text-xs text-muted-foreground">{waiting.length > 1 ? `${waiting.length} documents are waiting. ` : ''}Choose which book or chapter it is.</p>
          </div>
          <button type="button" onClick={() => setLinking(first)} className="btn btn-primary btn-sm">Set up</button>
          <button type="button" onClick={() => setHidden(true)} className="btn btn-ghost btn-icon btn-sm" aria-label="Hide"><X /></button>
        </div>
      )}
      {linking && (
        <PagesLinkModal
          item={linking}
          onClose={() => setLinking(null)}
          onDone={() => { setLinking(null); setHidden(false); check(); }}
        />
      )}
    </>
  );
}
