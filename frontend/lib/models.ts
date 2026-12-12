import type { MemberReturn } from "./returns";

export type User = {
  id: string; name: string; email: string; memberId: string; contact: string;
  role: "admin" | "member"; status: "pending" | "approved" | "rejected";
};

export const productCategories = [
  "Food Products", "Household Products", "School Supplies", "Office Supplies", "Essentials", "Souvenirs",
] as const;

export type Product = {
  id: string; name: string; description: string; price: number; stock: number;
  category: string; image: string; image_url?: string; unit: string;
};

export type AdminProduct = Product & { active: boolean };
export type ProductInput = Pick<Product, "name" | "description" | "category" | "image" | "unit"> & { price: string };
export type StockAdjustmentInput = { requestId: string; delta: number; reason: string };
export type StockAdjustment = {
  id: string; productId: string; actorId: string; delta: number;
  resultingStock: number; reason: string; createdAt: string;
};
export type StockHistory = { items: StockAdjustment[]; nextBefore: string | null };

export const statuses = ["pending_payment", "confirmed", "processing", "shipped", "paid", "completed", "return_requested", "cancelled"] as const;
export type OrderStatus = typeof statuses[number];
export const statusLabel: Record<OrderStatus, string> = {
  pending_payment: "Pending payment", confirmed: "Confirmed", processing: "Processing", shipped: "Shipped", paid: "Paid",
  completed: "Completed", return_requested: "Return Requested", cancelled: "Cancelled",
};
export const nextStatuses: Record<OrderStatus, OrderStatus[]> = {
  pending_payment: ["confirmed", "cancelled"],
  confirmed: ["paid", "cancelled"],
  processing: ["shipped", "cancelled"],
  shipped: ["completed"],
  paid: ["completed"],
  completed: [],
  return_requested: ["completed"],
  cancelled: [],
};

export const returnReasons = ["Damaged item", "Wrong item received", "Missing item"] as const;
export const preferredResolutionLabels = {
  replacement: "Replacement (Palitan)",
  refund: "Refund (Ibalik ang pera)",
};
export const resolutionLabels = { refunded: "Refunded", replaced: "Replaced" } as const;
export const returnDetailsMaxLength = 1000;
export const returnPhotoMaxBytes = 512 * 1024;
export const returnPhotoTypes = ["image/jpeg", "image/png", "image/webp", "image/gif"];

export type OrderItem = { productId: string; name: string; price: number; quantity: number; category?: string };
export type Order = {
  id: string; userId: string; createdAt: string; items: OrderItem[]; total: number;
  paymentMethod: "cod"; address?: string; status: OrderStatus; payment_reference: string; admin_notes: string;
  trackingReference?: string;
  cashCollectedAt?: string;
  canRequestReturn?: boolean;
  returnDeadline?: string;
  returnCase?: MemberReturn;
  paymentAccount?: PaymentAccount;
  returnRequest?: {
    reason: typeof returnReasons[number]; details: string; photo?: string;
    preferredResolution?: keyof typeof preferredResolutionLabels;
    adminMessage?: string;
    previousStatus?: "paid" | "completed"; revision?: string;
  };
  returnResolution?: { note: string; photo?: string };
  refund_note?: string;
  refund_proof?: string;
};
export function getOrderResolution(order: Order): keyof typeof resolutionLabels | undefined {
  // Resolved orders retain the request. Withdrawn requests are cleared.
  if (order.status === "cancelled" && (order.returnRequest || order.refund_note || order.refund_proof)) return "refunded";
  if (order.status === "completed" && (order.returnRequest || order.returnResolution)) return "replaced";
}
export const canSubmitPaymentReference = (order: Order) =>
  order.paymentMethod === "cod" && (order.status === "pending_payment" || order.status === "confirmed");
export const canRequestReturn = ({ status, returnRequest }: Order) =>
  !returnRequest && (status === "paid" || status === "completed");

export type PaymentAccount = {
  id: string;
  type: "gcash" | "bank";
  accountName: string;
  accountNumber: string;
  bankName?: string;
};
export type PaymentMethod = PaymentAccount & { qrCode?: string };
export type Settings = { paymentInstructions: string; paymentMethods: PaymentMethod[] };
export const paymentTypeLabel = ({ type, bankName }: PaymentAccount) =>
  type === "gcash" ? "GCash" : bankName ? `Bank (${bankName})` : "Bank";
export const paymentQrMaxBytes = 1024 * 1024;
export const paymentQrTypes = ["image/png", "image/jpeg", "image/webp", "image/gif"];
export type Cart = Record<string, number>;
export type Store = {
  catalogVersion?: 2;
  products: Product[]; orders: Order[]; carts: Record<string, Cart>;
  settings: Settings;
};
export const money = (value: number) => new Intl.NumberFormat("en-PH", {
  style: "currency", currency: "PHP", currencyDisplay: "narrowSymbol",
}).format(value);
export const orderTotal = (items: OrderItem[]) =>
  items.reduce((sum, item) => sum + Math.round(item.price * 100) * item.quantity, 0) / 100;

export type MarketCart = {
  revision: number;
  totalCents: number | null;
  items: { product: Product; quantity: number; available: boolean }[];
};
export type CartChange = number | "add";
export type CheckoutInput = { revision: number; totalCents: number; address: string };
