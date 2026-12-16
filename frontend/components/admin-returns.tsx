"use client";

import { useEffect, useState, type FormEvent } from "react";
import { api, errorMessage } from "../lib/api";
import type { User } from "../lib/models";
import {
  formatCentavos, parsePesoAmount, replacementMethodLabel, returnResolutionLabel, returnStatuses, returnStatusLabel,
  type PaymentDetails, type ReturnAction, type ReturnDetail, type ReturnEvent, type ReturnQueue, type ReturnStatus,
} from "../lib/returns";
import { useReturnMutation } from "../lib/use-return-mutation";
import { ReturnItems } from "./live-returns";
import { RefundOfferAction, ReplacementAction, ReplacementDetails } from "./return-replacement";
import { ReturnPaymentEvidence } from "./return-payment-evidence";
import { ReturnThread } from "./return-thread";
import { orderCode } from "./shop";
import { Empty, ReturnStatusBadge } from "./shared";

const timestamp = (value: string) => new Date(value).toLocaleString(undefined, { timeZoneName: "short" });

export function AdminReturns({ members }: { members: User[] }) {
  const [status, setStatus] = useState<ReturnStatus | "">("");
  const [queue, setQueue] = useState<ReturnQueue>();
  const [before, setBefore] = useState<string>();
  const [selected, setSelected] = useState<string>();
  const [version, setVersion] = useState(0);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    const controller = new AbortController();
    api.adminReturns(status, controller.signal, before).then((result) => {
      if (controller.signal.aborted) return;
      setQueue((previous) => before && previous
        ? { ...result, items: [...previous.items, ...result.items] }
        : result);
    }).catch((failure) => {
      if (!controller.signal.aborted) setError(errorMessage(failure));
    }).finally(() => {
      if (!controller.signal.aborted) setLoading(false);
    });
    return () => controller.abort();
  }, [status, before, version]);

  function refresh() {
    setBefore(undefined);
    setError("");
    setLoading(true);
    setVersion((current) => current + 1);
  }

  return <section className="stack mt-6" aria-label="Returns">
    <div className="field sm:max-w-xs">
      <label htmlFor="return-filter">Filter returns by status</label>
      <select id="return-filter" value={status} onChange={(event) => {
        setStatus(event.target.value as ReturnStatus | "");
        setQueue(undefined);
        setSelected(undefined);
        refresh();
      }}>
        <option value="">All return statuses</option>
        {returnStatuses.map((item) => <option key={item} value={item}>{returnStatusLabel[item]}</option>)}
      </select>
    </div>
    {error && <p className="callout" role="alert">{error} <button className="text-link" type="button" onClick={refresh}>Reload returns</button></p>}
    {loading && <p role="status">Loading returns…</p>}
    {selected && <ReturnCase key={selected} id={selected} refreshQueue={refresh} members={members} />}
    {queue?.items.map((item) => <article key={item.id} className="panel row">
      <div>
        <h2>{orderCode(item.orderId)}</h2>
        <p>{members.find(({ id }) => id === item.memberId)?.name ?? item.memberId}</p>
        <p className="muted text-sm"><ReturnStatusBadge value={item.status} /> · {timestamp(item.submittedAt)}</p>
      </div>
      <button className="button secondary" type="button" aria-expanded={selected === item.id}
        onClick={() => setSelected(selected === item.id ? undefined : item.id)}>
        {selected === item.id ? "Hide return" : "View return"}
      </button>
    </article>)}
    {queue && !queue.items.length && !loading && <Empty>No returns match this status.</Empty>}
    {queue?.nextBefore && <div><button className="button secondary" type="button" disabled={loading || Boolean(error)}
      onClick={() => { setLoading(true); setBefore(queue.nextBefore ?? undefined); }}>Load older returns</button></div>}
  </section>;
}

