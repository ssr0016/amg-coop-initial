"use client";

import { LiveReturn } from "./live-returns";
import { ReceiptActions } from "./order-receipt";
import Image from "next/image";
import Link from "next/link";
import { useEffect, useRef, useState, type ChangeEvent, type FormEvent } from "react";
import {
  ArrowDown, ArrowRight, ArrowLeft, Search, ShoppingBag, Truck, Sprout, Package, Plus,
  ShoppingBasket, House, Backpack, Calculator, SoapDispenserDroplet, Gift,
} from "lucide-react";
import {
  canRequestReturn, canSubmitPaymentReference, money, nextStatuses, orderTotal, paymentTypeLabel, preferredResolutionLabels, productCategories,
  returnDetailsMaxLength, returnPhotoMaxBytes, returnPhotoTypes, returnReasons,
  type CartChange, type CheckoutInput, type MarketCart, type Order, type Product, type Settings, type User,
} from "../lib/models";
import { cancelOrder, cancelReturnRequest, completeOrder, requestReturn, submitPaymentReference } from "../lib/storage";
import { errorMessage } from "../lib/api";
import { orderCode } from "../lib/receipts";
import { Empty, OrderResolution, OrderStatusBadges, PendingLabel, ProductThumbnail, Status, useAction, usePendingAction } from "./shared";

const categoryIcons = {
  All: Package,
  "Food Products": ShoppingBasket,
  "Household Products": House,
  "School Supplies": Backpack,
  "Office Supplies": Calculator,
  Essentials: SoapDispenserDroplet,
  Souvenirs: Gift,
};
const pageSize = 8;

function Photo({ product, sizes }: { product: Product; sizes: string }) {
  const [failedSource, setFailedSource] = useState("");
  const image = product.image_url ?? product.image;
  const fallback = product.id === "rice" ? "/images/rice.webp" : product.id === "coffee" ? "/images/coffee.webp" : "";
  const source = failedSource === image ? fallback : image;
  return <div className="product-photo">
    {source ? <Image src={source} alt="" fill sizes={sizes} unoptimized onError={() => setFailedSource(image)} />
      : <Package size={40} aria-hidden />}
    {product.stock < 5 && <div className="stock-badges">
      <span data-sold-out={product.stock === 0}>{product.stock === 0 ? "Out of stock" : "Low stock"}</span>
    </div>}
  </div>;
}

type CartControls = {
  changeCart: (id: string, change: CartChange) => Promise<void>;
  pending: boolean;
};

function Add({ product, user, compact = false, changeCart, pending }: CartControls & {
  product: Product; user?: User; compact?: boolean;
}) {
  const soldOut = product.stock === 0;
  const label = soldOut ? (compact ? `${product.name} is out of stock` : "Out of stock") :
    compact ? `Add ${product.name} to cart` : "Add to cart";
  const icon = compact ? <Plus size={18} aria-hidden /> : <ShoppingBag size={18} aria-hidden />;
  if (!soldOut && user?.role === "admin") return null;
  const className = compact ? "icon-button" : "button";
  return user || soldOut ? <button type="button" className={className} aria-label={label} disabled={soldOut || pending}
    onClick={() => void changeCart(product.id, "add")}>{icon}{!compact && label}</button> :
    <Link href="/login" className={className} aria-label={compact ? `Sign in to add ${product.name}` : undefined}>{icon}{!compact && "Sign in to shop"}</Link>;
}

function Hero() {
  return <section className="hero" aria-labelledby="hero-heading">
    <div className="hero-content">
      <p className="eyebrow"><Sprout size={17} aria-hidden /> The cooperative market</p>
      <h1 id="hero-heading">Good things <em>for every day.</em></h1>
      <p className="hero-description">From Benguet coffee to household essentials, shop the everyday picks at your co-op.</p>
      <a href="#catalog" className="button hero-button">Browse products <ArrowDown size={17} aria-hidden /></a>
    </div>
    <div className="hero-photo">
      <Image src="/images/co-op-shop.webp" alt="Glass jars of pantry staples on wooden shelves" fill preload
        sizes="(max-width: 700px) calc(100vw - 32px), (max-width: 1304px) 54vw, 700px" />
    </div>
  </section>;
}

