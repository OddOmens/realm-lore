import { useEffect, useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import TextareaAutosize from 'react-textarea-autosize';
import { X, Users, GitBranch, CalendarDays, StickyNote, ChevronDown, ChevronRight, Check, RotateCcw, Plus } from 'lucide-react';
import { useWorldStore } from '../store/useWorldStore';
import { findNewNames, TYPE_LABEL, TRACKED_TYPES } from '../lib/mentions';
import { useTracked, useIgnoredNames, useBookChapters, useBookThreads, chapterLabel } from '../lib/useTracked';
import { NewNameRow, QuickCard } from './TrackerBits';

const TABS = [
  { id: 'cast',    label: 'Cast',    icon: Users },
  { id: 'threads', label: 'Threads', icon: GitBranch },
  { id: 'details', label: 'Details', icon: CalendarDays },
  { id: 'notes',   label: 'Notes',   icon: StickyNote },
];

export default function ChapterPanel({ story, book, content, notes, onNotesChange, tab, onTab, onClose }) {
  return (
    <aside className="max-md:absolute max-md:inset-0 max-md:z-30 md:w-80 shrink-0 border-l border-sidebar-border bg-sidebar flex flex-col overflow-hidden">
      <div className="flex h-11 items-center gap-1 pl-2 pr-2 border-b border-sidebar-border shrink-0">
        <div className="tabs flex-1" role="tablist">
          {TABS.map(t => (
            <button key={t.id} role="tab" aria-selected={tab === t.id} onClick={() => onTab(t.id)} className="tab flex items-center gap-1" title={t.label}>
              <t.icon size={12} /> <span className="max-[380px]:hidden">{t.label}</span>
            </button>
          ))}
        </div>
        <button onClick={onClose} aria-label="Close panel" className="btn btn-ghost btn-icon btn-sm"><X /></button>
      </div>
      <div className="flex-1 overflow-y-auto">
        {tab === 'cast' && <CastTab story={story} book={book} content={content} />}
        {tab === 'threads' && <ThreadsTab story={story} book={book} />}
        {tab === 'details' && <DetailsTab key={story.id} story={story} />}
        {tab === 'notes' && (
          <div className="flex flex-col h-full">
            <TextareaAutosize
              value={notes}
              onChange={e => onNotesChange(e.target.value)}
              placeholder="Jot down ideas, reminders, outline points for this chapter…"
              className="flex-1 bg-transparent text-sm text-foreground resize-none focus:outline-none px-4 py-3 leading-relaxed placeholder:text-muted-foreground/60"
            />
            <p className="px-4 py-2 border-t border-sidebar-border text-xs text-muted-foreground">Notes are private — not exported with story text.</p>
          </div>
        )}
      </div>
    </aside>
  );
}

function Section({ title, count, children, hint }) {
  return (
    <section className="border-b border-sidebar-border last:border-b-0">
      <div className="flex items-baseline justify-between px-3 pt-3 pb-1">
        <h3 className="section-label">{title}</h3>
        {count != null && <span className="text-xs tabular-nums text-muted-foreground">{count}</span>}
      </div>
      {hint && <p className="px-3 pb-1 text-xs text-muted-foreground">{hint}</p>}
      <div className="pb-2">{children}</div>
    </section>
  );
}

// ── Cast ────────────────────────────────────────────────────────────────────

function CastTab({ story, book, content }) {
  const ensureStoryContent = useWorldStore(s => s.ensureStoryContent);
  useEffect(() => { ensureStoryContent(); }, [ensureStoryContent]);
  const { matcher, byKey } = useTracked();
  const [ignored, ignore] = useIgnoredNames(book, story);

  const chapters = useBookChapters(book, story);
  const here = chapters.findIndex(c => c.id === story.id);
  const earlier = useMemo(() => chapters.slice(0, Math.max(0, here)).map(c => ({ c, hits: matcher.count(c.content || '') })), [chapters, here, matcher]);
  const earlierLoaded = chapters.slice(0, Math.max(0, here)).every(c => c.content !== undefined);

  const hits = useMemo(() => matcher.count(content), [matcher, content]);
  const groups = useMemo(() => {
    const g = new Map();
    for (const [key, h] of hits) {
      const e = byKey.get(key);
      if (!e) continue;
      if (!g.has(e.type)) g.set(e.type, []);
      let prev = null;
      for (let i = earlier.length - 1; i >= 0; i--) if (earlier[i].hits.has(key)) { prev = i; break; }
      g.get(e.type).push({ key, ...e, count: h.count, first: h.first, prev });
    }
    for (const list of g.values()) list.sort((a, b) => b.count - a.count || a.first - b.first);
    return TRACKED_TYPES.filter(t => g.has(t)).map(t => [t, g.get(t)]);
  }, [hits, byKey, earlier]);

  const newNames = useMemo(() => findNewNames(content, matcher, ignored).slice(0, 15), [content, matcher, ignored]);
  const [open, setOpen] = useState(null);

  return (
    <div>
      {groups.length === 0 && (
        <p className="px-4 py-6 text-sm text-muted-foreground text-center">No characters, places or other entries from this world are named in this chapter yet.</p>
      )}
      {groups.map(([type, list]) => (
        <Section key={type} title={TYPE_LABEL[type]} count={list.length}>
          {list.map(row => (
            <div key={row.key} className="px-3 py-1.5">
              <button type="button" onClick={() => setOpen(o => o === row.key ? null : row.key)} className="w-full flex items-center gap-1.5 text-left">
                {open === row.key ? <ChevronDown size={13} className="shrink-0 text-muted-foreground" /> : <ChevronRight size={13} className="shrink-0 text-muted-foreground" />}
                <span className="flex-1 min-w-0 truncate text-[0.8125rem] font-medium text-foreground">{row.entity.name}</span>
                {book && earlierLoaded && here > 0 && (
                  row.prev == null
                    ? <span className="badge !text-[0.6875rem] !text-brand">First time</span>
                    : here - 1 - row.prev >= 3 && <span className="text-[0.6875rem] text-amber-500" title="Chapters since they last appeared">back after {here - 1 - row.prev}</span>
                )}
                <span className="text-xs tabular-nums text-muted-foreground w-7 text-right">{row.count}×</span>
              </button>
              {open === row.key && (
                <>
                  {book && row.prev != null && (
                    <p className="mt-1 pl-5 text-xs text-muted-foreground">Last seen in {chapterLabel(earlier[row.prev].c, row.prev)} · {earlier[row.prev].c.name}</p>
                  )}
                  <div className="pl-5"><QuickCard entity={row.entity} type={row.type} /></div>
                </>
              )}
            </div>
          ))}
        </Section>
      ))}
      <Section
        title="Not in your world yet"
        count={newNames.length || null}
        hint={newNames.length ? 'Names used more than once in this chapter. Tap to add one, or × to ignore it.' : null}
      >
        {newNames.length === 0
          ? <p className="px-3 py-2 text-xs text-muted-foreground">No new names spotted.</p>
          : newNames.map(n => <NewNameRow key={n.name} name={n.name} count={n.count} onIgnore={ignore} />)}
      </Section>
    </div>
  );
}

// ── Threads ─────────────────────────────────────────────────────────────────

function ThreadsTab({ story, book }) {
  const navigate = useNavigate();
  const addEntity = useWorldStore(s => s.addEntity);
  const updateEntity = useWorldStore(s => s.updateEntity);
  const chapters = useBookChapters(book, story);
  const threads = useBookThreads(book, story);
  const [draft, setDraft] = useState('');

  const index = useMemo(() => new Map(chapters.map((c, i) => [c.id, i])), [chapters]);
  const here = index.get(story.id) ?? 0;
  const openedHere = threads.filter(t => t.openedIn === story.id);
  const paidHere = threads.filter(t => t.status === 'resolved' && t.resolvedIn === story.id);
  const stillOpen = threads.filter(t => t.status !== 'resolved' && t.openedIn !== story.id && (index.get(t.openedIn) ?? -1) <= here);

  const add = async (e) => {
    e.preventDefault();
    const name = draft.trim();
    if (!name) return;
    await addEntity('threads', { name, bookId: book?.id || '', status: 'open', openedIn: story.id, source: 'app' });
    setDraft('');
  };
  const resolve = (t) => updateEntity('threads', t.id, { status: 'resolved', resolvedIn: story.id });
  const reopen = (t) => updateEntity('threads', t.id, { status: 'open', resolvedIn: '' });

  const where = (id) => {
    const i = index.get(id);
    return i == null ? null : chapterLabel(chapters[i], i);
  };

  const row = (t, action) => (
    <div key={t.id} className="flex items-center gap-2 px-3 py-1.5">
      <span className={`size-1.5 shrink-0 rounded-full ${t.status === 'resolved' ? 'bg-green-500' : 'bg-amber-500'}`} />
      <div className="flex-1 min-w-0">
        <p className="text-[0.8125rem] text-foreground truncate">{t.name}</p>
        {t.openedIn !== story.id && where(t.openedIn) && (
          <button type="button" onClick={() => navigate(`/stories/${t.openedIn}`)} className="text-xs text-muted-foreground hover:text-foreground">
            opened in {where(t.openedIn)}
          </button>
        )}
      </div>
      {action}
    </div>
  );

  return (
    <div>
      <form onSubmit={add} className="flex gap-1.5 p-3 border-b border-sidebar-border">
        <input value={draft} onChange={e => setDraft(e.target.value)} placeholder="New thread opened here…" className="input h-8 flex-1 text-sm" />
        <button type="submit" className="btn btn-outline btn-icon h-8 w-8" aria-label="Add thread"><Plus /></button>
      </form>
      <Section title="Still open" count={stillOpen.length}>
        {stillOpen.length === 0 ? <p className="px-3 py-1 text-xs text-muted-foreground">Nothing left hanging from earlier chapters.</p>
          : stillOpen.map(t => row(t, <button type="button" onClick={() => resolve(t)} className="btn btn-ghost btn-sm" title="Paid off in this chapter"><Check /> Paid off</button>))}
      </Section>
      <Section title="Opened here" count={openedHere.length}>
        {openedHere.length === 0 ? <p className="px-3 py-1 text-xs text-muted-foreground">None.</p>
          : openedHere.map(t => row(t, t.status === 'resolved'
            ? <span className="text-xs text-green-500">paid off {t.resolvedIn === story.id ? 'here' : where(t.resolvedIn) ? `in ${where(t.resolvedIn)}` : ''}</span>
            : <button type="button" onClick={() => resolve(t)} className="btn btn-ghost btn-sm"><Check /> Paid off</button>))}
      </Section>
      <Section title="Paid off here" count={paidHere.length}>
        {paidHere.length === 0 ? <p className="px-3 py-1 text-xs text-muted-foreground">None.</p>
          : paidHere.map(t => row(t, <button type="button" onClick={() => reopen(t)} className="btn btn-ghost btn-icon btn-sm" title="Reopen"><RotateCcw /></button>))}
      </Section>
      <p className="px-3 py-3 text-xs text-muted-foreground leading-relaxed">
        From Pages: add a comment starting with <span className="font-mono text-foreground">thread:</span> to open one, or <span className="font-mono text-foreground">payoff:</span> with its name to close it. They show up on the next sync.
      </p>
    </div>
  );
}

// ── Details ─────────────────────────────────────────────────────────────────

function DetailsTab({ story }) {
  const characters = useWorldStore(s => s.characters);
  const locations = useWorldStore(s => s.locations);
  const lore = useWorldStore(s => s.lore);
  const stories = useWorldStore(s => s.stories);
  const updateEntity = useWorldStore(s => s.updateEntity);
  const [year, setYear] = useState(story.storyYear ?? '');
  const [era, setEra] = useState(story.storyEra || '');
  const [date, setDate] = useState(story.storyDate || '');

  const eras = useMemo(() => [...new Set([
    ...lore.filter(e => e._isTimelineEvent && e.era).map(e => e.era),
    ...stories.map(s => s.storyEra).filter(Boolean),
  ])].sort(), [lore, stories]);
  const byName = (a, b) => (a.name || '').localeCompare(b.name || '');

  const save = (patch) => updateEntity('stories', story.id, patch);

  return (
    <div className="p-4 space-y-4">
      <label className="block">
        <span className="section-label">Point of view</span>
        <select value={story.povId || ''} onChange={e => save({ povId: e.target.value })} className="input h-9 mt-1.5 w-full">
          <option value="">—</option>
          {[...characters].sort(byName).map(c => <option key={c.id} value={c.id}>{c.name}</option>)}
        </select>
      </label>
      <label className="block">
        <span className="section-label">Main place</span>
        <select value={story.placeId || ''} onChange={e => save({ placeId: e.target.value })} className="input h-9 mt-1.5 w-full">
          <option value="">—</option>
          {[...locations].sort(byName).map(l => <option key={l.id} value={l.id}>{l.name}</option>)}
        </select>
      </label>
      <div>
        <span className="section-label">When it happens</span>
        <div className="mt-1.5 grid grid-cols-[6rem_1fr] gap-2">
          <input type="number" inputMode="numeric" value={year} placeholder="Year"
            onChange={e => setYear(e.target.value)}
            onBlur={() => save({ storyYear: year === '' ? null : Number(year) })}
            className="input h-9" aria-label="Year" />
          <input list="chapter-eras" value={era} placeholder="Era (optional)"
            onChange={e => setEra(e.target.value)} onBlur={() => save({ storyEra: era.trim() })}
            className="input h-9" aria-label="Era" />
          <datalist id="chapter-eras">{eras.map(e => <option key={e} value={e} />)}</datalist>
        </div>
        <input value={date} placeholder="Date, e.g. 3rd of Frostmoon"
          onChange={e => setDate(e.target.value)} onBlur={() => save({ storyDate: date.trim() })}
          className="input h-9 mt-2 w-full" aria-label="Date" />
        <p className="mt-2 text-xs text-muted-foreground">Chapters with a year or date show on the Timeline, in order with your world's events.</p>
      </div>
    </div>
  );
}
