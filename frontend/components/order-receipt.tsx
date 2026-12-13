"use client";

import { useEffect, useRef, useState } from "react";
import { api, errorMessage } from "../lib/api";
import { orderCode, receiptDate, receiptPaymentMethod, type OrderReceipt } from "../lib/receipts";
import { formatCentavos } from "../lib/returns";

export function ReceiptActions({ orderId }: { orderId: string }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const active = useRef<AbortController>(null);
  const [receipt, setReceipt] = useState<OrderReceipt>();
  const [loading, setLoading] = useState(false);
  const [downloading, setDownloading] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => () => active.current?.abort(), []);

  async function load() {
    const request = new AbortController();
    active.current?.abort();
    active.current = request;
    setReceipt(undefined);
    setError("");
    setLoading(true);
    try {
      const result = await api.orderReceipt(orderId, request.signal);
      if (!request.signal.aborted) setReceipt(result);
    } catch (failure) {
      if (!request.signal.aborted) setError(errorMessage(failure));
    } finally {
      if (!request.signal.aborted) setLoading(false);
    }
  }

  async function download(kind: "receipt" | "refund") {
    const signal = active.current?.signal;
    if (!receipt || !signal || downloading) return;
    setDownloading(true);
    setError("");
    try {
      const { receiptPDF } = await import("../lib/receipt-pdf");
      const pdf = await receiptPDF(receipt, kind);
      if (signal.aborted) return;
      const url = URL.createObjectURL(pdf);
      const link = document.createElement("a");
      link.href = url;
      link.download = `${orderCode(receipt.orderId)}-${kind === "receipt" ? "receipt" : "refund-confirmation"}.pdf`;
      link.click();
      setTimeout(() => URL.revokeObjectURL(url), 1000);
    } catch {
      if (!signal.aborted) setError("The PDF could not be created. Please try again.");
    } finally {
      if (!signal.aborted) setDownloading(false);
    }
  }

  const titleId = `receipt-title-${orderId}`;
  return <>
    <button type="button" className="button secondary" aria-haspopup="dialog" onClick={() => {
      dialog.current?.showModal();
      void load();
    }}>View Receipt</button>
    <dialog ref={dialog} className="panel order-dialog receipt-dialog" aria-labelledby={titleId} onClose={() => {
      active.current?.abort();
      setReceipt(undefined);
      setDownloading(false);
      setError("");
    }}>
      <div className="stack">
        <div className="row">
          <h2 id={titleId}>Payment receipt</h2>
          <form method="dialog"><button className="button secondary">Close</button></form>
        </div>
        {loading && <p role="status">Loading receipt…</p>}
        {error && <p className="callout" role="alert">{error}</p>}
        {!receipt && !loading && error && <div><button className="button secondary" onClick={load}>Retry</button></div>}
        {receipt && <>
          <dl className="grid gap-3 sm:grid-cols-2">
            <div><dt className="muted">Order number</dt><dd>{orderCode(receipt.orderId)}</dd></div>
            <div><dt className="muted">Payment method</dt><dd>{receiptPaymentMethod[receipt.paymentMethod]}</dd></div>
            <div><dt className="muted">Seller</dt><dd className="wrap-anywhere">{receipt.seller}</dd></div>
            <div><dt className="muted">Buyer</dt><dd className="wrap-anywhere">{receipt.buyer}</dd></div>
            <div><dt className="muted">Order date</dt><dd><time dateTime={receipt.orderedAt}>{receiptDate(receipt.orderedAt)} PHT</time></dd></div>
            <div><dt className="muted">Payment collected</dt><dd><time dateTime={receipt.paidAt}>{receiptDate(receipt.paidAt)} PHT</time></dd></div>
          </dl>
          <ul className="order-lines" aria-label="Receipt items">
            {receipt.items.map((item, index) => <li className="row" key={index}>
              <div><strong>{item.name}</strong><p className="muted text-sm">{item.quantity} × {formatCentavos(item.unitCents)}</p></div>
              <strong className="wrap-anywhere">{formatCentavos(item.lineCents)}</strong>
            </li>)}
          </ul>
          <div className="total"><span>Total paid</span><strong>{formatCentavos(receipt.totalCents)}</strong></div>
          <div><button type="button" className="button" disabled={downloading} onClick={() => download("receipt")}>Download PDF</button></div>
          {receipt.refund && <section className="callout stack">
            <h3>Refund confirmation</h3>
            <p><strong>{formatCentavos(receipt.refund.amountCents)}</strong> refunded on{" "}
              <time dateTime={receipt.refund.paidAt}>{receiptDate(receipt.refund.paidAt)} PHT</time>.</p>
            <div><button type="button" className="button secondary" disabled={downloading} onClick={() => download("refund")}>Download Refund Confirmation</button></div>
          </section>}
          {downloading && <p role="status">Preparing PDF…</p>}
        </>}
      </div>
    </dialog>
  </>;
}