function ReturnCase({ id, refreshQueue, members }: { id: string; refreshQueue: () => void; members: User[] }) {
  const [detail, setDetail] = useState<ReturnDetail>();
  const [notice, setNotice] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  const [version, setVersion] = useState(0);
  const [auditPage, setAuditPage] = useState<{ before: string; version: number }>();

  useEffect(() => {
    const controller = new AbortController();
    api.adminReturn(id, controller.signal, auditPage?.before).then((result) => {
      if (controller.signal.aborted) return;
      if (auditPage && result.version !== auditPage.version) {
        setNotice("This return changed. Review the latest case.");
        setAuditPage(undefined);
        return;
      }
      setDetail((previous) => auditPage && previous
        ? { ...result, events: [...previous.events, ...result.events] }
        : result);
      setLoading(false);
    }).catch((failure) => {
      if (controller.signal.aborted) return;
      setError(errorMessage(failure));
      setLoading(false);
    });
    return () => controller.abort();
  }, [id, version, auditPage]);

  function reload(message: string) {
    setNotice(message);
    setError("");
    setLoading(true);
    setAuditPage(undefined);
    setVersion((current) => current + 1);
    refreshQueue();
  }

  return <article className="panel stack" aria-label="Return details">
    {notice && <p className="callout" role="status">{notice}</p>}
    {error && <p className="callout" role="alert">{error} <button className="text-link" type="button" onClick={() => reload("")}>Reload case</button></p>}
    {loading && <p role="status">Loading return details…</p>}
    {detail && <>
      <h2>Return for {orderCode(detail.orderId)}</h2>
      <p>Order ID <span className="wrap-anywhere">{detail.orderId}</span></p>
      <p><ReturnStatusBadge value={detail.status} /> · Order total {formatCentavos(detail.orderTotalCents)}</p>
      {detail.items && <ReturnItems items={detail.items} />}
      {detail.items && <p>Preferred resolution · {returnResolutionLabel[detail.preferredResolution ?? "refund"]}</p>}
      <p className="whitespace-pre-wrap wrap-anywhere">{detail.reason}</p>
      {detail.details && <p className="whitespace-pre-wrap wrap-anywhere">{detail.details}</p>}
      {detail.rejectionReason && <p className="whitespace-pre-wrap wrap-anywhere">Rejection reason: {detail.rejectionReason}</p>}
      {detail.approvalReason && <p className="whitespace-pre-wrap wrap-anywhere"><strong>Approval reason</strong> · {detail.approvalReason}</p>}
      {detail.offeredAmountCents && <p>Offered refund <strong>{formatCentavos(detail.offeredAmountCents)}</strong> · Awaiting member acceptance</p>}
      {detail.refund && <section className="callout stack" aria-label="Refund record">
        <p>Approved refund <strong>{formatCentavos(detail.refund.approvedAmountCents)}</strong></p>
        {detail.refund.paidAmountCents && <p>Paid amount {formatCentavos(detail.refund.paidAmountCents)}</p>}
        {detail.refund.method && detail.refund.reference && detail.refund.paidAt &&
          <p className="wrap-anywhere">{paymentLabel({ method: detail.refund.method, reference: detail.refund.reference, paidAt: detail.refund.paidAt })}</p>}
        {detail.refund.reconciledAt && <p>Reconciled {timestamp(detail.refund.reconciledAt)}</p>}
      </section>}
      {detail.refund?.paidAt && <ReturnPaymentEvidence key={`payment-evidence-${detail.version}`} detail={detail} disabled={loading || Boolean(error)} reload={reload} />}
      {detail.replacement && <ReplacementDetails replacement={detail.replacement} />}
      <ReturnThread key={detail.id} id={detail.id} staff />
      {!error && <CaseAction key={`case-action-${detail.version}`} detail={detail} loading={loading} reload={reload} />}
      {!error && detail.status === "awaiting_replacement" && <ReplacementAction id={detail.id} version={detail.version} staff disabled={loading}
        onSaved={() => reload("Replacement issued.")} onConflict={reload} />}
      {!error && detail.status === "awaiting_replacement" && <RefundOfferAction key={detail.version} id={detail.id} version={detail.version} staff disabled={loading}
        onSaved={() => reload("Refund offered to the member.")} onConflict={reload} />}
      <section className="stack" aria-label="Return audit history">
        <h3>Audit history</h3>
        <ol className="stack">
          {detail.events.map((event) => <li key={event.version} className="callout">
            <p><strong>{auditLabel(event)}</strong></p>
            <p className="muted text-sm wrap-anywhere">{members.find(({ id }) => id === event.actorId)?.name ?? event.actorId} · {timestamp(event.occurredAt)}</p>
            <p className="whitespace-pre-wrap wrap-anywhere">{auditEvidence(event)}</p>
          </li>)}
        </ol>
        {detail.nextBeforeEvent && <div><button type="button" className="button secondary" disabled={loading || Boolean(error)}
          onClick={() => {
            if (detail.nextBeforeEvent) { setLoading(true); setAuditPage({ before: detail.nextBeforeEvent, version: detail.version }); }
          }}>Load older audit events</button></div>}
      </section>
    </>}
  </article>;
}