export function Catalog({ products, error, user, ...controls }: CartControls & { products?: Product[]; error?: string; user?: User }) {
  const [category, setCategory] = useState("All");
  const [search, setSearch] = useState("");
  const [page, setPage] = useState(1);
  const term = search.toLowerCase().trim();
  const shown = (products ?? []).filter((product) => (category === "All" || product.category === category) &&
    product.name.toLowerCase().includes(term));
  const pageCount = Math.ceil(shown.length / pageSize);
  const currentPage = Math.min(page, Math.max(1, pageCount));
  const start = (currentPage - 1) * pageSize;
  return <div className="wrap">
    <Hero />
    <section id="catalog" className="catalog">
      <div className="catalog-head">
        <div><h2>Shop the market</h2>
          <p className="muted catalog-count" aria-live="polite">{products ? `${shown.length} ${shown.length === 1 ? "product" : "products"}` : ""}</p>
        </div>
        <label className="search">
          <span className="sr-only">Search products</span>
          <span className="search-field"><Search size={18} aria-hidden />
            <input type="search" placeholder="Search products" value={search} onChange={(event) => {
              setSearch(event.target.value);
              setPage(1);
            }} />
          </span>
        </label>
      </div>
      <div className="category-rail" role="group" aria-label="Product categories">
        {(["All", ...productCategories] as const).map((name) => {
          const Icon = categoryIcons[name];
          return <button key={name} type="button" aria-pressed={category === name} onClick={() => {
            setCategory(name);
            setPage(1);
          }}><Icon size={18} aria-hidden />{name === "All" ? "All products" : name}</button>;
        })}
      </div>
      {error ? <p role="alert" className="callout error-text">{error}</p>
        : !products ? <p role="status" className="muted catalog-loading">Loading products…</p>
        : shown.length ? <div className="product-grid">{shown.slice(start, start + pageSize).map((product) => <article className="product-card" key={product.id}>
        <Link href={`/products/${product.id}`} aria-label={`View ${product.name}, ${product.stock} in stock`}><Photo product={product} sizes="(min-width: 1100px) 25vw, (min-width: 760px) 33vw, 50vw" /></Link>
        <div className="product-copy">
          <p className="product-category">{product.category}</p>
          <h3><Link href={`/products/${product.id}`}>{product.name}</Link></h3>
          <div className="product-price"><p><strong>{money(product.price)}</strong> <span>/ {product.unit}</span></p><Add {...controls} product={product} user={user} compact /></div>
        </div>
      </article>)}</div> : <Empty action={<button className="button secondary" type="button" onClick={() => { setSearch(""); setCategory("All"); setPage(1); }}>Clear filters</button>}>No products match your search.</Empty>}
      {pageCount > 1 && <nav className="pagination" aria-label="Product pages">
        <button className="button secondary" type="button" disabled={currentPage === 1}
          onClick={() => setPage(currentPage - 1)}>Prev</button>
        <span className="muted text-sm" role="status">Page {currentPage} of {pageCount}</span>
        <button className="button secondary" type="button" disabled={currentPage === pageCount}
          onClick={() => setPage(currentPage + 1)}>Next</button>
      </nav>}
    </section>
  </div>;
}

export function ProductDetail({ product, user, ...controls }: CartControls & { product?: Product; user?: User }) {
  return <section className="wrap inner">
    <Link className="back" href="/#catalog"><ArrowLeft size={17} aria-hidden /> Back to shop</Link>
    {product ? <div className="detail-grid grid grid-cols-1 md:grid-cols-[minmax(0,1.12fr)_minmax(0,1fr)]">
      <Photo product={product} sizes="(min-width: 768px) 50vw, 100vw" />
      <div className="detail-copy">
        <p className="product-category">{product.category}</p><h1>{product.name}</h1><p className="muted">{product.description}</p>
        <p className="detail-price">{money(product.price)} <span>/ {product.unit}</span></p>
        {product.stock > 0 && <p className="detail-stock"><span aria-hidden />{product.stock} in stock</p>}
        <Add {...controls} product={product} user={user} />
        <p className="detail-delivery"><Truck size={17} aria-hidden /> Cash on delivery</p>
      </div>
    </div> : <Empty>This product is no longer available.</Empty>}
  </section>;
}

const codLabel = "Cash on Delivery / Pay to Admin";
const paymentDetailsPath = "/payment-details";

