export type OrderReceipt = {
  orderId: string;
  seller: string;
  buyer: string;
  orderedAt: string;
  paidAt: string;
  paymentMethod: "cod";
  totalCents: string;
  items: { name: string; quantity: number; unitCents: string; lineCents: string }[];
  refund?: { paidAt: string; amountCents: string };
};

export const orderCode = (id: string) => `AMG-${id.slice(0, 8).toUpperCase()}`;

export function receiptDate(value: string) {
  return new Intl.DateTimeFormat("en-PH", {
    dateStyle: "medium", timeStyle: "short", timeZone: "Asia/Manila",
  }).format(new Date(value));
}

export const receiptPaymentMethod = { cod: "Cash on delivery" } as const;
