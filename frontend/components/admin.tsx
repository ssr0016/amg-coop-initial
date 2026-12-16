"use client";

import Link from "next/link";
import { useEffect, useRef, useState, type ChangeEvent, type FormEvent } from "react";
import { ClipboardList, LayoutDashboard, Package, Settings as SettingsIcon, Users, Plus } from "lucide-react";
import { api, errorMessage, MarketAPIError } from "../lib/api";
import { downloadCsv } from "../lib/csv";
import {
  canSubmitPaymentReference, money, nextStatuses, paymentQrMaxBytes, paymentQrTypes, paymentTypeLabel, statuses, statusLabel,
  getOrderResolution, preferredResolutionLabels, resolutionLabels, returnDetailsMaxLength, returnPhotoMaxBytes, returnPhotoTypes,
  type AdminProduct, type Order, type OrderStatus, type PaymentMethod, type Settings, type Store, type User,
} from "../lib/models";
import { completeOrder, requestItemReturn, savePaymentSettings, updateOrder } from "../lib/storage";
import { Empty, OrderResolution, OrderStatusBadges, PendingLabel, useAction, usePendingAction } from "./shared";
import { Products } from "./admin-products";
import { AdminReturns } from "./admin-returns";
import { Analytics } from "./analytics";
import { orderCode, orderDate, OrderLines } from "./shop";

const tabs = [
  ["/admin", "Overview", LayoutDashboard], ["/admin/members", "Members", Users],
  ["/admin/products", "Products", Package], ["/admin/orders", "Orders", ClipboardList],
  ["/admin/settings", "Settings", SettingsIcon],
] as const;
const pages: Record<string, string> = {
  admin: "Dashboard", "admin/members": "Members", "admin/products": "Products",
  "admin/orders": "Orders", "admin/settings": "Settings",
};
const exportMessage = "Export successful! File downloaded.";

type SalesPeriod = "all" | "month" | "week";
const manilaOffsetMs = 8 * 60 * 60 * 1000;

function salesInPeriod(orders: Order[], period: SalesPeriod) {
  const sales = orders.filter(({ status }) => status === "paid" || status === "completed" || status === "return_requested");
  if (period === "all") return sales;

  const now = Date.now();
  // Use UTC setters on Manila's local date so the browser's time zone cannot shift the boundary.
  const start = new Date(now + manilaOffsetMs);
  start.setUTCHours(0, 0, 0, 0);
  const daysSinceMonday = (start.getUTCDay() + 6) % 7;
  start.setUTCDate(period === "month" ? 1 : start.getUTCDate() - daysSinceMonday);
  const from = start.getTime() - manilaOffsetMs;
  return sales.filter(({ createdAt }) => {
    const created = Date.parse(createdAt);
    return created >= from && created <= now;
  });
}

