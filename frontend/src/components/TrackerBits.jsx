import { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { ExternalLink, Plus, X, ChevronDown, ChevronRight } from 'lucide-react';
import { useWorldStore } from '../store/useWorldStore';
import { quickFacts, entityPath } from '../lib/mentions';

const ADD_AS = [
  ['characters', 'Character'],
  ['locations', 'Place'],
  ['things', 'Thing'],
  ['factions', 'Faction'],
  ['creatures', 'Creature'],
];

/** A name that isn't in the world yet: add it as an entry, or ignore it. */
export function NewNameRow({ name, count, onIgnore }) {
  const addEntity = useWorldStore(s => s.addEntity);
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);

  const add = async (type) => {
    setBusy(true);
    try {
      await addEntity(type, { name, tags: [] });
      window.dispatchEvent(new CustomEvent('wb-save-flash', { detail: { label: `Added ${name}` } }));
    } finally {
      setBusy(false);
      setOpen(false);
    }
  };

  return (
    <div className="px-3 py-2">
      <div className="flex items-center gap-2">
        <button type="button" onClick={() => setOpen(o => !o)} className="flex-1 min-w-0 flex items-center gap-1.5 text-left text-[0.8125rem] font-medium text-foreground">
          {open ? <ChevronDown size={13} className="shrink-0 text-muted-foreground" /> : <ChevronRight size={13} className="shrink-0 text-muted-foreground" />}
          <span className="truncate">{name}</span>
        </button>
        <span className="text-xs tabular-nums text-muted-foreground">{count}×</span>
        <button type="button" onClick={() => onIgnore(name)} className="btn btn-ghost btn-icon btn-sm" title={`Ignore “${name}”`} aria-label={`Ignore ${name}`}>
          <X />
        </button>
      </div>
      {open && (
        <div className="mt-2 flex flex-wrap gap-1.5 pl-5">
          {ADD_AS.map(([type, label]) => (
            <button key={type} type="button" disabled={busy} onClick={() => add(type)} className="btn btn-outline btn-sm">
              <Plus /> {label}
            </button>
          ))}
        </div>
      )}
    </div>
  );
}

/** A quick look at an entry without leaving the page. */
export function QuickCard({ entity, type }) {
  const navigate = useNavigate();
  const { facts, texts } = quickFacts(entity);
  return (
    <div className="mt-2 rounded-md bg-background/60 ring-1 ring-border p-3 space-y-2">
      {entity.alias && <p className="text-xs italic text-muted-foreground">“{String(entity.alias).replace(/[,\s]+$/, '')}”</p>}
      {facts.length > 0 && (
        <dl className="grid grid-cols-[auto_1fr] gap-x-3 gap-y-0.5 text-xs">
          {facts.map(([k, v]) => (
            <div key={k} className="contents">
              <dt className="text-muted-foreground capitalize">{k}</dt>
              <dd className="text-foreground truncate">{v}</dd>
            </div>
          ))}
        </dl>
      )}
      {texts.map(([k, v]) => (
        <div key={k}>
          <p className="text-[0.6875rem] uppercase tracking-wide text-muted-foreground">{k}</p>
          <p className="text-xs text-foreground leading-relaxed line-clamp-4 whitespace-pre-line">{v}</p>
        </div>
      ))}
      {facts.length === 0 && texts.length === 0 && <p className="text-xs text-muted-foreground">No details yet.</p>}
      <button type="button" onClick={() => navigate(entityPath(type, entity))} className="btn btn-ghost btn-sm -ml-2">
        <ExternalLink /> Open
      </button>
    </div>
  );
}
