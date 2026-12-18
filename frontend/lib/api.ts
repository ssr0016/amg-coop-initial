import type {
  AdminProduct, CartChange, CheckoutInput, MarketCart, Order, Product, ProductInput, StockAdjustment, StockAdjustmentInput, StockHistory, User,
} from "./models";
import type { ReplacementConfirmation, ReturnAction, ReturnDetail, ReturnMessageInput, ReturnMessages, ReturnQueue, ReturnReceipt, ReturnStatus, ReturnSubmission } from "./returns";
import type { OrderReceipt } from "./receipts";

export class MarketAPIError extends Error {
  constructor(readonly status: number, message: string) {
    super(message);
  }
}

async function request<T>(path: string, options: RequestInit = {}): Promise<T> {
  const response = await fetch(`/api/${path}`, {
    ...options,
    cache: "no-store",
    headers: options.body ? { "Content-Type": "application/json" } : undefined,
  });
  if (!response.ok) {
    const body = await response.json().catch(() => undefined) as { error?: string } | undefined;
    throw new MarketAPIError(response.status, body?.error ?? "The market is temporarily unavailable.");
  }
  if (response.status === 204) return undefined as T;
  return response.json() as Promise<T>;
}

const post = <T,>(path: string, input?: object) =>
  request<T>(path, { method: "POST", body: input ? JSON.stringify(input) : undefined });

async function orders(path: string, signal: AbortSignal) {
  const rows = await request<Omit<Order, "payment_reference" | "admin_notes">[]>(path, { signal });
  return rows.map((order) => ({ ...order, payment_reference: "", admin_notes: "" }));
}

const adminProductPath = (id: string) => `admin/products/${encodeURIComponent(id)}`;

export const api = {
  cart: (signal?: AbortSignal) => request<MarketCart>("cart", { signal }),
  updateCart: (id: string, change: CartChange) => request<MarketCart>(`cart/${encodeURIComponent(id)}`, {
    method: "PATCH", body: JSON.stringify(change === "add" ? { add: true } : { quantity: change }),
  }),
  checkout: (input: CheckoutInput) => post<{ id: string }>("checkout", input),
  orders: (signal: AbortSignal) => orders("orders", signal),
  orderReceipt: (id: string, signal: AbortSignal) =>
    request<OrderReceipt>(`orders/${encodeURIComponent(id)}/receipt`, { signal }),
  adminOrders: (signal: AbortSignal) => orders("admin/orders", signal),
  operationalSettings: (signal: AbortSignal) => request<{ paymentMethod: "cod"; currency: "PHP"; returnWindow: string; returnsEnabled: boolean }>("admin/settings", { signal }),
  submitReturn: (orderId: string, input: ReturnSubmission & { requestId: string }) =>
    post<ReturnReceipt>(`orders/${encodeURIComponent(orderId)}/return`, input),
  adminReturns: (status: ReturnStatus | "", signal: AbortSignal, before?: string) => {
    const query = new URLSearchParams();
    if (status) query.set("status", status);
    if (before) query.set("before", before);
    return request<ReturnQueue>(`admin/returns?${query}`, { signal });
  },
  adminReturn: (id: string, signal: AbortSignal, beforeEvent?: string) =>
    request<ReturnDetail>(`admin/returns/${encodeURIComponent(id)}${beforeEvent ? `?beforeEvent=${encodeURIComponent(beforeEvent)}` : ""}`, { signal }),
  returnAction: (id: string, expectedVersion: number, requestId: string, action: ReturnAction) =>
    post<ReturnReceipt>(`admin/returns/${encodeURIComponent(id)}/${action.path}`, { ...action.body, expectedVersion, requestId }),
  confirmReplacement: (id: string, expectedVersion: number, requestId: string, input: ReplacementConfirmation) =>
    post<ReturnReceipt>(`returns/${encodeURIComponent(id)}/replacement/confirmation`, { ...input, expectedVersion, requestId }),
  acceptRefundOffer: (id: string, expectedVersion: number, requestId: string) =>
    post<ReturnReceipt>(`returns/${encodeURIComponent(id)}/refund-offer/acceptance`, { expectedVersion, requestId }),
  returnMessages: (path: string, signal: AbortSignal, before?: string) =>
    request<ReturnMessages>(`${path}${before ? `?before=${encodeURIComponent(before)}` : ""}`, { signal }),
  postReturnMessage: (path: string, input: ReturnMessageInput & { requestId: string }) =>
    post<{ id: string }>(path, input),
  fulfill: (id: string, input: { status: Order["status"]; expectedStatus: Order["status"]; trackingReference?: string; cashCollected?: boolean }) =>
    request<void>(`admin/orders/${encodeURIComponent(id)}`, { method: "PATCH", body: JSON.stringify(input) }),
  cancelOrder: (id: string) => request<void>(`orders/${encodeURIComponent(id)}/cancel`, { method: "PATCH" }),
  register: (input: Pick<User, "name" | "email" | "memberId" | "contact"> & { password: string }) =>
    post<{ status: "pending"; message: string }>("auth/register", input),
  login: (email: string, password: string) => post<User>("auth/login", { email, password }),
  requestPasswordReset: (email: string) => post<{ message: string }>("auth/password-reset/request", { email }),
  resetPassword: (token: string, password: string) => post<void>("auth/password-reset/confirm", { token, password }),
  logout: () => post<void>("auth/logout"),
  session: async (signal: AbortSignal) => {
    try {
      return await request<User>("auth/me", { signal });
    } catch (error) {
      if (error instanceof MarketAPIError && error.status === 401) return null;
      throw error;
    }
  },
  members: (signal: AbortSignal) => request<User[]>("admin/members", { signal }),
  review: (id: string, status: "approved" | "rejected") => request<User>(`admin/members/${encodeURIComponent(id)}`, {
    method: "PATCH", body: JSON.stringify({ status }),
  }),
  adminProducts: (signal?: AbortSignal) => request<AdminProduct[]>("admin/products", { signal }),
  createProduct: (input: ProductInput) => post<AdminProduct>("admin/products", input),
  editProduct: (id: string, input: ProductInput) => request<AdminProduct>(adminProductPath(id), {
    method: "PATCH", body: JSON.stringify(input),
  }),
  setProductAvailability: (id: string, active: boolean) => request<AdminProduct>(`${adminProductPath(id)}/availability`, {
    method: "PUT", body: JSON.stringify({ active }),
  }),
  adjustStock: (id: string, input: StockAdjustmentInput) =>
    post<StockAdjustment>(`${adminProductPath(id)}/stock-adjustments`, input),
  stockHistory: (id: string, signal: AbortSignal, before?: string) =>
    request<StockHistory>(`${adminProductPath(id)}/stock-adjustments${before ? `?before=${encodeURIComponent(before)}` : ""}`, { signal }),
  products: (signal: AbortSignal) => request<Product[]>("products", { signal }),
  product: async (id: string, signal: AbortSignal) => {
    try {
      return await request<Product>(`products/${encodeURIComponent(id)}`, { signal });
    } catch (error) {
      if (error instanceof MarketAPIError && error.status === 404) return null;
      throw error;
    }
  },
};

export function errorMessage(error: unknown) {
  return error instanceof MarketAPIError ? error.message : "The market is temporarily unavailable. Please try again.";
}
