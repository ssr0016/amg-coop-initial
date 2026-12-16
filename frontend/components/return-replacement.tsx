"use client";

import { useState, type FormEvent } from "react";
import { api, errorMessage } from "../lib/api";
import { returnPhotoTypes } from "../lib/models";
import { orderCode, receiptDate } from "../lib/receipts";
import { readReturnPhoto } from "../lib/return-photo";
import {
  replacementMethodLabel, type Replacement, type ReplacementConfirmation, type ReplacementIssue,
  type ReplacementMethod, type ReturnItem,
} from "../lib/returns";
import { useReturnMutation } from "../lib/use-return-mutation";

export function ReplacementDetails({ replacement, slip }: {
  replacement: Replacement;
  slip?: { orderId: string; items: ReturnItem[] };
}) {
  const [downloading, setDownloading] = useState(false);
  const [error, setError] = useState("");

  async function download() {
    if (!slip || downloading) return;
    setDownloading(true);
    setError("");
    try {
      const { replacementPDF, downloadPDF } = await import("../lib/receipt-pdf");
      const pdf = await replacementPDF(slip.orderId, replacement, slip.items);
      downloadPDF(pdf, `${orderCode(slip.orderId)}-replacement-slip.pdf`);
    } catch {
      setError("The replacement slip could not be created. Please try again.");
    } finally {
      setDownloading(false);
    }
  }

  return <section className="stack" aria-label="Replacement details">
    <p><strong>{replacementMethodLabel[replacement.method]}</strong> · Issued {receiptDate(replacement.issuedAt)} PHT</p>
    {replacement.details && <p className="whitespace-pre-wrap wrap-anywhere">{replacement.details}</p>}
    {replacement.receivedAt && <p>Receipt confirmed {receiptDate(replacement.receivedAt)} PHT</p>}
    {replacement.note && <p className="whitespace-pre-wrap wrap-anywhere">{replacement.note}</p>}
    {slip && <div><button className="button secondary" type="button" onClick={download} disabled={downloading}>
      {downloading ? "Preparing PDF…" : "Download replacement slip"}
    </button></div>}
    {error && <p role="alert" className="callout">{error}</p>}
  </section>;
}

export function RefundOfferAction({ id, version, staff, disabled, onSaved, onConflict }: {
  id: string; version: number; staff?: boolean; disabled?: boolean; onSaved: () => void; onConflict: (message: string) => void;
}) {
  const { submit, saving, retry, error } = useReturnMutation<boolean>(
    (requestId) => staff
      ? api.returnAction(id, version, requestId, { path: "refund-offer", body: {} })
      : api.acceptRefundOffer(id, version, requestId),
    onSaved,
    onConflict,
  );
  return <div className="stack">
    {error && <p role="alert" className="callout">{error}</p>}
    <div><button type="button" className="button secondary" disabled={disabled || saving}
      onClick={() => void submit(true)}>
      {saving ? "Saving…" : retry ? "Retry refund action" : staff ? "Offer refund for unavailable stock" : "Accept refund offer"}
    </button></div>
  </div>;
}

export function ReplacementAction({ id, version, staff, disabled, onSaved, onConflict }: {
  id: string; version: number; staff?: boolean; disabled?: boolean; onSaved: () => void; onConflict: (message: string) => void;
}) {
  const [readingPhoto, setReadingPhoto] = useState(false);
  const { submit, saving, retry, error, setError } = useReturnMutation<ReplacementIssue | ReplacementConfirmation>(
    (requestId, input) => "method" in input
      ? api.returnAction(id, version, requestId, { path: "replacement", body: input })
      : api.confirmReplacement(id, version, requestId, input),
    onSaved,
    onConflict,
  );

  async function send(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (retry) { await submit(); return; }
    const data = new FormData(event.currentTarget);
    setReadingPhoto(true);
    try {
      const photo = await readReturnPhoto(data.get("photo"));
      if (staff) {
        const method = String(data.get("method")) as ReplacementMethod;
        await submit({ method, details: String(data.get("details") ?? "").trim(), photo });
      } else {
        await submit({ received: true, note: String(data.get("note") ?? "").trim(), photo });
      }
    } catch (failure) {
      setError(errorMessage(failure));
    } finally {
      setReadingPhoto(false);
    }
  }

  const label = staff ? "Issue replacement" : "Confirm replacement received";
  return <form className="stack" onSubmit={send} aria-label={label}>
    <fieldset className="stack" disabled={disabled || saving || retry || readingPhoto}>
      {staff ? <>
        <div className="field">
          <label htmlFor={`replacement-method-${id}`}>Replacement handoff</label>
          <select id={`replacement-method-${id}`} name="method" required defaultValue="">
            <option value="">Select a method</option>
            <option value="delivery">Delivery</option>
            <option value="pickup">Pickup</option>
          </select>
        </div>
        <label className="field">Tracking or pickup details (optional)<textarea name="details" maxLength={1000} rows={3} /></label>
      </> : <label className="field">Receipt note (optional)<textarea name="note" maxLength={1000} rows={3} /></label>}
      <label className="field">{staff ? "Outgoing photo" : "Received item photo"} (optional, up to 512 KB)
        <input name="photo" type="file" accept={returnPhotoTypes.join(",")} />
      </label>
    </fieldset>
    {error && <p role="alert" className="callout">{error}</p>}
    <div><button className="button" disabled={disabled || saving || readingPhoto}>
      {saving ? "Saving…" : retry ? "Retry action" : label}
    </button></div>
  </form>;
}
