"use client";

import { useState, type FormEvent } from "react";
import { api, errorMessage } from "../lib/api";
import { returnPhotoTypes, type Order } from "../lib/models";
import { readReturnPhoto } from "../lib/return-photo";
import { formatCentavos, returnResolutionLabel, type ReturnItem, type ReturnResolution, type ReturnSubmission } from "../lib/returns";
import { useReturnMutation } from "../lib/use-return-mutation";
import { ReturnThread } from "./return-thread";
import { RefundOfferAction, ReplacementAction, ReplacementDetails } from "./return-replacement";
import { ReturnStatusBadge } from "./shared";

export function LiveReturn({ order, refresh }: { order: Order; refresh: () => void }) {
  const [open, setOpen] = useState(false);
  const [notice, setNotice] = useState("");
  const [readingPhoto, setReadingPhoto] = useState(false);
  const result = order.returnCase;
  const { submit, saving, retry, error, setError } = useReturnMutation<ReturnSubmission>(
    (requestId, input) => api.submitReturn(order.id, { requestId, ...input }),
    () => { setOpen(false); setNotice("Return request submitted."); refresh(); },
    (message) => { setOpen(false); setNotice(message); refresh(); },
  );

  async function send(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (retry) { void submit(); return; }
    const data = new FormData(event.currentTarget);
    const reason = String(data.get("reason") ?? "").trim();
    const details = String(data.get("details") ?? "").trim();
    const preferredResolution = String(data.get("preferredResolution")) as ReturnResolution;
    if (!reason) { setError("Enter a reason for the return."); return; }
    const items = order.items.map(({ productId }) => ({ productId, quantity: Number(data.get(`return-${productId}`)) }))
      .filter(({ quantity }) => quantity > 0);
    if (items.length === 0) { setError("Select at least one item to return."); return; }
    setReadingPhoto(true);
    try {
      const photo = await readReturnPhoto(data.get("photo"));
      await submit({ reason, details, items, preferredResolution, photo });
    } catch (failure) {
      setError(errorMessage(failure));
    } finally {
      setReadingPhoto(false);
    }
  }

  return <>
    {notice && <p className="callout" role="status">{notice}</p>}
    {result && <section className="callout stack" aria-label="Return status">
      <h3><ReturnStatusBadge value={result.status} /></h3>
      {result.items && <ReturnItems items={result.items} />}
      {result.items && <p>Preferred resolution · {returnResolutionLabel[result.preferredResolution ?? "refund"]}</p>}
      <p className="whitespace-pre-wrap wrap-anywhere">{result.reason}</p>
      {result.details && <p className="whitespace-pre-wrap wrap-anywhere">{result.details}</p>}
      <p className="muted text-sm">Submitted <time dateTime={result.submittedAt}>{new Date(result.submittedAt).toLocaleString()}</time></p>
      {result.rejectionReason && <p className="whitespace-pre-wrap wrap-anywhere">{result.rejectionReason}</p>}
      {result.approvalReason && <p className="whitespace-pre-wrap wrap-anywhere"><strong>Approval reason</strong> · {result.approvalReason}</p>}
      {result.approvedAmountCents && <p>Refund amount <strong>{formatCentavos(result.approvedAmountCents)}</strong></p>}
      {result.hasSharedPaymentEvidence && <p><a className="text-link" href={`/api/orders/${encodeURIComponent(order.id)}/return/payment-evidence`}
        target="_blank" rel="noreferrer">View shared payment proof</a></p>}
      {result.offeredAmountCents && <p>The replacement is out of stock. Accept the offered refund of <strong>{formatCentavos(result.offeredAmountCents)}</strong> to proceed.</p>}
      {result.status === "refund_offered" && <RefundOfferAction key={result.version} id={result.id} version={result.version}
        onSaved={() => { setNotice("Refund offer accepted."); refresh(); }}
        onConflict={(message) => { setNotice(message); refresh(); }} />}
      {result.replacement && <ReplacementDetails replacement={result.replacement} slip={{ orderId: order.id, items: result.items ?? [] }} />}
      <ReturnThread key={result.id} id={order.id} />
      {result.status === "replacement_issued" && <ReplacementAction id={result.id} version={result.version}
        onSaved={() => { setNotice("Replacement receipt confirmed."); refresh(); }}
        onConflict={(message) => { setNotice(message); refresh(); }} />}
    </section>}
    {order.canRequestReturn && !notice && <div className="stack">
      <div><button type="button" className="button secondary" aria-expanded={open} disabled={saving || readingPhoto || retry} onClick={() => setOpen(!open)}>
        {open ? "Close return form" : "Request a return"}
      </button></div>
      {open && <form className="stack" onSubmit={send}>
        {order.returnDeadline && <p>Request a return before <time dateTime={order.returnDeadline}>
          {new Date(order.returnDeadline).toLocaleString()}</time>.</p>}
        <fieldset className="stack" disabled={saving || readingPhoto || retry}>
          <legend>Items to return</legend>
          {order.items.map((item) => <label className="field" key={item.productId}>
            Return quantity for {item.name} (up to {item.quantity})
            <input type="number" name={`return-${item.productId}`} min={0} max={item.quantity} step={1} defaultValue={0} required />
          </label>)}
          <div className="field">
            <label htmlFor={`resolution-${order.id}`}>Preferred resolution</label>
            <select id={`resolution-${order.id}`} name="preferredResolution" defaultValue="refund">
              <option value="refund">Refund</option>
              <option value="replacement">Replacement</option>
            </select>
          </div>
          <label className="field">Return reason<input name="reason" required maxLength={200} /></label>
          <label className="field">Details (optional)<textarea name="details" maxLength={1000} rows={3} /></label>
          <label className="field">Damage photo (optional, up to 512 KB)<input name="photo" type="file" accept={returnPhotoTypes.join(",")} /></label>
        </fieldset>
        {error && <p className="callout" role="alert">{error}</p>}
        <div><button className="button" disabled={saving || readingPhoto}>{saving ? "Submitting…" : retry ? "Retry return request" : "Submit return request"}</button></div>
      </form>}
    </div>}
  </>;
}

export function ReturnItems({ items }: { items: ReturnItem[] }) {
  return <ul aria-label="Affected items" className="stack">
    {items.map(({ productId, name, unitCents, requestedQuantity, approvedQuantity }) => <li key={productId}>
      {name} · {formatCentavos(unitCents)} each · {requestedQuantity} requested
      {approvedQuantity !== undefined && ` · ${approvedQuantity} approved`}
    </li>)}
  </ul>;
}
