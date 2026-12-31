import { useDeferredValue, useEffect, useMemo, useRef, useState } from "react";
import type { Card, Owned } from "./api";
import { CardSheet, normalize, Stepper, thumb, type Change } from "./card";

const PAGE = 50;

interface Props {
  cards: Card[] | null;
  owned: Owned;
  query: string;
  setQuery: (q: string) => void;
  change: Change;
}

export function Cards({ cards, owned, query, setQuery, change }: Props) {
  const [onlyOwned, setOnlyOwned] = useState(false);
  const [limit, setLimit] = useState(PAGE);
  const [openID, setOpenID] = useState<string | null>(null);
  const deferred = useDeferredValue(query);

  // Set, domain and rarity are searched along with the name, so "ven chaos"
  // narrows to a pile the way `just collect VEN chaos` does.
  const index = useMemo(
    () =>
      (cards ?? []).map((card) => ({
        card,
        text: normalize([card.name, card.set, card.rarity, ...(card.domains ?? [])].join(" ")),
        number: card.number.split("/")[0]!.toLowerCase(),
      })),
    [cards],
  );

  const found = useMemo(() => {
    const terms = normalize(deferred).split(" ").filter(Boolean);
    if (terms.length === 0) return index;
    return index.filter(({ text, number }) => terms.every((t) => (/^\d/.test(t) ? number === t : text.includes(t))));
  }, [index, deferred]);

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

  useEffect(() => setLimit(PAGE), [deferred, onlyOwned]);

  const held = useMemo(() => Object.values(owned).filter((n) => n > 0).length, [owned]);
  const searching = deferred.trim() !== "" || onlyOwned;
  const open = openID ? cards?.find((c) => c.id === openID) : undefined;

  return (
    <>
      <div className="search">
        <input
          type="search"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder="Name, set, domain, rarity"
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
      <p className="muted">
        {!cards
          ? "Loading cards…"
          : searching
            ? `${matches.length} ${matches.length === 1 ? "match" : "matches"}`
            : `${held} of ${cards.length} printings in the collection`}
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
