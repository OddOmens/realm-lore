// Finds the world's characters, places and other entries in plain chapter
// text (text synced from Apple Pages has no [[links]]), and spots capitalised
// names that aren't in the world yet.

export const TRACKED_TYPES = ['characters', 'locations', 'things', 'factions', 'creatures', 'races', 'lore', 'customEntities'];

export const TYPE_LABEL = {
  characters: 'Characters', locations: 'Places', things: 'Things', factions: 'Factions',
  creatures: 'Creatures', races: 'Races', lore: 'Lore', customEntities: 'Other',
};

const escapeRe = (s) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');

// Words that start sentences or are titles, never names on their own.
const STOP = new Set(`i a an the he she it we you they me him her us them my his its our your their mine yours
this that these those there here then now so and but or nor for yet if as at by in on of to up off out over into onto from with without
what when where why how who whom whose which while once after before since until though although because unless whether
yes no not oh ah ahh hey well okay ok please thanks thank sorry good great fine right sure maybe perhaps still just even only also
suddenly finally slowly quickly soon later today tonight tomorrow yesterday never always sometimes every each some any all most many much few
both either neither nothing everything something someone everyone anyone nobody somebody everybody let lets don't can't won't
i'm i'll i've i'd it's that's what's he's she's they're we're you're there's here's let's
mr mrs ms dr st sir lady lord king queen prince princess captain master father mother brother sister uncle aunt doctor
chapter prologue epilogue part book interlude god gods
monday tuesday wednesday thursday friday saturday sunday january february march april may june july august september october november december`.split(/\s+/));

const TITLES = new Set('sir lady lord king queen prince princess captain master father mother brother sister uncle aunt doctor dr mr mrs ms lieutenant general commander elder high'.split(' '));

/** The names an entry can be found by: its name, its aliases and (for
 *  characters) a first name that no other entry shares. */
