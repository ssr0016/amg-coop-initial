"use client";

import { useRef, useState, type FormEvent } from "react";
import { api, MarketAPIError, errorMessage } from "../lib/api";
import { formatCentavos, type ReturnReceipt } from "../lib/returns";
import type { Order } from "../lib/models";
import { ReturnStatusBadge } from "./shared";

export function useReturnMutation<T>(
  send: (requestId: string, input: T) => Promise<ReturnReceipt>,
  onSaved: () => void,
  onConflict: (message: string) => void,
) {
  const busy = useRef(false);
  const draft = useRef<{ requestId: string; input: T }>(null);
  const [saving, setSaving] = useState(false);
  const [retry, setRetry] = useState(false);
  const [error, setError] = useState("");

  async function submit(input?: T) {
    if (busy.current || (!draft.current && input === undefined)) return;
    const request = draft.current ?? { requestId: crypto.randomUUID(), input: input as T };
    draft.current = request;
    busy.current = true;
    setSaving(true);
    setError("");
    try {
      await send(request.requestId, request.input);
    } catch (failure) {
      const message = errorMessage(failure);
      const definite = failure instanceof MarketAPIError && failure.status >= 400 && failure.status < 500
        && ![408, 425, 429].includes(failure.status);
      if (definite) draft.current = null;
      setRetry(!definite);
      if (failure instanceof MarketAPIError && failure.status === 409) onConflict(message);
      else setError(message);
      return;
    } finally {
      busy.current = false;
      setSaving(false);
    }
    draft.current = null;
    setRetry(false);
    onSaved();
  }
  return { submit, saving, retry, error, setError };
}

export function LiveReturn({ order, refresh }: { order: Order; refresh: () => void }) {
  const [open, setOpen] = useState(false);
  const [notice, setNotice] = useState("");
  const result = order.returnCase;
  const { submit, saving, retry, error, setError } = useReturnMutation<{ reason: string; details: string }>(
    (requestId, input) => api.submitReturn(order.id, { requestId, ...input }),
    () => { setOpen(false); setNotice("Return request submitted."); refresh(); },
    (message) => { setOpen(false); setNotice(message); refresh(); },
  );

  function send(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (retry) { void submit(); return; }
    const data = new FormData(event.currentTarget);
    const reason = String(data.get("reason") ?? "").trim();
    const details = String(data.get("details") ?? "").trim();
    if (!reason) { setError("Enter a reason for the return."); return; }
    void submit({ reason, details });
  }

  return <>
    {notice && <p className="callout" role="status">{notice}</p>}
    {result && <section className="callout stack" aria-label="Return status">
      <h3><ReturnStatusBadge value={result.status} /></h3>
      <p className="whitespace-pre-wrap wrap-anywhere">{result.reason}</p>
      {result.details && <p className="whitespace-pre-wrap wrap-anywhere">{result.details}</p>}
      <p className="muted text-sm">Submitted <time dateTime={result.submittedAt}>{new Date(result.submittedAt).toLocaleString()}</time></p>
      {result.rejectionReason && <p className="whitespace-pre-wrap wrap-anywhere">{result.rejectionReason}</p>}
      {result.approvedAmountCents && <p>Refund amount <strong>{formatCentavos(result.approvedAmountCents)}</strong></p>}
    </section>}
    {order.canRequestReturn && !notice && <div className="stack">
      <div><button type="button" className="button secondary" aria-expanded={open} disabled={saving || retry} onClick={() => setOpen(!open)}>
        {open ? "Close return form" : "Request a return"}
      </button></div>
      {open && <form className="stack" onSubmit={send}>
        {order.returnDeadline && <p>Request a full order return before <time dateTime={order.returnDeadline}>
          {new Date(order.returnDeadline).toLocaleString()}</time>.</p>}
        <fieldset className="stack" disabled={saving || retry}>
          <label className="field">Return reason<input name="reason" required maxLength={200} /></label>
          <label className="field">Details (optional)<textarea name="details" maxLength={1000} rows={3} /></label>
        </fieldset>
        {error && <p className="callout" role="alert">{error}</p>}
        <div><button className="button" disabled={saving}>{saving ? "Submitting…" : retry ? "Retry return request" : "Submit return request"}</button></div>
      </form>}
    </div>}
  </>;
}
