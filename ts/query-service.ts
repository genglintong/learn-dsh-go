import { Snapshot, Corpus, type Options } from './query-source.js';
import { fail, text, number, filters, matches, type Fields } from './query-projection.js';
import { Search } from './query-index.js';

function titleRecord(entry: Snapshot) {
  const ev = entry.events.findLast((e) => e.type === 'session/title');
  return { session: entry.head, ...(ev ? { title: { ...ev.data, eventSeq: ev.seq, updatedAt: ev.time } } : {}) };
}

export class SessionQuery {
  private live = new Map<string, Snapshot>();
  private search: Search;
  private pending = Promise.resolve();
  constructor(readonly config: Options) {
    if (
      !['never', 'startup', 'first-search'].includes(config.openAt) ||
      !['none', 'zstd'].includes(config.compression) ||
      config.maxLimit < config.defaultLimit ||
      [config.snippet, config.defaultLimit, config.maxLimit, config.window].some((n) => number(n) < 1)
    )
      fail('INVALID_CONFIG');
    this.search = new Search(config);
  }
  async close() {
    await this.pending;
    this.search.close();
  }
  query(method: string, args: Fields = {}) {
    const p = structuredClone(args);
    const next = this.pending.then(() => this.run(method, p));
    this.pending = next.then(
      () => {},
      () => {}
    );
    return next.then((result) => structuredClone(result));
  }
  private async run(method: string, p: Fields) {
    if (method === 'publishLive') {
      const e = Snapshot.live(p);
      this.live.set(e.id, e);
      return true;
    }
    const id = text(p.sessionId);
    if (method === 'releaseLive') {
      this.live.delete(id);
      return true;
    }
    if (method === 'readTitleSnapshots') {
      if (!Array.isArray(p.sessionIds) || p.sessionIds.some((id) => typeof id !== 'string')) fail('INVALID_FILTER');
      const ids = new Set<string>(p.sessionIds);
      if (!ids.size) return [];
      const corpus = await Corpus.observe(this.config, this.live, undefined, ids);
      return [...ids].map((sessionId) => {
        const entry = corpus.get(sessionId),
          code =
            corpus.failures.get(sessionId) ?? (!entry ? 'SESSION_NOT_FOUND' : entry.bad ? 'CORRUPT_SESSION' : '');
        if (code) return { sessionId, status: 'rejected', reason: { code: 'SESSION_QUERY_' + code } };
        return { sessionId, status: 'fulfilled', value: titleRecord(entry!) };
      });
    }

    const search = method === 'searchEvents' || method === 'searchSessions';
    const all = search || ['listSessions', 'filterSessions', 'traceSession'].includes(method);
    if (!all && !id) fail('SESSION_NOT_FOUND');
    if (search && this.config.openAt === 'never') fail('SEARCH_DISABLED');
    const corpus = await Corpus.observe(this.config, this.live, all ? undefined : id);
    if (search) return this.search.query(corpus, method === 'searchEvents', p);
    if (method === 'listSessions' || method === 'filterSessions')
      return corpus.ordered(method === 'listSessions' ? [] : filters(p.filters, 'sessions'));
    if (method === 'traceSession') return corpus.trace(id);
    const entry = corpus.get(id) ?? fail('SESSION_NOT_FOUND');
    const session = entry.head,
      inheritedEventCount = entry.inherited,
      events = entry.events;
    if (entry.bad) fail('CORRUPT_SESSION');
    if (method === 'readTitle' || method === 'readTitleSnapshot') {
      const record = titleRecord(entry);
      return method === 'readTitle' ? (record.title ?? null) : record;
    }
    const view = entry.project();
    switch (method) {
      case 'readSession':
        return { session, inheritedEventCount, events };
      case 'listEvents':
        return view.records;
      case 'readSurface':
        return {
          session,
          inheritedEventCount,
          capturedThroughSeq: events.at(-1)?.seq ?? null,
          events: view.nodes.map((x) => events[x]),
        };
      case 'filterEvents': {
        const set = filters(p.filters, 'text');
        return view.docs.filter((d) => matches(d, set));
      }
      case 'readEvent':
      case 'traceEvent': {
        const seq = number(p.seq),
          target = events[seq];
        const before = p.before === undefined ? 0 : number(p.before),
          after = p.after === undefined ? 0 : number(p.after);
        if (method === 'readEvent' && [before, after].some((n) => n < 0 || n > this.config.window))
          fail('INVALID_WINDOW');
        if (!target) fail('EVENT_NOT_FOUND');
        if (method === 'traceEvent') return view.trace(seq);
        const startSeq = Math.max(0, seq - before),
          endSeq = Math.min(events.length - 1, seq + after);
        return {
          session,
          inheritedEventCount,
          target,
          events: events.slice(startSeq, endSeq + 1),
          startSeq,
          endSeq,
        };
      }
      default:
        return fail('INVALID_FILTER');
    }
  }
}
