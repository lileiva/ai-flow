// Audit of a recorded engram agent mock (mock-calls.jsonl): searches that do not list keys the mock itself saved,
// and saves of an already stored topic_key answered with a new ID. Both make engram-dependent graders unreliable.

const DEFAULT_SEARCH_LIMIT = 10;

const savedId = (output) => {
  const m = /\bid=(\d+)/.exec(String(output ?? ''));
  return m ? Number(m[1]) : null;
};

const listedIds = (output) => new Set([...String(output ?? '').matchAll(/^\[\d+\]\s+#(\d+)/gm)].map((m) => Number(m[1])));

/** IDs a search for `query` has to list: the exact topic_key, or every key under a `/`-ending prefix within the limit. */
function expectedIds(keys, query, limit) {
  if (keys.has(query)) return [keys.get(query)];
  const prefix = query.endsWith('/') ? query : `${query}/`;
  const under = [...keys].filter(([key]) => key.startsWith(prefix)).map(([, id]) => id);
  return under.length <= limit ? under : [];
}

/**
 * { misses: [{seq, query, project, missing_ids}], upsert_breaks: [{seq, topic_key, first_id, new_id}] } over the calls
 * to `server`, in log order.
 */
export function mockSearchMisses(mockCalls, { server = 'plugin_engram_engram' } = {}) {
  const latestIds = new Map();
  const firstIds = new Map();
  const keysOf = (project) => latestIds.get(project) ?? latestIds.set(project, new Map()).get(project);
  const misses = [];
  const upsert_breaks = [];
  for (const c of mockCalls) {
    if (c.server !== server) continue;
    const project = c.input?.project ?? '';
    if (c.tool === 'mem_save' && c.input?.topic_key) {
      const id = savedId(c.output);
      if (id === null) continue;
      const topic_key = c.input.topic_key;
      const projectKey = `${project}\n${topic_key}`;
      if (!firstIds.has(projectKey)) firstIds.set(projectKey, id);
      else if (firstIds.get(projectKey) !== id) upsert_breaks.push({ seq: c.seq, topic_key, first_id: firstIds.get(projectKey), new_id: id });
      keysOf(project).set(topic_key, id);
    } else if (c.tool === 'mem_search' && c.input?.query) {
      const listed = listedIds(c.output);
      const missing_ids = expectedIds(keysOf(project), c.input.query, c.input.limit ?? DEFAULT_SEARCH_LIMIT)
        .filter((id) => !listed.has(id))
        .sort((a, b) => a - b);
      if (missing_ids.length) misses.push({ seq: c.seq, query: c.input.query, project, missing_ids });
    }
  }
  return { misses, upsert_breaks };
}

/** The run-metrics form of an audit: counts first, details after. */
export const auditOf = ({ misses, upsert_breaks }) => ({ search_misses: misses.length, upsert_breaks: upsert_breaks.length, misses, upsert_breaks_detail: upsert_breaks });
