import { useEffect, useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { Loader2, Plus, Trash2, Check, RotateCcw } from 'lucide-react';
import { useWorldStore } from '../store/useWorldStore';
import { findNewNames, TYPE_LABEL, entityPath } from '../lib/mentions';
import { useTracked, useIgnoredNames, useBookThreads, chapterLabel } from '../lib/useTracked';
import { NewNameRow } from './TrackerBits';

// After this many chapters without them, a regular is flagged as gone quiet.
const QUIET_AFTER = 4;

/** Who appears where across the book, and who has gone quiet. */
export function BookCast({ book, chapters }) {
  const navigate = useNavigate();
  const ensureStoryContent = useWorldStore(s => s.ensureStoryContent);
  useEffect(() => { ensureStoryContent(); }, [ensureStoryContent]);
  const { matcher, byKey } = useTracked();
  const [ignored, ignore] = useIgnoredNames(book, null);
  const [type, setType] = useState('characters');
  const [quietOnly, setQuietOnly] = useState(false);

  const loaded = chapters.every(c => c.content !== undefined);
  const perChapter = useMemo(() => chapters.map(c => matcher.count(c.content || '')), [chapters, matcher]);

  const rows = useMemo(() => {
    const n = chapters.length;
    const seen = new Map();
    perChapter.forEach((hits, i) => {
      for (const [key, h] of hits) {
        if (!seen.has(key)) seen.set(key, { key, idx: [], mentions: 0 });
        const r = seen.get(key);
        r.idx.push(i);
        r.mentions += h.count;
      }
    });
    return [...seen.values()]
      .map(r => {
        const e = byKey.get(r.key);
        if (!e) return null;
        const last = r.idx[r.idx.length - 1];
        const gap = n - 1 - last;
        return { ...r, ...e, first: r.idx[0], last, gap, quiet: r.idx.length >= 2 && gap >= QUIET_AFTER, inChapters: new Set(r.idx) };
      })
      .filter(Boolean)
      .sort((a, b) => b.idx.length - a.idx.length || b.mentions - a.mentions);
  }, [perChapter, byKey, chapters.length]);

  const types = useMemo(() => [...new Set(rows.map(r => r.type))], [rows]);
  const shown = rows.filter(r => (type === 'all' || r.type === type) && (!quietOnly || r.quiet));
  const quietCount = rows.filter(r => (type === 'all' || r.type === type) && r.quiet).length;

  const newNames = useMemo(() => {
    if (!loaded) return [];
    const text = chapters.map(c => c.content || '').join('\n');
    return findNewNames(text, matcher, ignored).filter(n => n.count >= 3).slice(0, 25);
  }, [loaded, chapters, matcher, ignored]);

  if (!loaded) {
    return <div className="flex items-center justify-center gap-2 py-16 text-sm text-muted-foreground"><Loader2 className="animate-spin" size={16} /> Reading chapters…</div>;
  }

  const cell = chapters.length > 40 ? 'w-1.5' : 'w-2.5';

  return (
    <div className="p-4 sm:p-6 space-y-6">
      <div className="flex flex-wrap items-center gap-2">
        <div className="tabs" role="tablist">
          {['characters', ...types.filter(t => t !== 'characters'), 'all'].map(t => (
            <button key={t} role="tab" aria-selected={type === t} onClick={() => setType(t)} className="tab">{t === 'all' ? 'All' : TYPE_LABEL[t]}</button>
          ))}
        </div>
        <button type="button" onClick={() => setQuietOnly(q => !q)} aria-pressed={quietOnly}
          className={`btn btn-sm ${quietOnly ? 'btn-primary' : 'btn-outline'}`}>
          Gone quiet {quietCount > 0 && <span className="tabular-nums">({quietCount})</span>}
        </button>
      </div>

      {shown.length === 0 ? (
        <p className="py-8 text-center text-sm text-muted-foreground">
          {quietOnly ? `Nobody has been missing for ${QUIET_AFTER}+ chapters.` : 'No entries from this world are named in these chapters yet.'}
        </p>
      ) : (
        <div className="card divide-y divide-border overflow-hidden">
          {shown.map(r => (
            <div key={r.key} className="px-4 py-2.5 flex flex-wrap items-center gap-x-4 gap-y-1.5">
              <button type="button" onClick={() => navigate(entityPath(r.type, r.entity))} className="min-w-[8rem] flex-1 text-left text-sm font-medium text-foreground hover:underline truncate">
                {r.entity.name}
              </button>
              <div className="flex items-center gap-px" aria-label={`Appears in ${r.idx.length} of ${chapters.length} chapters`}>
                {chapters.map((c, i) => (
                  <button key={c.id} type="button" title={`${chapterLabel(c, i)} · ${c.name}`} onClick={() => navigate(`/stories/${c.id}`)}
                    className={`${cell} h-3.5 rounded-[2px] ${r.inChapters.has(i) ? (r.quiet ? 'bg-amber-500' : 'bg-brand') : 'bg-muted'}`} />
                ))}
              </div>
              <div className="flex items-center gap-3 text-xs text-muted-foreground tabular-nums">
                <span title="Chapters they appear in">{r.idx.length} ch</span>
                <span>last {chapterLabel(chapters[r.last], r.last)}</span>
                {r.quiet
                  ? <span className="text-amber-500">quiet for {r.gap}</span>
                  : r.gap > 0 && <span>{r.gap} ago</span>}
              </div>
            </div>
          ))}
        </div>
      )}

      <section>
        <div className="flex items-baseline gap-2 mb-2">
          <h3 className="section-title">Not in your world yet</h3>
          <span className="text-xs text-muted-foreground">Names used 3+ times in this book</span>
        </div>
        {newNames.length === 0
          ? <p className="text-sm text-muted-foreground">No new names spotted.</p>
          : <div className="card divide-y divide-border">{newNames.map(n => <NewNameRow key={n.name} name={n.name} count={n.count} onIgnore={ignore} />)}</div>}
      </section>
    </div>
  );
}

/** Every plot thread in the book: still open, and paid off. */
export function BookThreads({ book, chapters }) {
  const navigate = useNavigate();
  const addEntity = useWorldStore(s => s.addEntity);
  const updateEntity = useWorldStore(s => s.updateEntity);
  const deleteEntity = useWorldStore(s => s.deleteEntity);
  const threads = useBookThreads(book, null);
  const [draft, setDraft] = useState('');
  const [openedIn, setOpenedIn] = useState('');

  const index = useMemo(() => new Map(chapters.map((c, i) => [c.id, i])), [chapters]);
  const label = (id) => { const i = index.get(id); return i == null ? '—' : chapterLabel(chapters[i], i); };
  const byOpened = (a, b) => (index.get(a.openedIn) ?? 1e9) - (index.get(b.openedIn) ?? 1e9);
  const open = threads.filter(t => t.status !== 'resolved').sort(byOpened);
  const done = threads.filter(t => t.status === 'resolved').sort(byOpened);

  const add = async (e) => {
    e.preventDefault();
    const name = draft.trim();
    if (!name) return;
    await addEntity('threads', { name, bookId: book.id, status: 'open', openedIn: openedIn || chapters[chapters.length - 1]?.id || '', source: 'app' });
    setDraft('');
  };
  const remove = async (t) => {
    if (window.confirm(`Delete the thread “${t.name}”?`)) await deleteEntity('threads', t.id);
  };
  const rename = async (t) => {
    const name = window.prompt('Thread name', t.name);
    if (name && name.trim() && name.trim() !== t.name) await updateEntity('threads', t.id, { name: name.trim() });
  };

  const chapterLink = (id) => id && index.has(id)
    ? <button type="button" onClick={() => navigate(`/stories/${id}`)} className="hover:text-foreground hover:underline">{label(id)}</button>
    : <span>—</span>;

  const list = (items, resolved) => (
    <div className="card divide-y divide-border overflow-hidden">
      {items.map(t => {
        const age = !resolved && index.has(t.openedIn) ? chapters.length - 1 - index.get(t.openedIn) : null;
        return (
          <div key={t.id} className="group px-4 py-2.5 flex items-center gap-3">
            <span className={`size-2 shrink-0 rounded-full ${resolved ? 'bg-green-500' : 'bg-amber-500'}`} />
            <button type="button" onClick={() => rename(t)} className="flex-1 min-w-0 text-left text-sm text-foreground truncate" title="Rename">{t.name}</button>
            <span className="text-xs text-muted-foreground tabular-nums flex items-center gap-1 shrink-0">
              {chapterLink(t.openedIn)}
              {resolved ? <>→ {chapterLink(t.resolvedIn)}</> : age > 0 && <span>· {age} ch ago</span>}
            </span>
            {resolved
              ? <button type="button" onClick={() => updateEntity('threads', t.id, { status: 'open', resolvedIn: '' })} className="btn btn-ghost btn-icon btn-sm" title="Reopen"><RotateCcw /></button>
              : <button type="button" onClick={() => updateEntity('threads', t.id, { status: 'resolved', resolvedIn: chapters[chapters.length - 1]?.id || '' })} className="btn btn-ghost btn-icon btn-sm" title="Mark paid off (in the last chapter)"><Check /></button>}
            <button type="button" onClick={() => remove(t)} className="btn btn-ghost btn-icon btn-sm sm:opacity-0 sm:group-hover:opacity-100 hover:text-destructive" aria-label="Delete thread"><Trash2 /></button>
          </div>
        );
      })}
    </div>
  );

  return (
    <div className="p-4 sm:p-6 space-y-6">
      <form onSubmit={add} className="flex flex-wrap gap-2">
        <input value={draft} onChange={e => setDraft(e.target.value)} placeholder="New plot thread, promise or mystery…" className="input h-9 flex-1 min-w-[12rem]" />
        <select value={openedIn} onChange={e => setOpenedIn(e.target.value)} className="input h-9 w-auto" aria-label="Opened in">
          <option value="">Opened in the last chapter</option>
          {chapters.map((c, i) => <option key={c.id} value={c.id}>{chapterLabel(c, i)} · {c.name}</option>)}
        </select>
        <button type="submit" className="btn btn-primary h-9"><Plus /> Add</button>
      </form>

      <section className="space-y-2">
        <div className="flex items-baseline gap-2"><h3 className="section-title">Still open</h3><span className="text-xs text-muted-foreground tabular-nums">{open.length}</span></div>
        {open.length ? list(open, false) : <p className="text-sm text-muted-foreground">No open threads.</p>}
      </section>
      <section className="space-y-2">
        <div className="flex items-baseline gap-2"><h3 className="section-title">Paid off</h3><span className="text-xs text-muted-foreground tabular-nums">{done.length}</span></div>
        {done.length ? list(done, true) : <p className="text-sm text-muted-foreground">None yet.</p>}
      </section>
      <p className="text-xs text-muted-foreground leading-relaxed">
        In Pages, a comment that starts with <span className="font-mono text-foreground">thread:</span> opens a thread in that chapter, and <span className="font-mono text-foreground">payoff:</span> followed by its name marks it paid off. Threads can also be opened and closed from a chapter's Tracker panel.
      </p>
    </div>
  );
}
