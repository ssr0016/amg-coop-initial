export const returnStatuses = ["pending", "rejected", "awaiting_payment", "awaiting_reconciliation", "reconciled"] as const;

export type ReturnStatus = typeof returnStatuses[number];
export type PaymentMethod = "cash" | "transfer";

export const returnStatusLabel: Record<ReturnStatus | "paid", string> = {
  pending: "Return pending",
  rejected: "Return rejected",
  awaiting_payment: "Refund awaiting payment",
  awaiting_reconciliation: "Awaiting reconciliation",
  reconciled: "Refund reconciled",
  paid: "Refund paid",
};

export type MemberReturn = {
  id: string; reason: string; details?: string; submittedAt: string;
  status: "pending" | "rejected" | "awaiting_payment" | "paid";
  rejectionReason?: string; approvedAmountCents?: string;
};

export type ReturnReceipt = {
  caseId: string; orderId: string; action: string; status: ReturnStatus; version: number; occurredAt: string;
};

export type ReturnQueueItem = {
  id: string; orderId: string; memberId: string; status: ReturnStatus; version: number; submittedAt: string;
};

export type ReturnQueue = { items: ReturnQueueItem[]; nextBefore: string | null };
export type PaymentDetails = { method: PaymentMethod; reference: string; paidAt: string };

type EventInfo = { version: number; actorId: string; status: ReturnStatus; occurredAt: string };
export type ReturnEvent = EventInfo & (
  | { action: "submit"; evidence: { reason: string } }
  | { action: "approve"; evidence: { receivedReturn: boolean; approvedAmountCents: string } }
  | { action: "reject"; evidence: { rejectionReason: string } }
  | { action: "record_payment"; evidence: { amountCents: string; payment: PaymentDetails } }
  | { action: "correct_payment"; evidence: { reason: string; before: PaymentDetails; after: PaymentDetails } }
  | { action: "reconcile"; evidence: { amountCents: string; reference: string } }
);

export type ReturnDetail = ReturnQueueItem & {
  reason: string; details?: string; rejectionReason?: string; orderTotalCents: string;
  refund?: Partial<PaymentDetails> & { approvedAmountCents: string; paidAmountCents?: string; reconciledAt?: string };
  events: ReturnEvent[]; nextBeforeEvent: string | null;
};

export type ReturnAction =
  | { path: "decision"; body: { decision: "approve"; receivedReturn: true } | { decision: "reject"; rejectionReason: string } }
  | { path: "payment"; body: PaymentDetails & { amountCents: string } }
  | { path: "payment/correct"; body: PaymentDetails & { reason: string } }
  | { path: "reconciliation"; body: { amountCents: string; reference: string } };

export function formatCentavos(value: string) {
  const cents = value.padStart(3, "0");
  const pesos = BigInt(cents.slice(0, -2)).toLocaleString("en-PH");
  return `₱${pesos}.${cents.slice(-2)}`;
}

export function parsePesoAmount(input: string) {
  const value = input.trim();
  if (!/^\d+(\.\d{1,2})?$/.test(value) || value.length > 22) return undefined;
  const [pesos, fraction = ""] = value.split(".");
  const cents = BigInt(pesos + fraction.padEnd(2, "0"));
  return cents > BigInt(0) && cents <= BigInt("9223372036854775807") ? cents.toString() : undefined;
}
