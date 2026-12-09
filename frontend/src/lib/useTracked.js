import { useMemo } from 'react';
import { useWorldStore } from '../store/useWorldStore';
import { buildMatcher, trackedEntities, chapterSort } from './mentions';

/** The world's tracked entries, a name matcher for them, and a key lookup. */
export function useTracked() {
  const characters = useWorldStore(s => s.characters);
  const locations = useWorldStore(s => s.locations);
  const things = useWorldStore(s => s.things);
  const factions = useWorldStore(s => s.factions);
  const creatures = useWorldStore(s => s.creatures);
  const races = useWorldStore(s => s.races);
  const lore = useWorldStore(s => s.lore);
  const customEntities = useWorldStore(s => s.customEntities);
  return useMemo(() => {
    const entities = trackedEntities({ characters, locations, things, factions, creatures, races, lore, customEntities });
    return {
      entities,
      matcher: buildMatcher(entities),
      byKey: new Map(entities.map(e => [`${e.type}:${e.entity.id}`, e])),
    };
  }, [characters, locations, things, factions, creatures, races, lore, customEntities]);
}

/** Where "ignore this name" is remembered: the book, or the story itself. */
export function useIgnoredNames(book, story) {
  const updateBook = useWorldStore(s => s.updateBook);
  const updateEntity = useWorldStore(s => s.updateEntity);
  const owner = book || story;
  const list = useMemo(() => (Array.isArray(owner?.ignoredNames) ? owner.ignoredNames : []), [owner]);
  const ignore = async (name) => {
    const next = [...new Set([...list, name])];
    if (book) await updateBook(book.id, { ignoredNames: next });
    else if (story) await updateEntity('stories', story.id, { ignoredNames: next });
  };
  return [list, ignore];
}

export function useBookChapters(book, story) {
  const stories = useWorldStore(s => s.stories);
  return useMemo(() => (book ? stories.filter(s => s.bookId === book.id).sort(chapterSort) : [story]), [stories, book, story]);
}

export function useBookThreads(book, story) {
  const threads = useWorldStore(s => s.threads);
  return useMemo(() => threads.filter(t => (book ? t.bookId === book.id : !t.bookId && (t.openedIn === story?.id || t.resolvedIn === story?.id))), [threads, book, story]);
}

/** Chapter label: "Ch 3 · The Fall". */
export function chapterLabel(ch, index) {
  const n = ch?.chapterNumber ?? (index != null ? index + 1 : null);
  return n != null ? `Ch ${n}` : (ch?.name || 'Chapter');
}