export function Admin({ path, store, userID }: { path: string; store: Store; userID: string }) {
  const [products, setProducts] = useState<AdminProduct[]>();
  useEffect(() => {
    if (path !== "admin") return;
    const controller = new AbortController();
    api.adminProducts(controller.signal).then((items) => {
      if (!controller.signal.aborted) setProducts(items);
    }).catch(() => {
      if (!controller.signal.aborted) setProducts(undefined);
    });
    return () => controller.abort();
  }, [path]);
  const [ordersView, setOrdersView] = useState<"fulfillment" | "returns">("fulfillment");
  const [orders, setOrders] = useState<Order[]>();
  const [ordersError, setOrdersError] = useState("");
  const [ordersVersion, setOrdersVersion] = useState(0);
  useEffect(() => {
    if (path !== "admin/orders" && path !== "admin") return;
    const controller = new AbortController();
    api.adminOrders(controller.signal).then((result) => {
      if (controller.signal.aborted) return;
      setOrders(result);
      setOrdersError("");
    }).catch((error) => {
      if (!controller.signal.aborted) setOrdersError(errorMessage(error));
    });
    return () => controller.abort();
  }, [path, ordersVersion]);
  const [members, setMembers] = useState<User[]>();
  const [memberError, setMemberError] = useState("");
  useEffect(() => {
    const controller = new AbortController();
    api.members(controller.signal).then(setMembers).catch((error) => {
      if (!controller.signal.aborted) setMemberError(errorMessage(error));
    });
    return () => controller.abort();
  }, []);
  function replaceMember(member: User) {
    setMembers((list) => list?.map((item) => item.id === member.id ? member : item));
  }
  const [period, setPeriod] = useState<SalesPeriod>("all");
  const salesOrders = salesInPeriod(orders ?? [], period);
  const revenue = salesOrders
    .reduce((sum, order) => sum + Math.round(order.total * 100), 0) / 100;
  const pending = members?.filter((user) => user.status === "pending").length;
  return <section className="wrap admin-wrap grid grid-cols-1 lg:grid-cols-[180px_minmax(0,1fr)]">
    <aside><p className="product-category admin-menu-label">MARKET ADMIN</p>
      <nav aria-label="Admin navigation" className="admin-nav lg:flex-col">{tabs.map(([href, label, Icon]) =>
        <Link key={href} href={href} aria-current={href === `/${path}` ? "page" : undefined}><Icon size={18} aria-hidden />{label}</Link>)}</nav>
    </aside>
    <div className="admin-content">
      <h1>{pages[path]}</h1>
      {path === "admin" && <>
        <p className="muted mt-2">Track cooperative orders, payments, and member approvals.</p>
        <div className="field mt-4 sm:max-w-xs">
          <label htmlFor="sales-period">Sales period</label>
          <select id="sales-period" value={period} onChange={(event) => setPeriod(event.target.value as SalesPeriod)}>
            <option value="all">All Time</option>
            <option value="month">This Month</option>
            <option value="week">This Week</option>
          </select>
        </div>
        <div className="metrics grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
          <div className="panel"><p>Total Revenue</p><strong>{money(revenue)}</strong></div>
          <div className="panel"><p>Pending Orders</p><strong>{orders?.filter((order) => ["pending_payment", "confirmed", "processing", "shipped"].includes(order.status)).length ?? "—"}</strong></div>
          <div className="panel"><p>Total Approved Members</p><strong>{members?.filter((user) => user.status === "approved").length ?? "—"}</strong></div>
          <div className="panel"><p>Low Stock Alerts</p><strong>{products?.filter((product) => product.active && product.stock < 5).length ?? "—"}</strong></div>
        </div>
        <Analytics orders={orders ?? []} salesOrders={salesOrders} products={products ?? []} />
        <div className="panel stack"><h2>Member approvals</h2><p className="muted">{memberError || (pending === undefined ? "Loading applications…" : pending ? `${pending} ${pending === 1 ? "application is" : "applications are"} waiting for review.` : "No pending members.")}</p><div><Link href="/admin/members" className="text-link">Review members</Link></div></div>
      </>}
      {path === "admin/members" && (memberError ? <p className="callout" role="alert">{memberError}</p> :
        members ? <Members members={members} onReview={replaceMember} /> : <p role="status">Loading member applications…</p>)}
      {path === "admin/products" && <Products key={userID} userID={userID} />}
      {ordersError && (path === "admin" || (path === "admin/orders" && ordersView === "fulfillment")) && <p role="alert" className="callout">{ordersError}</p>}
      {path === "admin/orders" && <>
        <div className="row-actions mt-4" role="group" aria-label="Order views">
          <button type="button" className="button secondary" aria-pressed={ordersView === "fulfillment"}
            onClick={() => setOrdersView("fulfillment")}>Fulfillment</button>
          <button type="button" className="button secondary" aria-pressed={ordersView === "returns"}
            onClick={() => setOrdersView("returns")}>Returns</button>
        </div>
        {ordersView === "returns" ? <AdminReturns members={members ?? []} /> : !ordersError && (orders
          ? <Orders orders={orders} members={members ?? []} refresh={() => setOrdersVersion((version) => version + 1)} />
          : <p role="status">Loading orders…</p>)}
      </>}
      {path === "admin/settings" && <PaymentSettings settings={store.settings} />}
    </div>
  </section>;
}

