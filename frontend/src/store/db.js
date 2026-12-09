import { v4 as uuidv4 } from 'uuid';
import { api } from '../lib/api';

let activeWorld = localStorage.getItem('activeWorld') || 'DefaultWorld';

export function setActiveWorld(world) {
  activeWorld = world;
  localStorage.setItem('activeWorld', world);
}

export function getActiveWorld() {
  return activeWorld;
}

// ── Markdown helpers ──────────────────────────────────────────────────────────

function serializeToMd(data, content = '') {
  let frontmatter = '---\n';
  for (const [key, value] of Object.entries(data)) {
    frontmatter += `${key}: ${JSON.stringify(value)}\n`;
  }
  frontmatter += '---\n\n';
  return frontmatter + content;
}

function parseMd(fileContent) {
  const match = fileContent.match(/^---\n([\s\S]*?)\n---\n([\s\S]*)$/);
  if (!match) return { data: {}, content: fileContent };
  const data = {};
  for (const line of match[1].split('\n')) {
    if (!line.trim()) continue;
    const idx = line.indexOf(':');
    if (idx === -1) continue;
    const key = line.slice(0, idx).trim();
    let value = line.slice(idx + 1).trim();
    try { value = JSON.parse(value); } catch { /* keep raw */ }
    data[key] = value;
  }
  return { data, content: match[2].trim() };
}

function parseFrontmatterOnly(raw) {
  const data = {};
  for (const line of raw.split('\n')) {
    if (!line.trim()) continue;
    const idx = line.indexOf(':');
    if (idx === -1) continue;
    const key = line.slice(0, idx).trim();
    let value = line.slice(idx + 1).trim();
    try { value = JSON.parse(value); } catch { /* keep raw */ }
    data[key] = value;
  }
  return data;
}

// ── dbService ─────────────────────────────────────────────────────────────────

// Lists load only each file's front matter, so an item taken from a list has
// no `content`. Saving it as-is would write an empty body over the real one
// (reordering chapters used to wipe them), so read the body back first.
async function keepExistingBody(storeName, item) {
  if (item.content !== undefined || !item.id) return;
  const fileRes = await api.fsRead(`${activeWorld}/${storeName}/${item.id}.md`).catch(() => null);
  if (fileRes && !fileRes.isDir && typeof fileRes.content === 'string') {
    item.content = parseMd(fileRes.content).content;
  }
}

export const dbService = {
  async getWorlds() {
    const data = await api.listWorlds();
    return data.worlds || [];
  },

  async createWorld(name) {
    const data = await api.createWorld(name);
    return data.world;
  },

  async deleteWorld(name) {
    await api.deleteWorld(name);
    return true;
  },

  async getAll(storeName) {
    const dirPath = `${activeWorld}/${storeName}`;
    const files = await api.fsReadDirContent(dirPath, '.md');
    return files.map(fileRes => {
      const { data, content } = parseMd(fileRes.content);
      return { ...data, content, id: data.id || fileRes.fileName.replace('.md', '') };
    });
  },

  async getAllIndex(storeName) {
    const dirPath = `${activeWorld}/${storeName}`;
    const files = await api.fsReadDirIndex(dirPath, '.md');
    return files.map(fileRes => {
      const data = parseFrontmatterOnly(fileRes.frontmatter);
      return { ...data, id: data.id || fileRes.fileName.replace('.md', '') };
    });
  },

  async get(storeName, id) {
    const fileRes = await api.fsRead(`${activeWorld}/${storeName}/${id}.md`);
    if (!fileRes || fileRes.isDir) return null;
    const { data, content } = parseMd(fileRes.content);
    return { ...data, content, id };
  },

  async put(storeName, item) {
    await keepExistingBody(storeName, item);
    item.updatedAt = Date.now();
    if (!item.createdAt) item.createdAt = Date.now();
    if (!item.id) item.id = uuidv4();

    if (storeName === 'stories') {
      const contentText = item.content || '';
      item.wordCount = contentText.replace(/\f/g, ' ').trim().split(/\s+/).filter(Boolean).length;
      item.preview = contentText.replace(/\f/g, ' ').replace(/\s+/g, ' ').trim().slice(0, 220);
    }

    const content = item.content || '';
    const dataToSave = { ...item };
    delete dataToSave.content;
    const mdString = serializeToMd(dataToSave, content);
    await api.fsWrite(`${activeWorld}/${storeName}/${item.id}.md`, mdString);
    return item;
  },

  async putMany(storeName, items) {
    await Promise.all(items.map(item => keepExistingBody(storeName, item)));
    const serialized = items.map(item => {
      item.updatedAt = Date.now();
      if (!item.createdAt) item.createdAt = Date.now();
      if (!item.id) item.id = uuidv4();

      if (storeName === 'stories') {
        const contentText = item.content || '';
        item.wordCount = contentText.replace(/\f/g, ' ').trim().split(/\s+/).filter(Boolean).length;
        item.preview = contentText.replace(/\f/g, ' ').replace(/\s+/g, ' ').trim().slice(0, 220);
      }

      const content = item.content || '';
      const dataToSave = { ...item };
      delete dataToSave.content;
      return {
        filePath: `${activeWorld}/${storeName}/${item.id}.md`,
        content: serializeToMd(dataToSave, content),
      };
    });
    await api.fsWriteBatch(serialized);
    return items;
  },

  async delete(storeName, id) {
    await api.fsDelete(`${activeWorld}/${storeName}/${id}.md`);
    return true;
  },

  async listTrash(worldName) {
    const data = await api.trashList(worldName);
    return data.items || [];
  },

  async restoreFromTrash(trashPath) {
    return api.trashRestore(trashPath);
  },

  async purgeTrashItem(trashPath) {
    return api.trashPurge(trashPath);
  },
};
