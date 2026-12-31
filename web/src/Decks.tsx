import { useCallback, useEffect, useMemo, useState } from "react";
import { api, message, type Checked, type Deck, type Line } from "./api";
import { normalize } from "./card";

const plural = (n: number, word: string) => `${n} ${word}${n === 1 ? "" : "s"}`;
const covered = (l: Line) => !l.unknown && l.have >= l.need;
const short = (ls: Line[]) => ls.reduce((n, l) => n + Math.max(l.need - l.have, 0), 0);

const missing = (ls: Line[]) => ls.filter((l) => !covered(l));

const byText = (a: string, b: string) => a.localeCompare(b, undefined, { sensitivity: "base" });
const lead = (d: Deck) => d.legend || d.name;
const SORTS = {
  // Copies come first: a deck four short of one card is nearer to built than
  // one a card short of four.
  closest: (a: Deck, b: Deck) =>
    short(missing(a.cards)) - short(missing(b.cards)) || missing(a.cards).length - missing(b.cards).length || byText(a.name, b.name),
  newest: (a: Deck, b: Deck) => Date.parse(b.added_at) - Date.parse(a.added_at),
  legend: (a: Deck, b: Deck) => byText(lead(a), lead(b)),
};

// The filters are kept between visits, since the legend being looked at is
// usually the one looked at last time. Storage can refuse, so it is guarded.
const FILTERS_KEY = "rb.deckFilters";
const noFilters = { legend: "", set: "", sort: "closest" as keyof typeof SORTS, buildable: false };
function savedFilters(): typeof noFilters {
  try {
    const f = { ...noFilters, ...JSON.parse(localStorage.getItem(FILTERS_KEY) ?? "{}") };
    return f.sort in SORTS ? f : noFilters;
  } catch {
    return noFilters;
  }
}

function counted(values: string[]): [string, number][] {
  const n = new Map<string, number>();
  for (const v of values) if (v) n.set(v, (n.get(v) ?? 0) + 1);
  return [...n].sort(([a], [b]) => byText(a, b));
}

interface Props {
  active: boolean;
  find: (name: string) => void;
  onEdit: () => void;
}

export function Decks({ active, find, onEdit }: Props) {
  const [decks, setDecks] = useState<Deck[] | null>(null);
  const [error, setError] = useState("");
  const [adding, setAdding] = useState(false);
  const [query, setQuery] = useState("");
  const [filters, setFilters] = useState(savedFilters);
  const filter = (f: Partial<typeof noFilters>) => {
    const next = { ...filters, ...f };
    setFilters(next);
    try {
      localStorage.setItem(FILTERS_KEY, JSON.stringify(next));
    } catch {}
  };

  const load = useCallback(
    () => api.decks().then((ds) => (setDecks(ds), setError("")), (err) => setError(message(err))),
    [],
  );
  // How far each deck is from built moves with every card collected, so the
  // report is asked for afresh each time the tab is opened.
  useEffect(() => {
    if (active) load();
  }, [active, load]);

  const edited = () => {
    load();
    onEdit();
  };
  const legends = useMemo(() => counted((decks ?? []).map(lead)), [decks]);
  const formats = useMemo(() => counted((decks ?? []).map((d) => d.set)), [decks]);
  // A remembered legend or format no deck has any more would hide them all.
  const legend = legends.some(([l]) => l === filters.legend) ? filters.legend : "";
  const format = formats.some(([f]) => f === filters.set) ? filters.set : "";
  const terms = normalize(query).split(" ");
  const shown = (decks ?? [])
    .filter((d) => (!legend || lead(d) === legend) && (!format || d.set === format))
    .filter((d) => !filters.buildable || missing(d.cards).length === 0)
    .filter((d) => {
      // Matched name by name, so the words have to be one card's.
      const names = [d.legend, d.name, ...[...d.cards, ...d.sideboard].map((l) => l.name)].map(normalize);
      return names.some((n) => terms.every((t) => n.includes(t)));
    })
    .sort(SORTS[filters.sort]);
  const buildable = shown.filter((d) => missing(d.cards).length === 0).length;

  return (
    <>
      {adding ? (
        <AddDeck find={find} close={() => setAdding(false)} onAdded={edited} />
      ) : (
        <button className="wide primary" onClick={() => setAdding(true)}>
          Add or check a deck
        </button>
      )}
      {error && <p className="bad" role="alert">{error}</p>}
      <input type="search" value={query} onChange={(e) => setQuery(e.target.value)} placeholder="Legend, name or card" aria-label="Search decks" autoCapitalize="none" autoCorrect="off" />
      <div className="filters">
        <select value={legend} onChange={(e) => filter({ legend: e.target.value })} aria-label="Legend">
          <option value="">All legends</option>
          {legends.map(([l, n]) => <option key={l} value={l}>{l} ({n})</option>)}
        </select>
        <select value={format} onChange={(e) => filter({ set: e.target.value })} aria-label="Format">
          <option value="">All formats</option>
          {formats.map(([f, n]) => <option key={f} value={f}>{f} ({n})</option>)}
        </select>
        <select value={filters.sort} onChange={(e) => filter({ sort: e.target.value as keyof typeof SORTS })} aria-label="Sort">
          <option value="closest">Closest to built</option>
          <option value="newest">Newest first</option>
          <option value="legend">By legend</option>
        </select>
        <button className="chip" aria-pressed={filters.buildable} onClick={() => filter({ buildable: !filters.buildable })}>Buildable</button>
      </div>
      <p className="muted">
        {decks
          ? `${shown.length === decks.length ? plural(decks.length, "deck") : `${shown.length} of ${decks.length} decks`}, ${buildable} you can build. Runes and sideboards aren't counted.`
          : !error && "Loading decks…"}
      </p>
      {shown.map((d) => <DeckRow key={d.id} deck={d} find={find} onRemoved={edited} />)}
    </>
  );
}