function Members({ members, onReview }: { members: User[]; onReview: (member: User) => void }) {
  const act = useAction();
  return <div className="stack mt-6">
    <div><button type="button" className="button secondary w-full sm:w-auto" onClick={() => act(() => downloadCsv("members.csv",
      ["Member ID", "Name", "Email", "Contact", "Status"],
      members.map((user) => [user.memberId, user.name, user.email, user.contact, user.status])), exportMessage)}>
      Export Members (CSV)
    </button></div>
    {!members.some((user) => user.status === "pending") && <p className="callout">No pending members.</p>}
    {[...members].sort((a, b) => Number(b.status === "pending") - Number(a.status === "pending")).map((user) =>
      <MemberRow key={user.id} user={user} onReview={onReview} />)}
  </div>;
}

function MemberRow({ user, onReview }: { user: User; onReview: (member: User) => void }) {
  const [pending, setPending] = useState<"approved" | "rejected">();
  const [error, setError] = useState("");
  async function review(status: "approved" | "rejected") {
    setPending(status);
    setError("");
    try {
      onReview(await api.review(user.id, status));
    } catch (error) {
      setError(errorMessage(error));
    } finally {
      setPending(undefined);
    }
  }
  return <article className="panel row">
    <div><h2>{user.name}</h2><p className="muted text-sm break-all">{user.email}</p><p className="muted text-sm">{user.memberId} · {user.contact}</p></div>
    <div className="row-actions">
      <span className={`status member-${user.status}`}>{user.status[0].toUpperCase() + user.status.slice(1)}</span>
      {user.status === "pending" && <>
        <button type="button" className="button secondary" disabled={Boolean(pending)}
          onClick={() => review("rejected")}>
          {pending === "rejected" ? <PendingLabel>Processing...</PendingLabel> : "Reject"}
        </button>
        <button type="button" className="button" disabled={Boolean(pending)}
          onClick={() => review("approved")}>
          {pending === "approved" ? <PendingLabel>Approving...</PendingLabel> : "Approve"}
        </button>
      </>}
    </div>
    {error && <p className="callout" role="alert">{error}</p>}
  </article>;
}