function auditLabel(event: ReturnEvent) {
  switch (event.action) {
    case "submit": return "Return requested";
    case "approve": return "Return approved";
    case "reject": return "Return rejected";
    case "record_payment": return "Refund payment recorded";
    case "correct_payment": return "Payment details corrected";
    case "reconcile": return "Refund reconciled";
    case "approve_replacement": return "Replacement approved";
    case "issue_replacement": return "Replacement issued";
    case "confirm_replacement": return "Replacement receipt confirmed";
    case "offer_refund": return "Refund offered";
    case "accept_refund_offer": return "Refund offer accepted";
    case "attach_payment_evidence": return "Private payment proof attached";
    case "share_payment_evidence": return "Redacted payment proof shared";
  }
}

function paymentLabel(payment: PaymentDetails) {
  return `${payment.method === "cash" ? "Cash" : "Transfer"} · ${payment.reference} · ${timestamp(payment.paidAt)}`;
}

function auditEvidence(event: ReturnEvent) {
  switch (event.action) {
    case "submit": return event.evidence.reason;
    case "approve": {
      const { approvedAmountCents, approvalReason } = event.evidence;
      const summary = `Return received · ${formatCentavos(approvedAmountCents)}`;
      return approvalReason ? `${summary}\n${approvalReason}` : summary;
    }
    case "reject": return event.evidence.rejectionReason;
    case "record_payment": return `${formatCentavos(event.evidence.amountCents)} · ${paymentLabel(event.evidence.payment)}`;
    case "correct_payment": return `${event.evidence.reason}\nPrevious: ${paymentLabel(event.evidence.before)}\nCorrected: ${paymentLabel(event.evidence.after)}`;
    case "reconcile": return `${formatCentavos(event.evidence.amountCents)} · ${event.evidence.reference}`;
    case "approve_replacement": return event.evidence.approvalReason ?? "Return received.";
    case "issue_replacement": {
      const { method, details, items } = event.evidence;
      return [replacementMethodLabel[method], details, ...items.map((item) => `${item.quantity} × ${item.name}`)]
        .filter(Boolean).join("\n");
    }
    case "confirm_replacement": return event.evidence.note ?? "";
    case "offer_refund":
    case "accept_refund_offer": return formatCentavos(event.evidence.amountCents);
    case "attach_payment_evidence":
    case "share_payment_evidence": return "";
  }
}

const actionLabels = {
  approve: "Approve return",
  reject: "Reject return",
  record: "Record refund payment",
  correct: "Save payment correction",
  reconcile: "Confirm reconciliation",
};

