import { useEffect, useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { Loader2, FileText, BookOpen, AlertTriangle } from 'lucide-react';
import Modal from './Modal';
import { api } from '../lib/api';
import { useWorldStore } from '../store/useWorldStore';
import { chapterSort } from '../lib/mentions';

const ACTION_LABEL = { create: 'New chapter', update: 'Updates', same: 'Unchanged' };

/**
 * A document from Apple Pages that isn't linked yet: choose whether it's a
 * whole book or one chapter, see what will change, then link it.
 * `item` is an inbox item { id, name }; `presetBookId` comes from a book page.
 */
export default function PagesLinkModal({ item, presetBookId, onClose, onDone }) {
  const navigate = useNavigate();
  const activeWorld = useWorldStore(s => s.activeWorld);
  const books = useWorldStore(s => s.books);
  const stories = useWorldStore(s => s.stories);
  const reloadWriting = useWorldStore(s => s.reloadWriting);

  const nameMatch = books.find(b => b.name?.trim().toLowerCase() === item.name.trim().toLowerCase());
  const [mode, setMode] = useState('book');
  const [bookId, setBookId] = useState(presetBookId || nameMatch?.id || '');
  const [newBook, setNewBook] = useState(item.name);
  const [chBookId, setChBookId] = useState(presetBookId || '');
  const [storyId, setStoryId] = useState('');
  const [plan, setPlan] = useState(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const link = useMemo(() => (mode === 'book'
    ? { world: activeWorld, mode, bookId, newBook: bookId ? '' : newBook }
    : { world: activeWorld, mode, bookId: chBookId, storyId }), [mode, activeWorld, bookId, newBook, chBookId, storyId]);

  const bookChapters = useMemo(() => stories.filter(s => (chBookId ? s.bookId === chBookId : !s.bookId)).sort(chapterSort), [stories, chBookId]);

  useEffect(() => {
    let stale = false;
    const t = setTimeout(async () => {
      try {
        const res = await api.pagesPlan(item.id, link);
        if (!stale) { setPlan(res.plan); setError(''); }
      } catch (e) {
        if (!stale) { setPlan(null); setError(e.message); }
      }
    }, 250);
    return () => { stale = true; clearTimeout(t); };
  }, [item.id, link]);

  const apply = async () => {
    setBusy(true);
    try {
      const { result } = await api.pagesLink(item.id, link);
      await reloadWriting();
      window.dispatchEvent(new CustomEvent('wb-save-flash', { detail: { label: `Linked “${item.name}”` } }));
      onDone?.();
      if (result?.bookId) navigate(`/books/${result.bookId}`);
    } catch (e) {
      setError(e.message);
      setBusy(false);
    }
  };

  const discard = async () => {
    if (!window.confirm(`Discard “${item.name}”? Nothing in your world changes. Sending it from Pages again brings it back.`)) return;
    await api.pagesDiscard(item.id).catch(() => {});
    onDone?.();
  };

  const updates = plan?.items?.filter(i => i.action === 'update').length || 0;

  return (
    <Modal title="New document from Pages" onClose={onClose} size="lg">
      <div className="space-y-5">
        <div className="flex items-center gap-3">
          <span className="grid size-9 shrink-0 place-items-center rounded-lg bg-muted text-muted-foreground"><FileText size={18} /></span>
          <div className="min-w-0">
            <p className="text-sm font-semibold text-foreground truncate">{item.name}</p>
            <p className="text-xs text-muted-foreground">Goes into the world “{activeWorld}”. Later syncs of this document apply straight away.</p>
          </div>
        </div>

        <div className="tabs w-full" role="tablist">
          <button role="tab" aria-selected={mode === 'book'} onClick={() => setMode('book')} className="tab flex-1">A whole book</button>
          <button role="tab" aria-selected={mode === 'chapter'} onClick={() => setMode('chapter')} className="tab flex-1">One chapter</button>
        </div>

        {mode === 'book' ? (
          <div className="space-y-2">
            <p className="text-xs text-muted-foreground">Chapters are split at each heading like “Chapter 3” or “Prologue” (or at Heading 1 / Title styles if there are none).</p>
            <select value={bookId} onChange={e => setBookId(e.target.value)} className="input h-9 w-full" aria-label="Book">
              <option value="">New book…</option>
              {books.map(b => <option key={b.id} value={b.id}>{b.name}{b.pagesDoc ? ' (synced from another document)' : ''}</option>)}
            </select>
            {!bookId && <input value={newBook} onChange={e => setNewBook(e.target.value)} placeholder="Book name" className="input h-9 w-full" />}
          </div>
        ) : (
          <div className="grid gap-2 sm:grid-cols-2">
            <select value={chBookId} onChange={e => { setChBookId(e.target.value); setStoryId(''); }} className="input h-9" aria-label="Book">
              <option value="">No book (a standalone story)</option>
              {books.map(b => <option key={b.id} value={b.id}>{b.name}</option>)}
            </select>
            <select value={storyId} onChange={e => setStoryId(e.target.value)} className="input h-9" aria-label="Chapter">
              <option value="">New chapter</option>
              {bookChapters.map(c => <option key={c.id} value={c.id}>{c.chapterNumber != null ? `${c.chapterNumber}. ` : ''}{c.name}</option>)}
            </select>
          </div>
        )}

        <div className="rounded-lg ring-1 ring-border overflow-hidden">
          <div className="px-3 py-2 bg-surface border-b border-border flex items-center justify-between">
            <span className="section-label">What will happen</span>
            {!plan && !error && <Loader2 size={14} className="animate-spin text-muted-foreground" />}
          </div>
          {error && <p className="px-3 py-3 text-sm text-destructive">{error}</p>}
          {plan && (
            <div className="max-h-72 overflow-y-auto divide-y divide-border">
              {plan.items.map((it, i) => (
                <div key={i} className="px-3 py-2 flex items-center gap-3 text-sm">
                  <span className="w-6 shrink-0 text-right text-xs tabular-nums text-muted-foreground">{it.number || ''}</span>
                  <span className="flex-1 min-w-0 truncate text-foreground">{it.title}</span>
                  <span className="text-xs tabular-nums text-muted-foreground shrink-0">{it.words.toLocaleString()} w</span>
                  <span className={`text-xs shrink-0 w-40 truncate text-right ${it.action === 'create' ? 'text-brand' : it.action === 'update' ? 'text-amber-500' : 'text-muted-foreground'}`}>
                    {ACTION_LABEL[it.action]}{it.action === 'update' ? ` “${it.oldName}”` : ''}
                  </span>
                </div>
              ))}
              {plan.kept?.map(k => (
                <div key={k.storyId} className="px-3 py-2 flex items-center gap-3 text-sm text-muted-foreground">
                  <BookOpen size={13} className="ml-1.5 shrink-0" />
                  <span className="flex-1 truncate">{k.name}</span>
                  <span className="text-xs">Not in the document, kept as it is</span>
                </div>
              ))}
              {plan.threads?.length > 0 && (
                <p className="px-3 py-2 text-xs text-muted-foreground">
                  {plan.threads.length} plot thread {plan.threads.length === 1 ? 'change' : 'changes'} from comments ({plan.threads.map(t => `${t.action === 'open' ? 'opens' : 'pays off'} “${t.name}”`).join(', ')}).
                </p>
              )}
              {plan.frontMatterWords > 0 && (
                <p className="px-3 py-2 text-xs text-muted-foreground">{plan.frontMatterWords} words before the first chapter (a title page) are left out.</p>
              )}
            </div>
          )}
        </div>

        {updates > 0 && (
          <p className="flex gap-2 text-xs text-muted-foreground">
            <AlertTriangle size={14} className="shrink-0 text-amber-500" />
            The text of {updates} existing {updates === 1 ? 'chapter is' : 'chapters are'} replaced with the Pages version, and they become read-only here (the previous text is kept in a .bak file). Notes, threads and chapter details stay.
          </p>
        )}

        <div className="flex flex-wrap items-center justify-end gap-2 pt-1">
          <button type="button" onClick={discard} className="btn btn-ghost mr-auto text-muted-foreground">Discard</button>
          <button type="button" onClick={onClose} className="btn btn-outline">Later</button>
          <button type="button" onClick={apply} disabled={!plan || busy} className="btn btn-primary">
            {busy && <Loader2 className="animate-spin" />} Link and sync
          </button>
        </div>
      </div>
    </Modal>
  );
}
