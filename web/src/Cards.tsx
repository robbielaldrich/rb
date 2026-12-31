import { useDeferredValue, useEffect, useMemo, useRef, useState } from "react";
import type { Card, Owned } from "./api";
import { CardFilters, noFilters, passes, type Filters } from "./filters";
import { CardSheet, normalize, Stepper, thumb, type Change } from "./card";

const PAGE = 50;

interface Props {
  cards: Card[] | null;
  owned: Owned;
  query: string;
  setQuery: (q: string) => void;
  filters: Filters;
  setFilters: (f: Filters) => void;
  change: Change;
}

export function Cards({ cards, owned, query, setQuery, filters, setFilters, change }: Props) {
  const [onlyOwned, setOnlyOwned] = useState(false);
  const [limit, setLimit] = useState(PAGE);
  const [openID, setOpenID] = useState<string | null>(null);
  const deferred = useDeferredValue(query);

  const index = useMemo(
    () =>
      (cards ?? []).map((card) => ({
        card,
        text: normalize(card.name),
        number: card.number.split("/")[0]!.toLowerCase(),
      })),
    [cards],
  );

  const found = useMemo(() => {
    const terms = normalize(deferred).split(" ").filter(Boolean);
    return index.filter(
      ({ card, text, number }) =>
        passes(card, filters) && terms.every((t) => (/^\d/.test(t) ? number === t : text.includes(t))),
    );
  }, [index, deferred, filters]);

  // Which cards count as owned is settled when the list is drawn up rather
  // than on every tap, so a card taken down to none stays put to be tapped
  // back up again.
  const ownedRef = useRef(owned);
  ownedRef.current = owned;
  const loaded = Object.keys(owned).length > 0;
  const matches = useMemo(
    () => (onlyOwned ? found.filter(({ card }) => (ownedRef.current[card.id] ?? 0) > 0) : found),
    [found, onlyOwned, loaded],
  );

  useEffect(() => setLimit(PAGE), [deferred, onlyOwned, filters]);

  const held = useMemo(() => Object.values(owned).filter((n) => n > 0).length, [owned]);
  const filtered = onlyOwned || Object.values(filters).some(Boolean);
  const searching = deferred.trim() !== "" || filtered;
  const open = openID ? cards?.find((c) => c.id === openID) : undefined;

  return (
    <>
      <div className="search">
        <input
          type="search"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder="Name or number"
          aria-label="Search cards"
          autoCapitalize="none"
          autoCorrect="off"
          enterKeyHint="search"
          onKeyDown={(e) => e.key === "Enter" && e.currentTarget.blur()}
        />
        <button className="chip" aria-pressed={onlyOwned} onClick={() => setOnlyOwned((v) => !v)}>
          Owned
        </button>
      </div>
      <CardFilters cards={cards ?? []} value={filters} onChange={setFilters} />
      <p className="muted count">
        {!cards
          ? "Loading cards…"
          : searching
            ? `${matches.length} ${matches.length === 1 ? "match" : "matches"}`
            : `${held} of ${cards.length} printings in the collection`}
        {filtered && (
          <button className="link" onClick={() => (setFilters(noFilters), setOnlyOwned(false))}>
            Clear filters
          </button>
        )}
      </p>
      <ul className="cards">
        {matches.slice(0, limit).map(({ card }) => (
          <li key={card.id}>
            <button className="thumb" onClick={() => setOpenID(card.id)} aria-label={"Show " + card.name}>
              <img src={thumb(card.image)} alt="" loading="lazy" className={card.landscape ? "landscape" : ""} />
            </button>
            <div className="what">
              <div>{card.name}</div>
              <div className="muted">
                {card.set} {card.number}
              </div>
            </div>
            <Stepper card={card} qty={owned[card.id] ?? 0} change={change} />
          </li>
        ))}
      </ul>
      {matches.length > limit && (
        <button className="wide" onClick={() => setLimit((n) => n + PAGE)}>
          Show more ({matches.length - limit} left)
        </button>
      )}
      {open && (
        <CardSheet card={open} qty={owned[open.id] ?? 0} change={change} close={() => setOpenID(null)} />
      )}
    </>
  );
}