export function Basket({ cart, checkoutMode, pending, changeCart, placeOrder }: CartControls & {
  cart?: MarketCart;
  checkoutMode: boolean;
  placeOrder: (input: CheckoutInput) => Promise<string>;
}) {
  const [address, setAddress] = useState("");
  const [placedOrderId, setPlacedOrderId] = useState<string>();
  const [checkoutError, setCheckoutError] = useState("");
  const [placing, setPlacing] = useState(false);
  const busy = useRef(false);
  const entries = cart?.items ?? [];
  const validItems = entries.every(({ product, quantity, available }) => available && quantity <= product.stock);
  const valid = validItems && cart?.totalCents != null;

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!cart || cart.totalCents === null || !entries.length || !valid || !address.trim() || pending || busy.current) return;
    busy.current = true;
    setPlacing(true);
    setCheckoutError("");
    try {
      setPlacedOrderId(await placeOrder({ revision: cart.revision, totalCents: cart.totalCents, address }));
    } catch (error) {
      setCheckoutError(errorMessage(error));
    } finally {
      busy.current = false;
      setPlacing(false);
    }
  }

  return <section className="wrap inner basket">
    <Link href={checkoutMode ? "/cart" : "/#catalog"} className="back"><ArrowLeft size={17} aria-hidden /> {checkoutMode ? "Back to cart" : "Continue shopping"}</Link>
    <h1>{checkoutMode ? "Checkout" : "Your cart"}</h1>
    {checkoutError && <p className="callout mt-4" role="alert">{checkoutError}</p>}
    {placedOrderId ? <div className="panel stack mt-6">
      <h2>Order placed</h2>
      <p>{orderCode(placedOrderId)} · Cash on delivery</p>
      <div><Status value="confirmed" /></div>
      <div><Link className="button" href="/orders">View my orders <ArrowRight size={17} aria-hidden /></Link></div>
    </div> : !cart ? <p role="status">Loading your cart…</p> :
      !entries.length ? <Empty action={<Link className="button" href="/#catalog">Browse products</Link>}>Your cart is empty.</Empty> :
      <div className="purchase-grid grid grid-cols-1 md:grid-cols-[minmax(0,1.45fr)_minmax(0,1fr)]">
        <div className="panel stack">
          <h2>{checkoutMode ? "Order summary" : "Items in your cart"}</h2>
          {entries.map(({ quantity, product, available }) => <div key={product.id} className="line-item">
            <div className="line-identity">
              <ProductThumbnail source={product.image} />
              <div>
                {available ? <Link className="text-link" href={`/products/${product.id}`}>{product.name}</Link> : <strong>{product.name}</strong>}
                <p className="muted text-sm">{money(product.price)} / {product.unit}</p>
                {!available ? <p className="error-text text-sm">Unavailable</p> :
                  quantity > product.stock && <p className="error-text text-sm">Only {product.stock} in stock</p>}
              </div>
            </div>
            {checkoutMode ? <span>× {quantity}</span> : <div className="line-controls">
              {available && (product.stock > 0 || quantity > 1) && <input aria-label={`Quantity for ${product.name}`} className="quantity" type="number" min="1"
                max={Math.max(product.stock, quantity)} value={quantity} disabled={pending}
                onChange={(event) => {
                  const value = event.target.valueAsNumber;
                  if (Number.isInteger(value) && value > 0 && (value < quantity || value <= product.stock)) void changeCart(product.id, value);
                }} />}
              <button type="button" className="text-link" disabled={pending}
                onClick={() => void changeCart(product.id, 0)}>Remove</button>
            </div>}
          </div>)}
        </div>
        <form className="panel stack purchase-summary" onSubmit={submit}>
          <h2>{checkoutMode ? "Payment and delivery" : "Order total"}</h2>
          {checkoutMode && <>
            <div className="callout flex items-center gap-2"><Truck size={20} className="shrink-0" aria-hidden /><strong>Cash on delivery</strong></div>
            <div className="field">
              <label htmlFor="delivery-address">Delivery address</label>
              <textarea id="delivery-address" autoComplete="street-address" rows={3} maxLength={500}
                value={address} onChange={(event) => setAddress(event.target.value)} disabled={placing} required />
            </div>
          </>}
          <div className="total"><span>Total</span><strong>{cart.totalCents === null ? "Unavailable" : money(cart.totalCents / 100)}</strong></div>
          {!validItems && <p className="error-text">Update unavailable items in your cart before placing an order.</p>}
          {cart.totalCents === null && <p className="error-text">Your cart total is too large. Reduce quantities before checkout.</p>}
          {checkoutMode ? <button className="button" type="submit" disabled={!valid || placing || pending || !address.trim()}>
            {placing ? <PendingLabel>Placing order…</PendingLabel> : <>Place order <ArrowRight size={17} aria-hidden /></>}
          </button> : valid && !pending && <Link className="button" href="/checkout">Checkout <ArrowRight size={17} aria-hidden /></Link>}
        </form>
      </div>}
  </section>;
}

