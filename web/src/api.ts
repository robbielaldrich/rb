export interface Card {
  id: string;
  name: string;
  set: string;
  number: string;
  image: string;
  landscape?: boolean;
  domains: string[] | null;
  rarity: string;
}

export type Owned = Record<string, number>;

export interface Line {
  name: string;
  need: number;
  have: number;
  spare?: boolean;
  unknown?: boolean;
  nearest?: string;
  sets: string[] | null;
  domains: string[] | null;
}

export interface Deck {
  id: string;
  name: string;
  legend: string;
  set: string;
  added_at: string;
  cards: Line[];
  sideboard: Line[];
}

export interface Checked {
  name: string;
  cards: Line[];
  sideboard: Line[];
}

export interface Tally {
  owned: number;
  total: number;
}

export interface SetRow {
  set?: string;
  label?: string;
  cards: Tally;
  playset: Tally | null;
  alternate_art: Tally | null;
  overnumbered: Tally | null;
  signature: Tally | null;
}

export interface Ruling {
  category: string;
  topic: string;
  question: string;
  answer: string;
  rules: string[] | null;
  source: string;
}

export interface Rulings {
  rulings: Ruling[];
  cards: Record<string, { name: string; image: string; landscape?: boolean }[]>;
}

export interface Status {
  pending: number;
  saving: boolean;
  saved_at: string | null;
  unchanged: boolean;
  error: string;
}

async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
  let resp: Response;
  try {
    resp = await fetch("/api/" + path, {
      method,
      headers: body === undefined ? undefined : { "Content-Type": "application/json" },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    // The browser's own message is "Load failed", which says nothing.
    throw new Error("Can't reach the server. Is Tailscale connected?");
  }
  const data = await resp.json().catch(() => null);
  if (!resp.ok) throw new Error(data?.error ?? `${resp.status} ${resp.statusText}`);
  return data as T;
}

export const api = {
  cards: () => call<Card[]>("GET", "cards"),
  owned: () => call<Owned>("GET", "collection"),
  decks: () => call<Deck[]>("GET", "decks"),
  summary: () => call<{ sets: SetRow[]; total: SetRow }>("GET", "summary"),
  rulings: () => call<Rulings>("GET", "rulings"),
  status: () => call<Status>("GET", "status"),
  changeCard: (id: string, change: { delta: number } | { remove: true }) =>
    call<{ quantity: number }>("POST", "collection/" + encodeURIComponent(id), change),
  checkDeck: (text: string) => call<Checked>("POST", "decks/check", { text }),
  addDeck: (text: string, name: string) => call<{ id: string }>("POST", "decks", { text, name }),
  removeDeck: (id: string) => call<{ id: string }>("DELETE", "decks/" + id),
};

export const message = (err: unknown) => (err instanceof Error ? err.message : String(err));