export function entityTerms(entities) {
  const out = [];
  const firstNameUse = new Map();
  for (const { entity, type } of entities) {
    if (type !== 'characters') continue;
    const first = (entity.name || '').trim().split(/\s+/)[0];
    if (first && first.length >= 3 && (entity.name || '').trim().includes(' ')) {
      firstNameUse.set(first, (firstNameUse.get(first) || 0) + 1);
    }
  }
  for (const { entity, type } of entities) {
    const key = `${type}:${entity.id}`;
    const terms = new Set();
    const name = (entity.name || '').trim();
    if (name) terms.add(name);
    const aliasText = [entity.alias, entity.aliases, entity.nickname].filter(v => typeof v === 'string').join(',');
    for (const a of aliasText.split(/[,;/]|\s+or\s+/)) {
      const t = a.trim().replace(/^["'“”‘’]+|["'“”‘’]+$/g, '').trim();
      if (t.length >= 2) terms.add(t);
    }
    // "The Sunken Dungeon" is written "the Sunken Dungeon" in prose: match it
    // without the article.
    for (const t of [...terms]) {
      const m = t.match(/^(?:the|a|an)\s+(.{3,})$/i);
      if (m && /^\p{Lu}/u.test(m[1])) terms.add(m[1]);
    }
    if (type === 'characters' && name.includes(' ')) {
      const first = name.split(/\s+/)[0];
      if (first.length >= 3 && firstNameUse.get(first) === 1 && !STOP.has(first.toLowerCase())) terms.add(first);
    }
    for (const t of terms) {
      if (STOP.has(t.toLowerCase())) continue;
      out.push({ term: t, key });
    }
  }
  return out;
}

/** Builds a matcher for a list of { entity, type }. */
export function buildMatcher(entities) {
  const terms = entityTerms(entities);
  const byTerm = new Map();
  for (const { term, key } of terms) {
    const k = term.toLowerCase();
    if (!byTerm.has(k)) byTerm.set(k, new Set());
    byTerm.get(k).add(key);
  }
  const sorted = [...new Set(terms.map(t => t.term))].sort((a, b) => b.length - a.length);
  if (!sorted.length) return { count: () => new Map(), known: new Set(), knownWords: new Set() };
  // Names with a capital letter match only as written; lower-case ones ("the
  // old mill") match any case.
  const re = new RegExp(`(?<![\\p{L}\\p{N}_])(?:${sorted.map(escapeRe).join('|')})(?![\\p{L}\\p{N}_])`, 'gu');
  const caseSensitive = new Set(sorted.filter(t => /\p{Lu}/u.test(t)));
  const lowerTerms = sorted.filter(t => !caseSensitive.has(t));
  const lowerOnly = lowerTerms.length
    ? new RegExp(`(?<![\\p{L}\\p{N}_])(?:${lowerTerms.map(escapeRe).join('|')})(?![\\p{L}\\p{N}_])`, 'giu')
    : null;

  const known = new Set(byTerm.keys());
  const knownWords = new Set();
  for (const k of known) for (const w of k.split(/\s+/)) if (w.length >= 3 && !STOP.has(w)) knownWords.add(w);

  /** Map of entity key → { count, first } for the text. */
  function count(text) {
    const hits = new Map();
    if (!text) return hits;
    const add = (m) => {
      for (const key of byTerm.get(m[0].toLowerCase()) || []) {
        const h = hits.get(key);
        if (h) h.count++;
        else hits.set(key, { count: 1, first: m.index });
      }
    };
    for (const m of text.matchAll(re)) if (caseSensitive.has(m[0])) add(m);
    if (lowerOnly) for (const m of text.matchAll(lowerOnly)) add(m);
    return hits;
  }
  return { count, known, knownWords };
}

const CANDIDATE = /\p{Lu}[\p{L}'’-]*(?:\s+(?:(?:of|the|de|du|van|von|al|el)\s+)?\p{Lu}[\p{L}'’-]*){0,3}/gu;

function atSentenceStart(text, index) {
  let i = index - 1;
  while (i >= 0 && /[\s"“”'‘’([—–-]/.test(text[i])) {
    if (text[i] === '\n') return true;
    i--;
  }
  return i < 0 || /[.!?…:]/.test(text[i]);
}

/** Capitalised names in the text that aren't in the world (or ignored). */
export function findNewNames(text, matcher, ignored = []) {
  if (!text) return [];
  const ignore = new Set(ignored.map(s => s.toLowerCase()));
  const found = new Map();
  for (const m of text.matchAll(CANDIDATE)) {
    let words = m[0].split(/\s+/);
    let start = atSentenceStart(text, m.index);
    // Drop leading little words ("Then Belkin" → "Belkin").
    while (words.length && STOP.has(words[0].toLowerCase()) && !TITLES.has(words[0].toLowerCase())) {
      words = words.slice(1);
      start = false;
    }
    // Trailing connector left over ("Lord of") is not part of a name.
    while (words.length && /^(of|the|de|du|van|von|al|el)$/i.test(words[words.length - 1])) words = words.slice(0, -1);
    if (!words.length) continue;
    words[words.length - 1] = words[words.length - 1].replace(/['’]s$/, '').replace(/['’-]+$/, '');
    const name = words.join(' ');
    const lower = name.toLowerCase();
    if (name.length < 3 || (words.length === 1 && STOP.has(lower))) continue;
    if (name === name.toUpperCase()) continue; // "CHAPTER ONE"
    const core = words.filter(w => !TITLES.has(w.toLowerCase()));
    if (!core.length) continue;
    const coreLower = core.join(' ').toLowerCase();
    if (matcher.known.has(lower) || matcher.known.has(coreLower) || ignore.has(lower) || ignore.has(coreLower)) continue;
    if (core.every(w => matcher.knownWords.has(w.toLowerCase()))) continue;
    const f = found.get(name) || { name, count: 0, midSentence: 0 };
    f.count++;
    if (!start) f.midSentence++;
    found.set(name, f);
  }
  return [...found.values()]
    .filter(f => f.count >= 2 && (f.midSentence > 0 || f.name.includes(' ')))
    .sort((a, b) => b.count - a.count || a.name.localeCompare(b.name));
}

/** Every tracked entry in the store as { entity, type }. */
export function trackedEntities(state) {
  const out = [];
  for (const type of TRACKED_TYPES) {
    for (const entity of state[type] || []) {
      if (type === 'lore' && entity._isTimelineEvent) continue;
      if (!entity?.name) continue;
      out.push({ entity, type });
    }
  }
  return out;
}

export function entityPath(type, entity) {
  if (type === 'customEntities') return `/custom/${entity.entityType}/${entity.id}`;
  return `/${type}/${entity.id}`;
}

// Short facts shown on a quick card, in this order when present.
const FACT_FIELDS = ['role', 'type', 'status', 'age', 'gender', 'race', 'species', 'region', 'climate', 'population',
  'rarity', 'owner', 'leader', 'headquarters', 'habitat', 'danger', 'alignment', 'occupation'];
const TEXT_FIELDS = ['appearance', 'description', 'personality', 'motivation', 'atmosphere', 'background', 'history', 'abilities', 'notes'];

export function quickFacts(entity) {
  const facts = [];
  for (const f of FACT_FIELDS) {
    const v = entity[f];
    if (typeof v === 'string' && v.trim() && v.length <= 60) facts.push([f, v.trim()]);
    else if (typeof v === 'number') facts.push([f, String(v)]);
    if (facts.length >= 6) break;
  }
  const texts = [];
  for (const f of TEXT_FIELDS) {
    const v = entity[f];
    if (typeof v === 'string' && v.trim()) texts.push([f, v.replace(/\[\[(.*?)\]\]/g, '$1').trim()]);
    if (texts.length >= 2) break;
  }
  return { facts, texts };
}

export const chapterSort = (a, b) => {
  if (a.chapterNumber != null && b.chapterNumber != null) return a.chapterNumber - b.chapterNumber;
  if (a.chapterNumber != null) return -1;
  if (b.chapterNumber != null) return 1;
  return (a.createdAt || 0) - (b.createdAt || 0);
};