export function OrderLines({ order }: { order: Order }) {
  return <ul className="order-lines">{order.items.map((item) => <li key={item.productId}>
    <span>{item.name} × {item.quantity}</span><span>{money(orderTotal([item]))}</span>
  </li>)}</ul>;
}
export { orderCode } from "../lib/receipts";
export const orderDate = (date: string) => new Intl.DateTimeFormat("en-PH", { dateStyle: "medium", timeZone: "Asia/Manila" }).format(new Date(date));

export function PaymentDetails({ settings, orderId, order }: { settings: Settings; orderId?: string; order?: Order }) {
  const act = useAction();
  const backPath = orderId ? "/orders" : "/checkout";
  const methods = settings.paymentMethods.filter(({ accountName, accountNumber }) => accountName && accountNumber);
  const [accountId, setAccountId] = useState(order?.paymentAccount?.id ?? "");
  const availableAccountId = methods.some((method) => method.id === accountId) ? accountId : "";
  const awaitingConfirmation = order && canSubmitPaymentReference(order);

  return <section className="wrap inner max-w-2xl">
    <Link href={backPath} className="back"><ArrowLeft size={17} aria-hidden /> {orderId ? "Back to my orders" : "Back to checkout"}</Link>
    <h1>Payment Details</h1>
    {orderId && !order ? <Empty>This order is unavailable.</Empty> : <div className="stack mt-6">
      <div className="panel stack">
        {order && <div className="row">
          <div><h2>{orderCode(order.id)}</h2><p className="muted">Order total <strong>{money(order.total)}</strong></p></div>
          <OrderStatusBadges order={order} />
        </div>}
        {order && <OrderResolution order={order} />}
        <div className="callout">
          <p className="font-bold">{codLabel}</p>
          <p className="mt-2 whitespace-pre-wrap">{settings.paymentInstructions}</p>
        </div>
        {methods.length > 0 ? <section className="stack">
          <h2>Payment methods</h2>
          {methods.map((method) => <div key={method.id} className="flex flex-col items-start justify-between gap-4 border-t border-(--border) pt-4 sm:flex-row">
            <div className="min-w-0 wrap-anywhere">
              <h3 className="mb-2 text-lg font-bold">{paymentTypeLabel(method)}</h3>
              <dl className="grid gap-2">
                <div><dt className="muted text-sm">Account name</dt><dd>{method.accountName}</dd></div>
                <div><dt className="muted text-sm">Account number</dt><dd className="font-bold">{method.accountNumber}</dd></div>
              </dl>
            </div>
            {method.qrCode && <figure className="mx-auto w-full max-w-[300px] shrink-0 sm:mx-0">
              <img className="h-auto w-full rounded-lg border border-gray-200 bg-white p-2" src={method.qrCode}
                alt={`Payment QR code for ${method.accountName} (${paymentTypeLabel(method)})`} referrerPolicy="no-referrer" />
              <figcaption className="muted mt-2 text-center text-sm">Scan this QR code using your GCash or Bank app.</figcaption>
            </figure>}
          </div>)}
        </section> : <p className="muted">The admin hasn’t added any payment accounts yet.</p>}
        {!order && methods.length > 0 && <p>Place your order before sending payment so you can submit the reference for that order.</p>}
      </div>
      {order?.payment_reference && <div className="callout">
        <p>Ref No: <strong>{order.payment_reference}</strong>{awaitingConfirmation && " · Awaiting admin confirmation"}</p>
        {order.paymentAccount && <p>Paid to: {paymentTypeLabel(order.paymentAccount)} - {order.paymentAccount.accountName}
          {" · "}{order.paymentAccount.accountNumber}</p>}
      </div>}
      {order && awaitingConfirmation && methods.length > 0 && <form className="panel stack" onSubmit={(event) => {
        event.preventDefault();
        const reference = String(new FormData(event.currentTarget).get("reference") ?? "");
        act(() => submitPaymentReference(order.id, availableAccountId, reference), "Payment reference submitted. Awaiting admin confirmation.");
      }}>
        <h2>Submit a payment reference</h2>
        <label>Account you paid
          <select value={availableAccountId} required onChange={(event) => setAccountId(event.target.value)}>
            <option value="" disabled>Choose a payment account</option>
            {methods.map((method) => <option key={method.id} value={method.id}>
              {paymentTypeLabel(method)} - {method.accountName} · {method.accountNumber}
            </option>)}
          </select>
        </label>
        <label>Payment Reference Number
          <input name="reference" key={order.payment_reference} defaultValue={order.payment_reference}
            placeholder="e.g. GCash Ref No." maxLength={100} required />
        </label>
        <div><button className="button w-full sm:w-auto">{order.payment_reference ? "Update Reference" : "Submit Payment Reference"}</button></div>
      </form>}
    </div>}
  </section>;
}