function DeckRow({ deck, find, onRemoved }: { deck: Deck; find: Props["find"]; onRemoved: () => void }) {
  const [confirming, setConfirming] = useState(false);
  const [error, setError] = useState("");
  const remove = () =>
    api.removeDeck(deck.id).then(onRemoved, (err) => {
      setConfirming(false);
      setError(message(err));
    });
  const title = lead(deck);
  const lacking = missing(deck.cards);
  const size = deck.cards.reduce((n, l) => n + l.need, 0);

  return (
    <details className="deck">
      <summary>
        <div className="what">
          <strong>{title}</strong>
          <div className="muted">{[deck.name !== title && deck.name, deck.set, `${size} cards`].filter(Boolean).join(" · ")}</div>
        </div>
        {lacking.length === 0 ? (
          <span className="good">✓ Buildable</span>
        ) : (
          <span className="bad">{short(lacking)} short</span>
        )}
      </summary>
      <CardGroups deck={deck} find={find} />
      {error && <p className="bad" role="alert">{error}</p>}
      <div className="row end">
        {confirming ? (
          <>
            <span>Remove this deck?</span>
            <button onClick={() => setConfirming(false)}>Keep</button>
            <button className="danger" onClick={remove}>Remove</button>
          </>
        ) : (
          <button className="danger" onClick={() => setConfirming(true)}>Remove deck</button>
        )}
      </div>
    </details>
  );
}

function AddDeck({ find, close, onAdded }: { find: Props["find"]; close: () => void; onAdded: () => void }) {
  const [text, setText] = useState("");
  const [name, setName] = useState("");
  const [checked, setChecked] = useState<Checked | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  // An answer is only good for the list it was worked out from.
  const edit = (t: string) => {
    setText(t);
    setChecked(null);
    setError("");
  };
  const attempt = async (fn: () => Promise<void>) => {
    setBusy(true);
    setError("");
    try {
      await fn();
    } catch (err) {
      setError(message(err));
    } finally {
      setBusy(false);
    }
  };
  const check = () => attempt(async () => setChecked(await api.checkDeck(text)));
  const save = () =>
    attempt(async () => {
      await api.addDeck(text, name);
      onAdded();
      close();
    });
  const paste = () =>
    navigator.clipboard.readText().then(edit, () => setError("Couldn't read the clipboard. Paste into the box instead."));

  const lacking = missing(checked?.cards ?? []);

  return (
    <div className="panel">
      <label htmlFor="list">Decklist</label>
      <textarea
        id="list"
        rows={8}
        spellCheck={false}
        autoCapitalize="none"
        value={text}
        onChange={(e) => edit(e.target.value)}
        placeholder={"Legend:\n1 Irelia, Blade Dancer\n\nMainDeck:\n3 Lightning Rush"}
      />
      <div className="row">
        {/* Browsers only offer the clipboard over https. */}
        {navigator.clipboard && <button onClick={paste}>Paste</button>}
        <button onClick={check} disabled={busy || !text.trim()}>Check</button>
        <button onClick={close}>Cancel</button>
      </div>
      {error && <p className="bad" role="alert">{error}</p>}
      {checked && (
        <>
          <p className={lacking.length ? "bad" : "good"}>
            {lacking.length
              ? `${short(lacking)} short across ${plural(lacking.length, "card")}`
              : "You can build this."}
          </p>
          <label htmlFor="deck-name">Name</label>
          <input id="deck-name" value={name} onChange={(e) => setName(e.target.value)} placeholder={checked.name} />
          <button className="wide primary" onClick={save} disabled={busy}>Save deck</button>
          <CardGroups deck={checked} find={find} />
        </>
      )}
    </div>
  );
}

// CardGroups lists a whole deck, what is short of it first.
function CardGroups({ deck, find }: { deck: Pick<Deck, "cards" | "sideboard">; find: Props["find"] }) {
  const groups: [string, Line[]][] = [
    ["Missing", missing(deck.cards)],
    ["In the collection", deck.cards.filter(covered)],
    ["Sideboard", [...missing(deck.sideboard), ...deck.sideboard.filter(covered)]],
  ];
  return groups.map(
    ([title, lines]) =>
      lines.length > 0 && (
        <div key={title}>
          <h3>{title}</h3>
          <Lines lines={lines} find={find} />
        </div>
      ),
  );
}

function Lines({ lines, find }: { lines: Line[]; find: Props["find"] }) {
  return (
    <ul className="lines">
      {lines.map((l) => (
        <li key={l.name}>
          <span className={covered(l) ? "good" : "bad"}>{covered(l) ? "✓" : `${Math.max(l.need - l.have, 0)}×`}</span>
          <div className="what">
            <button className="link" onClick={() => find(l.nearest || l.name)}>{l.name}</button>
            {l.unknown ? (
              <div className="bad">Not in the catalog{l.nearest && `. Did you mean ${l.nearest}?`}</div>
            ) : (
              <div className="muted">{[l.domains?.join("/"), l.sets?.join(", ")].filter(Boolean).join(" · ")}</div>
            )}
          </div>
          <span className="muted">{l.have}{l.spare && " spare"} of {l.need}</span>
        </li>
      ))}
    </ul>
  );
}
