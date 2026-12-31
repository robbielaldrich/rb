import { useMemo } from "react";
import type { Card } from "./api";

export const noFilters = { set: "", domain: "", rarity: "" };
export type Filters = typeof noFilters;

// passes asks for exact values, where the search box looks for pieces of a
// name: "ven" is also in the middle of Ravenbloom.
export const passes = (c: Card, f: Filters) =>
  (!f.set || c.set === f.set) &&
  (!f.domain || !!c.domains?.includes(f.domain)) &&
  (!f.rarity || c.rarity === f.rarity);

const RARITIES = ["Common", "Uncommon", "Rare", "Epic", "Showcase", "Promo"];

interface Props {
  cards: Card[];
  value: Filters;
  onChange: (f: Filters) => void;
  // The guide shows one set at a time, so it leaves out the choice of all.
  oneSet?: boolean;
}

export function CardFilters({ cards, value, onChange, oneSet }: Props) {
  // Offered from the catalog, so a new set turns up here by itself.
  const options = useMemo(() => {
    const distinct = (xs: string[]) => [...new Set(xs)].filter(Boolean).sort();
    return {
      set: distinct(cards.map((c) => c.set)),
      domain: distinct(cards.flatMap((c) => c.domains ?? [])),
      rarity: distinct(cards.map((c) => c.rarity)).sort((a, b) => RARITIES.indexOf(a) - RARITIES.indexOf(b)),
    };
  }, [cards]);

  const pick = (key: keyof Filters, label: string) => (
    <select
      value={value[key]}
      onChange={(e) => onChange({ ...value, [key]: e.target.value })}
      aria-label={label}
      className={value[key] ? "on" : ""}
    >
      {!(key === "set" && oneSet) && <option value="">{label}</option>}
      {options[key].map((o) => <option key={o}>{o}</option>)}
    </select>
  );
  return (
    <div className="filters three">
      {pick("set", "Set")}
      {pick("domain", "Domain")}
      {pick("rarity", "Rarity")}
    </div>
  );
}