export function History({ orders, instructions, cancelLiveOrder, refreshOrders }: {
  orders: Order[];
  instructions: string;
  cancelLiveOrder: (id: string) => Promise<void>;
  refreshOrders: () => void;
}) {
  const act = useAction();
  const [cancelling, setCancelling] = useState(false);
  const cancellationBusy = useRef(false);
  const { pending, run } = usePendingAction();
  const heading = useRef<HTMLHeadingElement>(null);
  const dialog = useRef<HTMLDialogElement>(null);
  const [confirmation, setConfirmation] = useState<{ order: Order; action: "receive" | "cancel" | "report" | "cancel-request" }>();
  const receiving = confirmation?.action === "receive";
  const cancellingRequest = confirmation?.action === "cancel-request";

  useEffect(() => {
    if (confirmation) dialog.current?.showModal();
  }, [confirmation]);

  async function confirmOrderAction() {
    if (!confirmation) return;
    const { order } = confirmation;
    if (order.address) {
      if (cancellationBusy.current) return;
      cancellationBusy.current = true;
      setCancelling(true);
      try {
        await cancelLiveOrder(order.id);
        act(() => {}, "Order cancelled.");
      } catch (error) {
        act(() => { throw new Error(errorMessage(error)); });
      } finally {
        cancellationBusy.current = false;
        setCancelling(false);
        dialog.current?.close();
        heading.current?.focus({ preventScroll: true });
      }
      return;
    }
    run(() => {
      try {
        if (receiving) completeOrder(order.id);
        else if (cancellingRequest) cancelReturnRequest(order);
        else cancelOrder(order.id);
      } finally {
        dialog.current?.close();
        heading.current?.focus({ preventScroll: true });
      }
    }, receiving ? "Order marked as completed." : cancellingRequest ? "Return request cancelled." : "Order cancelled successfully.");
  }

  return <section className="wrap inner">
    <h1 ref={heading} tabIndex={-1}>My orders</h1>
    <div className="stack mt-6">{orders.length ? orders.map((order) => <article className="panel stack order-card" key={order.id}>
      <div className="row">
        <div><h2>{orderCode(order.id)}</h2><time className="muted text-sm" dateTime={order.createdAt}>{orderDate(order.createdAt)}</time></div>
        <div className="row-actions order-card-actions">
          <OrderStatusBadges order={order} />
          {order.status === "completed" && order.paymentMethod === "cod" && order.cashCollectedAt && <ReceiptActions orderId={order.id} />}
          {!order.address && canSubmitPaymentReference(order) && <Link className="button secondary" href={`${paymentDetailsPath}/${order.id}`}>View Payment Details</Link>}
          {order.status === "paid" && <button type="button" className="button" aria-haspopup="dialog"
            onClick={() => setConfirmation({ order, action: "receive" })}>Order Received</button>}
          {(order.address ? order.status === "confirmed" : nextStatuses[order.status].includes("cancelled")) && <button type="button" className="button secondary" aria-haspopup="dialog"
            onClick={() => setConfirmation({ order, action: "cancel" })}>Cancel Order</button>}
        </div>
      </div>
      {order.items[0] && <p className="muted text-sm wrap-anywhere">
        {order.items[0].quantity} × {order.items[0].name}
        {order.items.length > 1 && ` + ${order.items.length - 1} more`}
      </p>}
      {order.payment_reference && <p className="muted text-sm wrap-anywhere">Payment reference: {order.payment_reference}
        {canSubmitPaymentReference(order) && " · Awaiting admin confirmation"}</p>}
      {order.status === "return_requested" && order.returnRequest?.adminMessage && <div className="callout">
        <p><strong>Admin requested you to return the item.</strong></p>
        <p className="mt-2 whitespace-pre-wrap">{order.returnRequest.adminMessage}</p>
      </div>}
      <details>
        <summary className="text-link order-summary">View order details</summary>
        <div className="stack mt-2">
          <OrderResolution order={order} />
          <OrderLines order={order} />
          <div className="total"><span>Order total</span><strong>{money(order.total)}</strong></div>
          <div className="callout">
            <h3 className="font-bold">Payment instructions</h3>
            {order.address ? <p className="text-sm">{order.cashCollectedAt ? "Cash collected on delivery." : order.status === "cancelled"
              ? "Payment cancelled." : "Pay cash when your order arrives."}</p> : <>
              <p className="text-sm">{codLabel}</p>
              <p className="mt-2 whitespace-pre-wrap">{instructions}</p>
            </>}
          </div>
          {order.address && <div><h3 className="font-bold">Delivery address</h3><p className="whitespace-pre-wrap wrap-anywhere">{order.address}</p></div>}
          {order.trackingReference && <div><h3 className="font-bold">Tracking reference</h3><p className="wrap-anywhere">{order.trackingReference}</p></div>}
          {order.status === "completed" && (order.returnResolution?.note || order.returnResolution?.photo) && (
            <section className="callout">
              <h3 className="font-bold">Resolution Proof</h3>
              {order.returnResolution.note && <p className="mt-2 whitespace-pre-wrap">{order.returnResolution.note}</p>}
              {order.returnResolution.photo && (
                <img className="return-photo mt-2" src={order.returnResolution.photo} alt="Replacement item photo provided by the admin" />
              )}
            </section>
          )}
          {order.status === "cancelled" && (order.refund_note || order.refund_proof) && (
            <section className="callout">
              <h3 className="font-bold">Refund Confirmation</h3>
              {order.refund_note && <p className="mt-2 whitespace-pre-wrap wrap-anywhere">{order.refund_note}</p>}
              {order.refund_proof && <img className="return-photo mt-2" src={order.refund_proof} alt="Proof of refund provided by the admin" />}
            </section>
          )}
        </div>
      </details>
      {order.address && <LiveReturn order={order} refresh={refreshOrders} />}
      {!order.address && canRequestReturn(order) && <div>
        <button type="button" className="text-link underline" aria-haspopup="dialog"
          onClick={() => setConfirmation({ order, action: "report" })}>Report an issue</button>
      </div>}
      {order.status === "return_requested" && <div className="row-actions">
        <button type="button" className="button secondary" aria-haspopup="dialog"
          onClick={() => setConfirmation({ order, action: "report" })}>Edit Request</button>
        <button type="button" className="button neutral" aria-haspopup="dialog"
          onClick={() => setConfirmation({ order, action: "cancel-request" })}>Cancel Request</button>
      </div>}
    </article>) : <Empty action={<Link className="button" href="/#catalog">Browse products</Link>}>You haven’t placed any orders yet.</Empty>}</div>
    <dialog ref={dialog} aria-labelledby="order-action-title" aria-describedby="order-action-description"
      className="panel order-dialog"
      onCancel={(event) => { if (pending || cancelling) event.preventDefault(); }}
      onClose={() => setConfirmation(undefined)}>
      {confirmation?.action === "report" ? <ReturnRequestForm order={confirmation.order}
        onClose={() => dialog.current?.close()} onSaved={() => {
          dialog.current?.close();
          heading.current?.focus({ preventScroll: true });
        }} /> : <div className="stack">
        <h2 id="order-action-title">{receiving ? "Order received?" : cancellingRequest ? "Cancel return request?" : "Cancel Order?"}</h2>
        <p id="order-action-description" className="muted">{receiving
          ? "Confirm that you received your order. This will mark it as completed."
          : cancellingRequest ? "This will withdraw your request and restore the order’s previous status."
            : "Are you sure you want to cancel this order? This action cannot be undone."}</p>
        <div className="row-actions justify-end">
          <button type="button" className="button neutral" disabled={Boolean(pending) || cancelling}
            onClick={() => dialog.current?.close()}>{receiving ? "Go back" : cancellingRequest ? "Keep Request" : "Keep Order"}</button>
          <button type="button" className={receiving ? "button" : "button danger"} disabled={Boolean(pending) || cancelling} onClick={confirmOrderAction}>
            {pending || cancelling ? <PendingLabel>Processing...</PendingLabel> : receiving ? "Confirm Receipt" : cancellingRequest ? "Cancel Request" : "Yes, Cancel"}
          </button>
        </div>
      </div>}
    </dialog>
  </section>;
}

