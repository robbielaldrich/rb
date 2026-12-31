import { useEffect, useState } from "react";
import { api, message, type Card, type Owned, type SetRow, type Tally } from "./api";
import { CardFilters, noFilters, passes } from "./filters";
import { CardSheet, thumb, type Change } from "./card";

// Truncated, not rounded, to match what `rb collection-stats` prints.
const percent = (t: Tally) => (t.total ? Math.floor((t.owned * 100) / t.total) : 0);

interface Props {
  active: boolean;
  cards: Card[] | null;
  owned: Owned;
  change: Change;
}

export function Collection({ active, cards, owned, change }: Props) {
  const [view, setView] = useState<"progress" | "guide">("progress");
  return (
    <>
      <div className="chips" role="group" aria-label="View">
        <button className="chip" aria-pressed={view === "progress"} onClick={() => setView("progress")}>Progress</button>
        <button className="chip" aria-pressed={view === "guide"} onClick={() => setView("guide")}>Guide</button>
      </div>
      {view === "progress" ? <Progress active={active} /> : <Guide cards={cards ?? []} owned={owned} change={change} />}
    </>
  );
}

// Guide is a set in binder order with the cards not held washed out: which
// cards those are, where the progress bars only say how many. One set at a
// time, since the whole catalog is over a thousand pictures.
function Guide({ cards, owned, change }: { cards: Card[]; owned: Owned; change: Change }) {
  const [picked, setPicked] = useState(noFilters);
  const [onlyMissing, setOnlyMissing] = useState(false);
  const [openID, setOpenID] = useState<string | null>(null);
  const filters = { ...picked, set: picked.set || (cards[0]?.set ?? "") };
  const inSet = cards.filter((c) => passes(c, filters));
  const held = (c: Card) => owned[c.id] ?? 0;
  const shown = onlyMissing ? inSet.filter((c) => held(c) === 0) : inSet;
  const open = openID ? cards.find((c) => c.id === openID) : undefined;

  return (
    <>
      <CardFilters cards={cards} value={filters} onChange={setPicked} oneSet />
      <div className="row">
        <p className="muted what">{inSet.filter((c) => held(c) > 0).length} of {inSet.length} printings held</p>
        <button className="chip" aria-pressed={onlyMissing} onClick={() => setOnlyMissing((v) => !v)}>Missing only</button>
      </div>
      <div className="guide">
        {shown.map((c) => (
          <button
            key={c.id}
            className={held(c) ? "" : "missing"}
            onClick={() => setOpenID(c.id)}
            aria-label={`${c.name}, ${held(c) ? "have " + held(c) : "missing"}`}
          >
            <img src={thumb(c.image)} alt="" loading="lazy" className={c.landscape ? "landscape" : ""} />
            {held(c) > 1 && <span>×{held(c)}</span>}
          </button>
        ))}
      </div>
      {open && <CardSheet card={open} qty={held(open)} change={change} close={() => setOpenID(null)} />}
    </>
  );
}

function Progress({ active }: { active: boolean }) {
  const [data, setData] = useState<{ sets: SetRow[]; total: SetRow } | null>(null);
  const [error, setError] = useState("");
  useEffect(() => {
    if (active) api.summary().then((d) => (setData(d), setError("")), (err) => setError(message(err)));
  }, [active]);

  if (error) return <p className="bad" role="alert">{error}</p>;
  if (!data) return <p className="muted">Loading summary…</p>;
  return (
    <>
      <SetBlock row={data.total} title="All sets" />
      {data.sets.map((s) => <SetBlock key={s.set} row={s} title={s.label || s.set || ""} />)}
      <p className="muted">
        Any printing of a card completes it. Playsets need three copies over every printing, and leave out
        battlefields and legends.
      </p>
    </>
  );
}

function SetBlock({ row, title }: { row: SetRow; title: string }) {
  const extras: [string, Tally | null][] = [
    ["Alt art", row.alternate_art],
    ["Overnumbered", row.overnumbered],
    ["Signature", row.signature],
  ];
  return (
    <div className="set">
      <h2>
        {title} {row.set && <span className="muted">{row.set}</span>}
      </h2>
      <Bar label="Cards" t={row.cards} />
      {row.playset && <Bar label="Playsets" t={row.playset} />}
      <p className="muted">
        {extras.flatMap(([label, t]) => (t ? [`${label} ${t.owned}/${t.total}`] : [])).join(" · ")}
      </p>
    </div>
  );
}

function Bar({ label, t }: { label: string; t: Tally }) {
  return (
    <div className="tally">
      <span>{label}</span>
      <progress value={t.owned} max={t.total || 1} aria-label={label} />
      <span>
        {t.owned}/{t.total} <span className="muted">{percent(t)}%</span>
      </span>
    </div>
  );
}
