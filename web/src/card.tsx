import { useEffect, useRef } from "react";
import type { Card } from "./api";

export type Change = (id: string, by: { delta: number } | { remove: true }) => void;

// Decklists and people both spell names without the catalog's punctuation:
// "Irelia, Blade Dancer" for "Irelia - Blade Dancer", "reksai" for "Rek'Sai".
export const normalize = (s: string) =>
  s.toLowerCase().replace(/['’]/g, "").replace(/[^a-z0-9]+/g, " ").trim();

// Most image URLs already carry a query string, but not all of them.
export const thumb = (url: string) => url + (url.includes("?") ? "&" : "?") + "w=160";

export function Stepper({ card, qty, change }: { card: Card; qty: number; change: Change }) {
  return (
    <div className="stepper">
      <button disabled={qty === 0} onClick={() => change(card.id, { delta: -1 })} aria-label={"One fewer " + card.name}>
        −
      </button>
      <output className={qty > 0 ? "held" : ""}>{qty}</output>
      <button onClick={() => change(card.id, { delta: 1 })} aria-label={"One more " + card.name}>
        +
      </button>
    </div>
  );
}

export function CardSheet({ card, qty, change, close }: { card: Card; qty: number; change: Change; close: () => void }) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const d = ref.current!;
    if (!d.open) d.showModal();
  }, []);
  return (
    // A tap on the backdrop lands on the dialog itself, not on anything in it.
    <dialog ref={ref} onClose={close} onClick={(e) => e.target === e.currentTarget && e.currentTarget.close()}>
      <div className="sheet">
        <img src={card.image} alt={card.name} className={card.landscape ? "landscape" : ""} />
        <div className="row">
          <div className="what">
            <strong>{card.name}</strong>
            <div className="muted">
              {card.set} {card.number}
            </div>
          </div>
          <Stepper card={card} qty={qty} change={change} />
        </div>
        <div className="row">
          <button disabled={qty === 0} className="danger" onClick={() => change(card.id, { remove: true })}>
            Remove from collection
          </button>
          <button onClick={() => ref.current!.close()}>Close</button>
        </div>
      </div>
    </dialog>
  );
}