function ReturnRequestForm({ order, onClose, onSaved }: { order: Order; onClose: () => void; onSaved: () => void }) {
  const act = useAction();
  const editing = order.status === "return_requested";
  const [photo, setPhoto] = useState(order.returnRequest?.photo);
  const [readingPhoto, setReadingPhoto] = useState(false);
  const [error, setError] = useState("");

  function readPhoto(event: ChangeEvent<HTMLInputElement>) {
    const file = event.currentTarget.files?.[0];
    event.currentTarget.value = "";
    if (!file) return;
    if (!returnPhotoTypes.includes(file.type) || !file.size || file.size > returnPhotoMaxBytes) {
      setError("Choose a JPEG, PNG, WebP, or GIF image up to 512 KB.");
      return;
    }

    const reader = new FileReader();
    reader.onloadend = () => {
      setReadingPhoto(false);
      if (typeof reader.result === "string") setPhoto(reader.result);
      else setError("Could not read this photo. Choose another file.");
    };
    setError("");
    setReadingPhoto(true);
    reader.readAsDataURL(file);
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (readingPhoto) return;
    const form = new FormData(event.currentTarget);
    try {
      requestReturn(order, String(form.get("reason") ?? ""), String(form.get("preferredResolution") ?? ""),
        String(form.get("details") ?? ""), photo);
    } catch (error) {
      setError(error instanceof Error && error.name !== "QuotaExceededError"
        ? error.message : "Could not save your request. Try removing the photo or choosing a smaller one.");
      return;
    }
    act(onSaved, editing ? "Return request updated." : "Return request submitted. Admin will contact you shortly.");
  }

  return <form className="stack" onSubmit={submit}>
    <h2 id="order-action-title">{editing ? "Edit return request" : "Report an issue"}</h2>
    <label>Reason
      <select name="reason" defaultValue={order.returnRequest?.reason ?? ""} required>
        <option value="" disabled>Select a reason</option>
        {returnReasons.map((reason) => <option key={reason}>{reason}</option>)}
      </select>
    </label>
    <label>Preferred Resolution
      <select name="preferredResolution" defaultValue={order.returnRequest?.preferredResolution ?? ""} required>
        <option value="" disabled>Select a preferred resolution</option>
        {Object.entries(preferredResolutionLabels).map(([value, label]) =>
          <option key={value} value={value}>{label}</option>)}
      </select>
    </label>
    <label>Additional details (optional)
      <textarea name="details" defaultValue={order.returnRequest?.details} maxLength={returnDetailsMaxLength} rows={3} />
    </label>
    <div className="field">
      <label>{photo ? "Replace photo" : "Photo (optional)"}
        <input type="file" accept={returnPhotoTypes.join(",")} disabled={readingPhoto}
          aria-describedby="order-action-description" onChange={readPhoto} />
      </label>
      <p className="muted text-sm" id="order-action-description">JPEG, PNG, WebP, or GIF up to 512 KB.</p>
      {readingPhoto && <p className="muted text-sm" role="status">Reading photo…</p>}
      {photo && <div className="field">
        <img className="return-photo" src={photo} alt="Attached return request photo" />
        <div><button type="button" className="text-link underline" disabled={readingPhoto}
          onClick={() => { setPhoto(undefined); setError(""); }}>Remove photo</button></div>
      </div>}
    </div>
    {error && <p className="callout error-text" role="alert">{error}</p>}
    <div className="row-actions justify-end">
      <button type="button" className="button neutral" onClick={onClose}>Go back</button>
      <button className="button" disabled={readingPhoto}>{editing ? "Save changes" : "Submit return request"}</button>
    </div>
  </form>;
}