function CaseAction({ detail, loading, reload }: { detail: ReturnDetail; loading: boolean; reload: (message: string) => void }) {
  const [decision, setDecision] = useState<"approve" | "reject">("approve");
  const [review, setReview] = useState<"reconcile" | "correct">("reconcile");
  const replacing = detail.preferredResolution === "replacement";
  const mode = detail.status === "pending" ? decision :
    detail.status === "awaiting_payment" ? "record" :
      detail.status === "awaiting_reconciliation" ? review : undefined;
  const { submit, saving, retry, error, setError } = useReturnMutation<ReturnAction>(
    (requestId, action) => api.returnAction(detail.id, detail.version, requestId, action),
    () => reload("Return updated."),
    reload,
  );
  if (!mode) return null;

  function send(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (retry) { void submit(); return; }
    const values = new FormData(event.currentTarget);
    const field = (name: string) => String(values.get(name) ?? "").trim();
    if (mode === "approve") {
      if (!values.has("received")) { setError("Confirm that the returned items were received."); return; }
      const approvedItems = detail.items?.map(({ productId }) => ({ productId, quantity: Number(field(`approve-${productId}`)) }))
        .filter(({ quantity }) => quantity > 0);
      if (approvedItems?.length === 0) { setError("Approve at least one returned item or reject the case."); return; }
      const approvalReason = field("approvalReason");
      const partial = detail.items?.some(({ productId, requestedQuantity }) => Number(field(`approve-${productId}`)) < requestedQuantity);
      if (partial && !approvalReason) { setError("Explain to the member why some requested items were not approved."); return; }
      void submit({ path: "decision", body: {
        decision: replacing ? "approve_replacement" : "approve", receivedReturn: true, approvedItems, approvalReason,
      } });
      return;
    }
    if (mode === "reject") {
      void submit({ path: "decision", body: { decision: "reject", rejectionReason: field("reason") } });
      return;
    }
    const reference = field("reference");
    const amountCents = parsePesoAmount(field("amount"));
    if (mode !== "correct" && !amountCents) {
      setError("Enter a positive amount with up to two decimal places.");
      return;
    }
    if (mode === "reconcile" && amountCents) {
      void submit({ path: "reconciliation", body: { amountCents, reference } });
      return;
    }
    const paidAt = field("paidAt");
    if (!/(?:Z|[+-]\d\d:\d\d)$/.test(paidAt) || Number.isNaN(Date.parse(paidAt))) {
      setError("Enter a payment date and time with a UTC offset.");
      return;
    }
    const method = field("method") as PaymentDetails["method"];
    const payment = { reference, paidAt, method };
    if (mode === "correct") {
      void submit({ path: "payment/correct", body: { ...payment, reason: field("reason") } });
    } else if (amountCents) {
      void submit({ path: "payment", body: { ...payment, amountCents } });
    }
  }

  const disabled = loading || saving || retry;
  return <form className="stack" onSubmit={send} aria-label="Return action">
    {detail.status === "pending" && <div className="field">
      <label htmlFor="return-decision">Return decision</label>
      <select id="return-decision" value={decision} disabled={disabled} onChange={(event) => { setError(""); setDecision(event.target.value as typeof decision); }}>
        <option value="approve">{replacing ? "Approve replacement" : "Approve"}</option><option value="reject">Reject</option>
      </select>
    </div>}
    {detail.status === "awaiting_reconciliation" && <div className="field">
      <label htmlFor="refund-payment-action">Payment action</label>
      <select id="refund-payment-action" value={review} disabled={disabled} onChange={(event) => { setError(""); setReview(event.target.value as typeof review); }}>
        <option value="reconcile">Reconcile payment</option><option value="correct">Correct payment details</option>
      </select>
    </div>}
    <fieldset className="stack" disabled={disabled} key={mode}>
      {mode === "approve" && detail.items?.map((item) => <label className="field" key={item.productId}>
        Approved quantity for {item.name} (up to {item.requestedQuantity})
        <input type="number" name={`approve-${item.productId}`} min={0} max={item.requestedQuantity} step={1} defaultValue={item.requestedQuantity} required />
      </label>)}
      {mode === "approve" && <label><input type="checkbox" name="received" required /> Returned items physically received</label>}
      {mode === "approve" && detail.items && <label className="field">Approval reason (required for partial approval)
        <textarea name="approvalReason" maxLength={1000} rows={3} />
        <span className="muted text-sm">The member can read this reason in My Orders.</span>
      </label>}
      {(mode === "reject" || mode === "correct") && <label className="field">{mode === "reject" ? "Reason for rejection" : "Reason for correction"}
        <textarea name="reason" maxLength={1000} rows={3} required />
      </label>}
      {(mode === "record" || mode === "reconcile") && <label className="field">Amount paid (PHP)
        <input name="amount" inputMode="decimal" maxLength={22} required />
      </label>}
      {(mode === "record" || mode === "correct") && <div className="field">
        <label htmlFor="refund-payment-method">Payment method</label>
        <select id="refund-payment-method" name="method" defaultValue={mode === "correct" ? detail.refund?.method : ""} required>
          <option value="">Select a method</option><option value="cash">Cash</option><option value="transfer">Transfer</option>
        </select>
      </div>}
      {(mode === "record" || mode === "correct" || mode === "reconcile") && <label className="field">Receipt or transaction reference
        <input name="reference" defaultValue={mode === "correct" ? detail.refund?.reference : undefined} maxLength={120} required />
      </label>}
      {(mode === "record" || mode === "correct") && <div className="field">
        <label htmlFor="refund-paid-at">Payment date and time</label>
        <input id="refund-paid-at" name="paidAt" defaultValue={mode === "correct" ? detail.refund?.paidAt : undefined} placeholder="2026-12-13T10:30:00+08:00"
          aria-describedby="refund-paid-at-hint" required />
        <span id="refund-paid-at-hint" className="muted text-sm">Include the time zone offset, such as +08:00 for Philippine time.</span>
      </div>}
    </fieldset>
    {error && <p className="callout" role="alert">{error}</p>}
    <div><button className="button" disabled={loading || saving}>
      {saving ? "Saving…" : retry ? "Retry action" : mode === "approve" && replacing ? "Approve replacement" : actionLabels[mode]}
    </button></div>
  </form>;
}
