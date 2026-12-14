export const returnStatuses = [
  "pending", "rejected", "awaiting_payment", "awaiting_reconciliation", "reconciled",
  "awaiting_replacement", "replacement_issued", "replacement_received", "refund_offered",
] as const;

export type ReturnStatus = typeof returnStatuses[number];
export type PaymentMethod = "cash" | "transfer";
export type ReturnItemQuantity = { productId: string; quantity: number };
export type ReturnItem = {
  productId: string;
  name: string;
  unitCents: string;
  requestedQuantity: number;
  approvedQuantity?: number;
};
export type ReturnResolution = "refund" | "replacement";
export const returnResolutionLabel: Record<ReturnResolution, string> = { refund: "Refund", replacement: "Replacement" };
export type ReturnSubmission = {
  reason: string; details: string; items: ReturnItemQuantity[]; preferredResolution: ReturnResolution; photo?: string;
};
export type ReplacementMethod = "delivery" | "pickup";
export const replacementMethodLabel: Record<ReplacementMethod, string> = { delivery: "Delivery", pickup: "Pickup" };
export type ReplacementIssue = { method: ReplacementMethod; details: string; photo?: string };
export type ReplacementConfirmation = { received: true; note: string; photo?: string };
export type Replacement = { method: ReplacementMethod; details?: string; issuedAt: string; receivedAt?: string; note?: string };

export type ReturnMessageKind = "message" | "pickup" | "drop_off";
export type ReturnMessageInput = { body: string; kind: ReturnMessageKind; photo?: string };
export type ReturnMessage = {
  id: string; sender: string; senderRole: "member" | "staff"; kind: ReturnMessageKind;
  body: string; hasPhoto: boolean; sentAt: string;
};
export type ReturnMessages = { messages: ReturnMessage[]; nextBefore: string | null };

export const returnStatusLabel: Record<ReturnStatus | "paid", string> = {
  pending: "Return pending",
  rejected: "Return rejected",
  awaiting_payment: "Refund awaiting payment",
  awaiting_reconciliation: "Awaiting reconciliation",
  reconciled: "Refund reconciled",
  awaiting_replacement: "Replacement approved",
  replacement_issued: "Replacement issued",
  replacement_received: "Replacement received",
  refund_offered: "Refund offered",
  paid: "Refund paid",
};

type ResolutionDetails = { preferredResolution?: ReturnResolution; replacement?: Replacement; offeredAmountCents?: string };

export type MemberReturn = ResolutionDetails & {
  id: string; reason: string; details?: string; submittedAt: string;
  version: number;
  status: Exclude<ReturnStatus, "awaiting_reconciliation" | "reconciled"> | "paid";
  rejectionReason?: string; approvalReason?: string; approvedAmountCents?: string; items?: ReturnItem[];
  hasSharedPaymentEvidence?: boolean;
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
  | { action: "approve"; evidence: { receivedReturn: boolean; approvedAmountCents: string; approvalReason?: string } }
  | { action: "reject"; evidence: { rejectionReason: string } }
  | { action: "record_payment"; evidence: { amountCents: string; payment: PaymentDetails } }
  | { action: "correct_payment"; evidence: { reason: string; before: PaymentDetails; after: PaymentDetails } }
  | { action: "reconcile"; evidence: { amountCents: string; reference: string } }
  | { action: "approve_replacement"; evidence: { approvalReason?: string } }
  | { action: "issue_replacement"; evidence: { method: ReplacementMethod; details?: string; items: { name: string; quantity: number }[] } }
  | { action: "confirm_replacement"; evidence: { note?: string } }
  | { action: "offer_refund" | "accept_refund_offer"; evidence: { amountCents: string } }
  | { action: "attach_payment_evidence" | "share_payment_evidence"; evidence: Record<string, never> }
);

export type ReturnDetail = ReturnQueueItem & ResolutionDetails & {
  reason: string; details?: string; rejectionReason?: string; approvalReason?: string; orderTotalCents: string; items?: ReturnItem[];
  refund?: Partial<PaymentDetails> & { approvedAmountCents: string; paidAmountCents?: string; reconciledAt?: string };
  hasPaymentEvidence?: boolean; hasSharedPaymentEvidence?: boolean;
  events: ReturnEvent[]; nextBeforeEvent: string | null;
};

export type ReturnAction =
  | { path: "decision"; body: { decision: "approve" | "approve_replacement"; receivedReturn: true; approvedItems?: ReturnItemQuantity[]; approvalReason?: string } | { decision: "reject"; rejectionReason: string } }
  | { path: "payment"; body: PaymentDetails & { amountCents: string } }
  | { path: "payment/correct"; body: PaymentDetails & { reason: string } }
  | { path: "reconciliation"; body: { amountCents: string; reference: string } }
  | { path: "replacement"; body: ReplacementIssue }
  | { path: "payment-evidence/original"; body: { photo: string } }
  | { path: "payment-evidence/shared"; body: { photo: string; redactionConfirmed: true } }
  | { path: "refund-offer"; body: Record<string, never> };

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
