import { useCallback, useEffect, useRef, useState } from "react";
import { api, message, type Card, type Owned, type Status } from "./api";
import { Cards } from "./Cards";
import { Collection } from "./Collection";
import { Decks } from "./Decks";
import { noFilters } from "./filters";
import { Rules } from "./Rules";

const TABS = [
  ["cards", "Cards"],
  ["decks", "Decks"],
  ["collection", "Collection"],
  ["rules", "Rules"],
] as const;
type Tab = (typeof TABS)[number][0];

const tabFromHash = (): Tab => TABS.find(([id]) => id === location.hash.slice(1))?.[0] ?? "cards";

export function App() {
  const [tab, setTab] = useState(tabFromHash);
  // A tab is built when it is first opened and then kept, so that a search or
  // a half-finished quiz is still there on coming back to it.
  const [opened, setOpened] = useState<Set<Tab>>(() => new Set([tabFromHash()]));
  const [cards, setCards] = useState<Card[] | null>(null);
  const [owned, setOwned] = useState<Owned>({});
  const [query, setQuery] = useState("");
  const [filters, setFilters] = useState(noFilters);
  const [status, setStatus] = useState<Status | null>(null);
  const [error, setError] = useState("");
  // Taps not answered yet. While there are any, a count from the server may
  // be from before the latest of them, so it isn't believed.
  const inFlight = useRef(0);
  const edits = useRef(0);

  useEffect(() => {
    const onHash = () => {
      const next = tabFromHash();
      setTab(next);
      setOpened((s) => new Set(s).add(next));
      window.scrollTo(0, 0);
    };
    window.addEventListener("hashchange", onHash);
    return () => window.removeEventListener("hashchange", onHash);
  }, []);

  const refreshStatus = useCallback(() => {
    api.status().then(setStatus, () => {});
  }, []);

  const refreshOwned = useCallback(async () => {
    const before = edits.current;
    const fresh = await api.owned();
    if (inFlight.current === 0 && edits.current === before) setOwned(fresh);
  }, []);

  const load = useCallback(() => {
    setError("");
    Promise.all([api.cards().then(setCards), refreshOwned()]).catch((err) => setError(message(err)));
    refreshStatus();
  }, [refreshOwned, refreshStatus]);

  // A phone keeps the page for days, so coming back to it reads the
  // collection again rather than showing the one it was left with.
  useEffect(() => {
    load();
    const onShow = () => document.visibilityState === "visible" && load();
    document.addEventListener("visibilitychange", onShow);
    return () => document.removeEventListener("visibilitychange", onShow);
  }, [load]);

  const waiting = !!status && (status.pending > 0 || status.saving);
  useEffect(() => {
    if (!waiting) return;
    const t = setInterval(refreshStatus, 3000);
    return () => clearInterval(t);
  }, [waiting, refreshStatus]);

  const change = useCallback(
    async (id: string, by: { delta: number } | { remove: true }) => {
      setOwned((o) => ({ ...o, [id]: "remove" in by ? 0 : Math.max((o[id] ?? 0) + by.delta, 0) }));
      inFlight.current++;
      edits.current++;
      let failed = false;
      try {
        await api.changeCard(id, by);
        setError("");
      } catch (err) {
        failed = true;
        setError("Not saved: " + message(err));
      } finally {
        inFlight.current--;
      }
      if (failed) {
        // Undone by hand rather than by reading the count again, which would
        // most likely fail for the same reason.
        if ("delta" in by) setOwned((o) => ({ ...o, [id]: Math.max((o[id] ?? 0) - by.delta, 0) }));
        refreshOwned().catch(() => {});
      }
      refreshStatus();
    },
    [refreshOwned, refreshStatus],
  );

  const find = useCallback((name: string) => {
    setQuery(name);
    // Or a filter left on would hide the very card being looked for.
    setFilters(noFilters);
    location.hash = "cards";
  }, []);

  return (
    <>
      <header>
        <h1>rb</h1>
        <SyncStatus status={status} />
      </header>
      {error && (
        <p className="banner" role="alert">
          {error} <button onClick={load}>Reload</button>
        </p>
      )}
      <main>
        <section hidden={tab !== "cards"}>
          {opened.has("cards") && (
            <Cards
              cards={cards}
              owned={owned}
              query={query}
              setQuery={setQuery}
              filters={filters}
              setFilters={setFilters}
              change={change}
            />
          )}
        </section>
        <section hidden={tab !== "decks"}>
          {opened.has("decks") && <Decks active={tab === "decks"} find={find} onEdit={refreshStatus} />}
        </section>
        <section hidden={tab !== "collection"}>
          {opened.has("collection") && (
            <Collection active={tab === "collection"} cards={cards} owned={owned} change={change} />
          )}
        </section>
        <section hidden={tab !== "rules"}>{opened.has("rules") && <Rules />}</section>
      </main>
      <nav aria-label="Views">
        {TABS.map(([id, label]) => (
          <a key={id} href={"#" + id} aria-current={tab === id ? "page" : undefined}>
            {label}
          </a>
        ))}
      </nav>
    </>
  );
}

function SyncStatus({ status }: { status: Status | null }) {
  if (!status) return null;
  if (status.error)
    return (
      <span className="sync bad" title={status.error} role="status">
        {status.pending} unsaved, retrying: {status.error}
      </span>
    );
  if (status.saving && status.pending > 0) return <span className="sync" role="status">Saving to GitHub…</span>;
  if (status.pending > 0) return <span className="sync" role="status">{status.pending} to save</span>;
  if (status.unchanged) return <span className="sync" role="status">No changes to save</span>;
  return status.saved_at ? <span className="sync good" role="status">Saved to GitHub</span> : null;
}
