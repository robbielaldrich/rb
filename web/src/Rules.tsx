import { useEffect, useMemo, useState, type ReactNode } from "react";
import { api, message, type Ruling, type Rulings } from "./api";

const CATEGORIES = [
  ["all", "Everything"],
  ["reddit-field-notes", "Field notes"],
  ["general-rules", "Core systems"],
  ["mechanics", "Keywords"],
  ["cards", "Card rulings"],
] as const;

// Shuffled because the rulings arrive grouped by topic, and three questions
// into the Hidden block you know the fourth is about hiding too.
function shuffled<T>(xs: T[]): T[] {
  const out = [...xs];
  for (let i = out.length - 1; i > 0; i--) {
    const j = Math.floor(Math.random() * (i + 1));
    [out[i], out[j]] = [out[j]!, out[i]!];
  }
  return out;
}

export function Rules() {
  const [data, setData] = useState<Rulings | null>(null);
  const [error, setError] = useState("");
  const [category, setCategory] = useState("all");
  const [round, setRound] = useState(0);
  const [at, setAt] = useState(0);
  const [revealed, setRevealed] = useState(false);

  useEffect(() => {
    api.rulings().then(setData, (err) => setError(message(err)));
  }, []);

  const run = useMemo(
    () => shuffled((data?.rulings ?? []).filter((r) => category === "all" || r.category === category)),
    [data, category, round],
  );

  if (error) return <p className="bad" role="alert">{error}</p>;
  if (!data) return <p className="muted">Loading rulings…</p>;

  const start = (c: string) => {
    setCategory(c);
    setRound((n) => n + 1);
    setAt(0);
    setRevealed(false);
  };
  const next = () => {
    setAt((n) => n + 1);
    setRevealed(false);
    window.scrollTo(0, 0);
  };
  const ruling = run[at];

  return (
    <>
      <div className="chips" role="group" aria-label="Category">
        {CATEGORIES.map(([id, label]) => (
          <button key={id} className="chip" aria-pressed={id === category} onClick={() => start(id)}>
            {label}
          </button>
        ))}
      </div>
      {ruling ? (
        <>
          <p className="muted">
            {at + 1} of {run.length} · {ruling.topic}
          </p>
          <p className="question">{ruling.question}</p>
          <div className="named">
            {(data.cards[ruling.question] ?? []).map((c) => (
              <img key={c.name} src={c.image} alt={c.name} loading="lazy" className={c.landscape ? "landscape" : ""} />
            ))}
          </div>
          {revealed && <Answer ruling={ruling} />}
          <button className="wide primary" onClick={revealed ? next : () => setRevealed(true)}>
            {revealed ? "Next question" : "Show answer"}
          </button>
        </>
      ) : (
        <>
          <p className="question">That's all {run.length} rulings.</p>
          <button className="wide primary" onClick={() => start(category)}>Go round again</button>
        </>
      )}
      {/* Share-alike requires the attribution to travel with the page. */}
      <p className="muted credit">
        Card, keyword and core-systems rulings adapted from the community{" "}
        <a href="https://www.riftboundfaq.com/">Riftbound FAQ</a> under{" "}
        <a href="https://creativecommons.org/licenses/by-sa/4.0/">CC BY-SA 4.0</a>, reviewed against Core Rules 1.4;
        field notes are from r/Riftbound threads. None of it is official Riot rules text. Check anything
        tournament-critical against the <a href="https://playriftbound.com/en-us/rules-hub/">Rules Hub</a>.
      </p>
    </>
  );
}

function Answer({ ruling }: { ruling: Ruling }) {
  return (
    <div className="answer">
      {ruling.answer.split(/\n\n+/).map((block, i) => {
        const lines = block.split("\n");
        return lines.every((l) => l.startsWith("- ")) ? (
          <ul key={i}>{lines.map((l, j) => <li key={j}>{emphasised(l.slice(2))}</li>)}</ul>
        ) : (
          <p key={i}>{emphasised(block.replace(/\n/g, " "))}</p>
        );
      })}
      <p className="muted">
        {ruling.rules?.length ? `Rules ${ruling.rules.join(", ")} · ` : ""}
        {/* Forum consensus says so, rather than looking like a cited rule. */}
        {ruling.category === "reddit-field-notes" && "Community thread · "}
        <a href={ruling.source} target="_blank" rel="noreferrer">Source</a>
      </p>
    </div>
  );
}

// Splitting on the ** delimiter leaves the emphasised runs at odd indices.
const emphasised = (text: string): ReactNode[] =>
  text.split("**").map((part, i) => (i % 2 ? <strong key={i}>{part}</strong> : part));