function Orders({ orders, members, refresh }: { orders: Order[]; members: User[]; refresh: () => void }) {
  const act = useAction();
  const { pending, run } = usePendingAction();
  const [filter, setFilter] = useState("");
  const [selected, setSelected] = useState<string>();
  const statusFilter = useRef<HTMLSelectElement>(null);
  const shown = orders.filter((order) => !filter || order.status === filter || getOrderResolution(order) === filter);
  return <div className="stack mt-6">
    <div><button type="button" className="button secondary w-full sm:w-auto" onClick={() => act(() => downloadCsv("orders.csv",
      ["Order ID", "Date", "Member Name", "Total", "Status", "Payment Ref"],
      orders.map((order) => [order.id, order.createdAt,
        members.find((user) => user.id === order.userId)?.name, order.total, order.status, order.payment_reference])), exportMessage)}>
      Export Orders (CSV)
    </button></div>
    <div className="field sm:max-w-xs"><label htmlFor="status-filter">Filter by status</label><select ref={statusFilter} id="status-filter" value={filter} onChange={(event) => { setFilter(event.target.value); setSelected(undefined); }}>
      <option value="">All statuses</option>{statuses.map((item) => <option key={item} value={item}>{statusLabel[item]}</option>)}
      {Object.entries(resolutionLabels).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
    </select></div>
    {shown.length ? shown.map((order) => {
      const member = members.find((user) => user.id === order.userId);
      const completionKey = `complete:${order.id}`;
      const paymentKey = `pay:${order.id}`;
      const returnRequestKey = `request-return:${order.id}`;
      const resolutionKey = `resolve:${order.id}`;
      return <article className="panel stack" key={order.id}>
        <div className="row">
          <div><h2>{orderCode(order.id)}</h2><p className="muted text-sm">{member?.name ?? "Member"} · {orderDate(order.createdAt)}</p><p>{money(order.total)}</p></div>
          <div className="row-actions">
            <OrderStatusBadges order={order} />
            <button type="button" className="button secondary" aria-expanded={selected === order.id}
              onClick={() => setSelected(selected === order.id ? undefined : order.id)}>{selected === order.id ? "Hide order" : "View order"}</button>
            {order.status === "paid" && <button type="button" className="button" disabled={Boolean(pending)}
              onClick={() => run(() => completeOrder(order.id), "Order marked as completed.", completionKey)}>
              {pending === completionKey ? <PendingLabel>Completing...</PendingLabel> : "Mark as Completed"}
            </button>}
          </div>
        </div>
        {selected === order.id && order.address && <div className="stack">
          <OrderLines order={order} />
          <div><h3 className="font-bold">Delivery address</h3><p className="whitespace-pre-wrap wrap-anywhere">{order.address}</p></div>
          <p>Cash on delivery{member?.contact && ` · ${member.contact}`}</p>
          {order.trackingReference && <div><h3 className="font-bold">Tracking reference</h3><p className="wrap-anywhere">{order.trackingReference}</p></div>}
          {order.cashCollectedAt && <p>Cash collected on {orderDate(order.cashCollectedAt)}.</p>}
          <FulfillmentActions key={`${order.id}-${order.status}`} order={order} refresh={refresh} />
        </div>}
        {selected === order.id && !order.address && <OrderForm key={`${order.id}-${order.status}`} order={order} contact={member?.contact}
          saving={pending === order.id} markingPaid={pending === paymentKey} resolving={pending === resolutionKey}
          requestingReturn={pending === returnRequestKey} disabled={Boolean(pending)}
          onRequestReturn={(message) => run(() => requestItemReturn(order, message), "Return message sent to the member.", returnRequestKey)}
          onSave={(status, reference, notes, resolution, receivedReturn) => {
            const resolving = order.status === "return_requested" && status !== order.status;
            const message = resolving
              ? status === "cancelled" ? "Refund confirmed and stock restored." : "Replacement marked as completed."
              : "Order updated.";
            run(() => {
              updateOrder(order, { status, payment_reference: reference, admin_notes: notes }, resolution, receivedReturn);
              if (resolving) statusFilter.current?.focus({ preventScroll: true });
            }, message, resolving ? resolutionKey : order.id);
          }} onMarkPaid={() => run(() => updateOrder(order, { status: "paid" }), "Order marked as paid.", paymentKey)} />}
      </article>;
    }) : <Empty>{filter ? "No orders match this status." : "No orders have been placed yet."}</Empty>}
  </div>;
}

function FulfillmentActions({ order, refresh }: { order: Order; refresh: () => void }) {
  const act = useAction();
  const [tracking, setTracking] = useState("");
  const [cashCollected, setCashCollected] = useState(false);
  const [confirmCancel, setConfirmCancel] = useState(false);
  const [saving, setSaving] = useState(false);
  const busy = useRef(false);
  const canCancel = order.status === "confirmed" || order.status === "processing";

  async function advance(status: OrderStatus) {
    if (busy.current) return;
    busy.current = true;
    setSaving(true);
    try {
      await api.fulfill(order.id, {
        status,
        expectedStatus: order.status,
        trackingReference: status === "shipped" ? tracking : undefined,
        cashCollected: status === "completed" ? cashCollected : undefined,
      });
      act(() => {}, "Order updated.");
      refresh();
    } catch (error) {
      act(() => { throw new Error(errorMessage(error)); });
      if (error instanceof MarketAPIError && error.status === 409) refresh();
    } finally {
      busy.current = false;
      setSaving(false);
    }
  }

  return <div className="stack">
    {order.status === "processing" && <div className="field">
      <label htmlFor={`tracking-${order.id}`}>Tracking reference</label>
      <input id={`tracking-${order.id}`} maxLength={120} value={tracking} onChange={(event) => setTracking(event.target.value)} disabled={saving} />
    </div>}
    {order.status === "shipped" && <label className="flex items-center gap-2">
      <input type="checkbox" checked={cashCollected} onChange={(event) => setCashCollected(event.target.checked)} disabled={saving} />
      Order delivered and cash collected
    </label>}
    <div className="row-actions">
      {order.status === "confirmed" && <button type="button" className="button" disabled={saving}
        onClick={() => void advance("processing")}>Start processing</button>}
      {order.status === "processing" && <button type="button" className="button" disabled={saving || !tracking.trim()}
        onClick={() => void advance("shipped")}>Mark shipped</button>}
      {order.status === "shipped" && <button type="button" className="button" disabled={saving || !cashCollected}
        onClick={() => void advance("completed")}>Complete delivery</button>}
      {canCancel && !confirmCancel && <button type="button" className="button secondary" disabled={saving}
        onClick={() => setConfirmCancel(true)}>Cancel order</button>}
      {canCancel && confirmCancel && <>
        <button type="button" className="button danger" disabled={saving} onClick={() => void advance("cancelled")}>Confirm cancellation</button>
        <button type="button" className="button secondary" disabled={saving} onClick={() => setConfirmCancel(false)}>Keep order</button>
      </>}
      {saving && <span role="status"><PendingLabel>Updating order…</PendingLabel></span>}
    </div>
  </div>;
}

function OrderForm({ order, contact, saving, markingPaid, requestingReturn, resolving, disabled, onRequestReturn, onSave, onMarkPaid }: {
  order: Order; contact?: string; saving: boolean; markingPaid: boolean; resolving: boolean; disabled: boolean;
  requestingReturn: boolean;
  onRequestReturn: (message: string) => void;
  onSave: (status: OrderStatus, reference: string, notes: string, resolution?: Order["returnResolution"], receivedReturn?: boolean) => void;
  onMarkPaid: () => void;
}) {
  const hasOpenReturn = order.status === "return_requested";
  const preferredResolution = order.returnRequest?.preferredResolution;
  const resolutionDialog = useRef<HTMLDialogElement>(null);
  const confirmResolution = useRef<(status: "cancelled" | "completed", receivedReturn: boolean, resolution?: Order["returnResolution"]) => void>(undefined);
  const [receivedReturn, setReceivedReturn] = useState(false);
  const [refunding, setRefunding] = useState(false);
  const [note, setNote] = useState("");
  const [photo, setPhoto] = useState<string>();
  const [readingPhoto, setReadingPhoto] = useState(false);
  const [photoError, setPhotoError] = useState("");

  function readPhoto(event: ChangeEvent<HTMLInputElement>) {
    const input = event.currentTarget;
    const file = input.files?.[0];
    setPhoto(undefined);
    setPhotoError("");
    if (!file) return;
    if (!returnPhotoTypes.includes(file.type) || !file.size || file.size > returnPhotoMaxBytes) {
      input.value = "";
      setPhotoError("Choose a JPEG, PNG, WebP, or GIF image up to 512 KB.");
      return;
    }

    const reader = new FileReader();
    reader.onloadend = () => {
      if (!input.isConnected) return;
      setReadingPhoto(false);
      if (typeof reader.result === "string") setPhoto(reader.result);
      else {
        input.value = "";
        setPhotoError("Could not read this photo. Choose another file.");
      }
    };
    setReadingPhoto(true);
    reader.readAsDataURL(file);
  }

  function showRefundForm(show: boolean) {
    setRefunding(show);
    setNote("");
    setPhoto(undefined);
    setReadingPhoto(false);
    setPhotoError("");
  }

  function resolve(status: "cancelled" | "completed") {
    if (disabled || !receivedReturn || readingPhoto || (status === "cancelled" && (!note.trim() || !photo))) return;
    const confirm = confirmResolution.current;
    resolutionDialog.current?.close();
    confirm?.(status, receivedReturn, { note, photo });
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = new FormData(event.currentTarget, (event.nativeEvent as SubmitEvent).submitter);
    const reference = String(form.get("reference") ?? "").trim();
    const notes = String(form.get("notes") ?? "").trim();
    if (hasOpenReturn && form.has("resolve")) {
      confirmResolution.current = (status, receivedReturn, resolution) => onSave(status, reference, notes, resolution, receivedReturn);
      setReceivedReturn(false);
      resolutionDialog.current?.showModal();
      return;
    }
    onSave((form.get("status") as OrderStatus | null) ?? order.status, reference, notes);
  }
  return <>
    <div className="stack order-form">
      <OrderResolution order={order} />
      <OrderLines order={order} />
      <p className="muted text-sm [overflow-wrap:anywhere]">Cash on Delivery / Pay to Admin{contact ? ` · ${contact}` : ""}</p>
      {hasOpenReturn && order.returnRequest && <div className="callout">
        <p><strong>{order.returnRequest.reason}</strong></p>
        <p className="mt-2"><strong>Preferred Resolution</strong>{" · "}
          {preferredResolution ? preferredResolutionLabels[preferredResolution] : "Not specified"}
        </p>
        {order.returnRequest.details && <p className="mt-2 whitespace-pre-wrap">{order.returnRequest.details}</p>}
        {order.returnRequest.photo && <img className="return-photo mt-2" src={order.returnRequest.photo} alt="Member’s return request photo" />}
      </div>}
    </div>
    {hasOpenReturn && order.returnRequest && <form className="stack" onSubmit={(event) => {
      event.preventDefault();
      const form = new FormData(event.currentTarget);
      onRequestReturn(String(form.get("returnMessage") ?? ""));
    }}>
      <label>Return message to member
        <textarea key={order.returnRequest.adminMessage} name="returnMessage" required maxLength={returnDetailsMaxLength} rows={3}
          defaultValue={order.returnRequest.adminMessage ?? "Please return the item to the office first."} />
      </label>
      <div>
        <button className="button" disabled={disabled}>
          {requestingReturn ? <PendingLabel>Sending...</PendingLabel> : "Request Return from Member"}
        </button>
      </div>
    </form>}
    <form className="stack" onSubmit={submit}>
      {(order.payment_reference || order.paymentAccount) && <div className="callout row">
        <div>
          {order.payment_reference && <p><strong>Ref No: {order.payment_reference}</strong></p>}
          {order.paymentAccount && <p>
            <strong>Paid to: {paymentTypeLabel(order.paymentAccount)} - {order.paymentAccount.accountName}</strong>
            {" · "}{order.paymentAccount.accountNumber}
          </p>}
          {order.payment_reference && canSubmitPaymentReference(order) && <p className="text-sm">Verify the transfer before marking the order as paid.</p>}
        </div>
        {order.payment_reference && canSubmitPaymentReference(order) && <button type="button" className="button w-full sm:w-auto" disabled={disabled}
          onClick={onMarkPaid}>{markingPaid ? <PendingLabel>Marking as paid…</PendingLabel> : "Mark as Paid"}</button>}
      </div>}
      <div className="field-grid">
        {!hasOpenReturn && <div className="field"><label htmlFor="order-status">Order status</label><select id="order-status" name="status" defaultValue={order.status}>
          {[order.status, ...nextStatuses[order.status]].map((item) => <option key={item} value={item}>{statusLabel[item]}</option>)}
        </select></div>}
        <label>Payment reference<input key={order.payment_reference} name="reference" defaultValue={order.payment_reference} maxLength={100} /></label>
      </div>
      <div className="field"><label htmlFor="order-notes">Admin notes</label><textarea id="order-notes" name="notes" defaultValue={order.admin_notes} maxLength={1000} rows={3} /></div>
      <div className="row-actions">
        <button className={`button${hasOpenReturn ? " secondary" : ""}`} disabled={disabled}>{saving ? <PendingLabel>Saving...</PendingLabel> : "Save order"}</button>
        {hasOpenReturn && <button className="button" name="resolve" aria-haspopup="dialog" disabled={disabled}>
          {resolving ? <PendingLabel>Resolving...</PendingLabel> : "Resolve Issue"}
        </button>}
      </div>
    </form>
    {hasOpenReturn && <dialog ref={resolutionDialog} className="panel order-dialog"
      aria-labelledby="resolve-issue-title" aria-describedby="resolve-issue-warning resolve-issue-description"
      onClose={() => {
        confirmResolution.current = undefined;
        if (refunding) showRefundForm(false);
      }}>
      <form className="stack" onSubmit={(event) => {
        event.preventDefault();
        if (refunding) resolve("cancelled");
      }}>
        <h2 id="resolve-issue-title">{refunding ? "Confirm refund" : "Resolve this issue?"}</h2>
        <p id="resolve-issue-warning" className="callout error-text font-bold">
          Only confirm this if you have physically received the returned item from the member.
        </p>
        <p id="resolve-issue-description" className="muted">A refund cancels the order and returns its item quantities to inventory. Completing a replacement closes the request and keeps current stock levels.</p>
        <label>{refunding ? "Refund Note for Member" : "Resolution note for the member (optional)"}
          <textarea key={String(refunding)} autoFocus={refunding} required={refunding}
            placeholder={refunding ? "Naibalik na po ang pera ninyo via GCash." : undefined}
            value={note} onChange={(event) => setNote(event.target.value)} maxLength={returnDetailsMaxLength} rows={3} />
        </label>
        <div className="field">
          <label>{refunding ? "Upload Proof of Refund" : "Replacement photo (optional)"}
            <input key={String(refunding)} type="file" accept={returnPhotoTypes.join(",")} required={refunding} disabled={readingPhoto}
              aria-describedby="resolution-photo-help" onChange={readPhoto} />
          </label>
          {photo && <img className="h-auto w-auto max-h-[150px] max-w-[min(150px,100%)] rounded-md"
            src={photo} alt={refunding ? "Proof of refund preview" : "Replacement photo preview"} />}
          <p id="resolution-photo-help" className="muted text-sm">{refunding && "Upload an image of the GCash or bank receipt. "}JPEG, PNG, WebP, or GIF up to 512 KB.</p>
          {readingPhoto && <p className="muted text-sm" role="status">Reading photo…</p>}
          {photoError && <p className="callout error-text" role="alert">{photoError}</p>}
        </div>
        {refunding ? <div className="row-actions justify-end">
          <button type="button" className="button neutral" onClick={() => showRefundForm(false)}>Go back</button>
          <button className="button danger" disabled={disabled || !receivedReturn || readingPhoto || !note.trim() || !photo}>Confirm Refund</button>
        </div> : <>
          <div className="row-actions justify-end">
            <button type="button" className="button neutral" onClick={() => resolutionDialog.current?.close()}>Go back</button>
          </div>
          <label className="receipt-confirmation">
            <input type="checkbox" checked={receivedReturn} onChange={(event) => setReceivedReturn(event.target.checked)} />
            I have physically received the returned item.
          </label>
          <div className="row-actions justify-end">
            <button type="button" className="button danger" disabled={disabled || !receivedReturn || readingPhoto} onClick={() => showRefundForm(true)}>Refund &amp; Restock</button>
            <button type="button" className="button" disabled={disabled || !receivedReturn || readingPhoto} onClick={() => resolve("completed")}>Replacement Completed</button>
          </div>
        </>}
      </form>
    </dialog>}
  </>;
}

function PaymentSettings({ settings }: { settings: Settings }) {
  const act = useAction();
  const { pending, run } = usePendingAction();
  const [methods, setMethods] = useState(settings.paymentMethods);
  const [readingQr, setReadingQr] = useState<string>();

  function editMethod(id: string, fields: Partial<Omit<PaymentMethod, "id">>) {
    setMethods((current) => current.map((method) => method.id === id ? { ...method, ...fields } : method));
  }

  function readQr(id: string, event: ChangeEvent<HTMLInputElement>) {
    const file = event.currentTarget.files?.[0];
    event.currentTarget.value = "";
    if (!file) return;
    act(() => {
      if (!paymentQrTypes.includes(file.type) || !file.size || file.size > paymentQrMaxBytes) {
        throw new Error("Choose a PNG, JPEG, WebP, or GIF image up to 1 MB.");
      }
      const reader = new FileReader();
      reader.onloadend = () => {
        setReadingQr(undefined);
        act(() => {
          if (typeof reader.result !== "string") throw new Error("The QR code image could not be read. Choose another file.");
          editMethod(id, { qrCode: reader.result });
        });
      };
      reader.readAsDataURL(file);
      setReadingQr(id);
    });
  }

  return <form className="panel stack mt-6" onSubmit={(event) => {
    event.preventDefault();
    if (readingQr || pending) return;
    const form = new FormData(event.currentTarget);
    run(() => savePaymentSettings({
      paymentInstructions: String(form.get("instructions") ?? ""),
      paymentMethods: methods,
    }), "Payment settings saved.");
  }}>
    <h2>Checkout payment</h2>
    <p className="muted">Members see these details when they choose Cash on Delivery / Pay to Admin.</p>
    <div className="field"><label htmlFor="payment-instructions">Payment instructions</label><textarea id="payment-instructions" name="instructions"
      defaultValue={settings.paymentInstructions} rows={4} required maxLength={1200} disabled={Boolean(pending)} /></div>
    <div className="row">
      <h2>Payment methods</h2>
      <button type="button" className="button secondary w-full sm:w-auto" disabled={Boolean(pending)}
        onClick={() => {
          const id = crypto.randomUUID();
          setMethods((current) => [...current, { id, type: "gcash", accountName: "", accountNumber: "" }]);
        }}>+ Add Payment Method</button>
    </div>
    {methods.length === 0 && <p className="muted">No payment methods added.</p>}
    {methods.length > 0 && <p id="payment-qr-hint" className="muted text-sm">QR images are optional. Choose a PNG, JPEG, WebP, or GIF up to 1 MB.</p>}
    {methods.map((method, index) => <fieldset key={method.id} className="panel stack" disabled={Boolean(pending)}>
      <legend className="px-2 font-bold">Payment method {index + 1}</legend>
      <div className="field-grid">
        <label>Type<select value={method.type}
          onChange={(event) => editMethod(method.id, { type: event.target.value as PaymentMethod["type"] })}>
          <option value="gcash">GCash</option><option value="bank">Bank</option>
        </select></label>
        {method.type === "bank" && <label>Bank Name (optional)<input value={method.bankName ?? ""} maxLength={100}
          onChange={(event) => editMethod(method.id, { bankName: event.target.value })} /></label>}
        <label>Account Name<input value={method.accountName} required maxLength={100}
          onChange={(event) => editMethod(method.id, { accountName: event.target.value })} /></label>
        <label>Account Number<input value={method.accountNumber} required maxLength={100}
          onChange={(event) => editMethod(method.id, { accountNumber: event.target.value })} /></label>
      </div>
      <label>QR Code Image<input type="file" accept={paymentQrTypes.join(",")} aria-describedby="payment-qr-hint"
        disabled={Boolean(readingQr)} onChange={(event) => readQr(method.id, event)} /></label>
      {readingQr === method.id && <p className="muted text-sm" role="status">Reading QR code…</p>}
      {method.qrCode && <div className="stack">
        <img className="w-32 max-w-full rounded border border-(--border)" src={method.qrCode}
          alt={`Payment QR code for method ${index + 1}`} referrerPolicy="no-referrer" />
        <div><button type="button" className="button secondary w-full sm:w-auto" disabled={readingQr === method.id}
          onClick={() => editMethod(method.id, { qrCode: undefined })}>Remove QR Code</button></div>
      </div>}
      <div><button type="button" className="button secondary w-full sm:w-auto" disabled={readingQr === method.id}
        onClick={() => setMethods((current) => current.filter(({ id }) => id !== method.id))}>Remove Payment Method</button></div>
    </fieldset>)}
    <div><button className="button w-full sm:w-auto" disabled={Boolean(readingQr || pending)}>
      {pending ? <PendingLabel>Saving...</PendingLabel> : "Save payment settings"}
    </button></div>
  </form>;
}
