"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useRef, useState, useSyncExternalStore, type ReactNode } from "react";
import { ShoppingBag, ArrowUpRight, Sprout, Truck } from "lucide-react";
import { getStore, seedStore, setDemoUser, subscribe } from "../lib/storage";
import { seed } from "../lib/seed";
import { Admin } from "./admin";
import { Account } from "./account";
import { Basket, Catalog, History, PaymentDetails, ProductDetail } from "./shop";
import { PendingLabel, useAction } from "./shared";
import { api, errorMessage, MarketAPIError } from "../lib/api";
import type { CartChange, CheckoutInput, MarketCart, Order, Product, User } from "../lib/models";

const serverSnapshot = () => null;

export function Market({ path }: { path: string }) {
  const router = useRouter();
  const act = useAction();
  const snapshot = useSyncExternalStore(subscribe, getStore, serverSnapshot);
  const store = snapshot ?? seed;
  const [session, setSession] = useState<User | null>();
  const [sessionError, setSessionError] = useState("");
  const [catalog, setCatalog] = useState<Product[]>();
  const [product, setProduct] = useState<{ id: string; item?: Product; error?: string }>();
  const [catalogError, setCatalogError] = useState("");
  const [signingOut, setSigningOut] = useState(false);
  const [logoutError, setLogoutError] = useState("");
  const user = session ?? undefined;
  const [cart, setCart] = useState<MarketCart>();
  const [cartError, setCartError] = useState("");
  const [cartPending, setCartPending] = useState(false);
  const cartBusy = useRef(false);
  const [memberOrders, setMemberOrders] = useState<Order[]>();
  const [ordersError, setOrdersError] = useState("");
  const [ordersVersion, setOrdersVersion] = useState(0);
  const activeOrderCount = memberOrders?.filter(({ status }) =>
    status === "pending_payment" || status === "confirmed" || status === "processing" || status === "shipped" || status === "paid" || status === "return_requested").length ?? 0;
  const cartCount = cart?.items.reduce((sum, { quantity }) => sum + quantity, 0) ?? 0;
  const signedOut = useRef(false);
  const [section, id] = path.split("/");
  const role = section === "admin" ? "admin" : ["cart", "checkout", "orders", "payment-details"].includes(section) ? "member" : null;
  const blocked = role && user?.role !== role;

  useEffect(seedStore, []);
  useEffect(() => {
    const controller = new AbortController();
    api.session(controller.signal).then((account) => {
      if (controller.signal.aborted) return;
      setDemoUser(account);
      setSession(account);
    }).catch((error) => {
      if (!controller.signal.aborted) {
        setDemoUser(null);
        setSessionError(errorMessage(error));
      }
    });
    return () => controller.abort();
  }, []);
  useEffect(() => {
    const controller = new AbortController();
    const fail = (error: unknown) => {
      if (!controller.signal.aborted) setCatalogError(errorMessage(error));
    };
    if (!path) api.products(controller.signal).then((items) => {
      if (controller.signal.aborted) return;
      setCatalog(items);
      setCatalogError("");
    }).catch(fail);
    if (section === "products") api.product(id, controller.signal).then((item) => {
      if (!controller.signal.aborted) setProduct({ id, item: item ?? undefined });
    }).catch((error) => {
      if (!controller.signal.aborted) setProduct({ id, error: errorMessage(error) });
    });
    return () => controller.abort();
  }, [path, section, id]);
  useEffect(() => {
    if (session !== undefined && blocked && !signedOut.current) router.replace("/login");
  }, [session, blocked, router]);

  useEffect(() => {
    if (user?.role !== "member") return;
    const controller = new AbortController();
    api.cart(controller.signal).then((latest) => {
      if (controller.signal.aborted) return;
      setCart((current) => current && current.revision > latest.revision ? current : latest);
      setCartError("");
    }).catch((error) => {
      if (!controller.signal.aborted) setCartError(errorMessage(error));
    });
    return () => controller.abort();
  }, [user, section]);

  useEffect(() => {
    if (user?.role !== "member") return;
    const controller = new AbortController();
    api.orders(controller.signal).then((orders) => {
      if (controller.signal.aborted) return;
      setMemberOrders(orders);
      setOrdersError("");
    }).catch((error) => {
      if (!controller.signal.aborted) setOrdersError(errorMessage(error));
    });
    return () => controller.abort();
  }, [user, section, ordersVersion]);

  async function changeCart(id: string, change: CartChange) {
    if (cartBusy.current) return;
    cartBusy.current = true;
    setCartPending(true);
    try {
      setCart(await api.updateCart(id, change));
      setCartError("");
      if (change === "add") act(() => {}, "Added to your cart.");
      if (change === 0) act(() => {}, "Item removed.");
    } catch (error) {
      act(() => { throw new Error(errorMessage(error)); });
    } finally {
      cartBusy.current = false;
      setCartPending(false);
    }
  }

  async function placeOrder(input: CheckoutInput) {
    const { id } = await api.checkout(input).catch(async (error: unknown) => {
      if (error instanceof MarketAPIError && error.status === 409) {
        const latest = await api.cart().catch(() => undefined);
        if (latest) setCart(latest);
        setOrdersVersion((version) => version + 1);
      }
      throw error;
    });
    setCart((current) => current?.revision === input.revision
      ? { items: [], revision: input.revision + 1, totalCents: 0 } : current);
    setOrdersVersion((version) => version + 1);
    return id;
  }

  async function signOut() {
    setSigningOut(true);
    setLogoutError("");
    try {
      await api.logout();
      signedOut.current = true;
      setDemoUser(null);
      setSession(null);
      router.push("/");
    } catch (error) {
      setLogoutError(errorMessage(error));
    } finally {
      setSigningOut(false);
    }
  }

  let body: ReactNode;
  if (role && sessionError) body = <div className="wrap py-20" role="alert">{sessionError}</div>;
  else if (blocked) body = <div className="wrap py-20" role="status">{session === undefined ? "Checking your session…" : "Redirecting…"}</div>;
  else if (role === "admin" && user) body = <Admin path={path} store={store} userID={user.id} />;
  else if (path === "login" || path === "register") body = <Account registerMode={path === "register"} ready />;
  else if (path === "cart" || path === "checkout") body = cartError && !cart
    ? <div className="wrap py-20" role="alert">{cartError}</div>
    : <Basket key={path} cart={cart} checkoutMode={path === "checkout"} pending={cartPending}
        changeCart={changeCart} placeOrder={placeOrder} />;
  else if (path === "orders") body = ordersError
    ? <div className="wrap py-20" role="alert">{ordersError}</div>
    : memberOrders ? <History orders={memberOrders} instructions={store.settings.paymentInstructions}
        refreshOrders={() => setOrdersVersion((version) => version + 1)}
        cancelLiveOrder={async (id) => {
          try {
            await api.cancelOrder(id);
          } finally {
            setOrdersVersion((version) => version + 1);
          }
        }} />
    : <div className="wrap py-20" role="status">Loading orders…</div>;
  else if (section === "payment-details") body = <PaymentDetails settings={store.settings} orderId={id} order={store.orders.find((order) => order.id === id && order.userId === user?.id)} />;
  else if (section === "products") body = product?.id !== id
    ? <div className="wrap py-20" role="status">Loading product…</div>
    : product.error ? <div className="wrap py-20" role="alert">{product.error}</div>
    : <ProductDetail product={product.item} user={user} changeCart={changeCart} pending={cartPending} />;
  else body = <Catalog products={catalog} error={catalogError} user={user} changeCart={changeCart} pending={cartPending} />;

  return <>
    <a className="skip" href="#main">Skip to content</a>
    <header className="site-header">
      <div className="shop-service"><Truck size={15} aria-hidden /> Cash on delivery for member orders</div>
      <div className="wrap nav-row">
        <Link href="/" className="brand"><span className="brand-mark"><Sprout size={21} aria-hidden /></span> AMG Co-op Market</Link>
        <nav aria-label="Main navigation" className="nav-links">
          <Link href="/" aria-current={!path ? "page" : undefined}>Shop</Link>
          {user?.role === "admin" && <Link href="/admin" aria-current={role === "admin" ? "page" : undefined}>Admin</Link>}
          {user?.role === "member" && <>
            <Link href="/orders" aria-current={path === "orders" ? "page" : undefined}>
              My orders
              {activeOrderCount > 0 && <span className="nav-count">
                {activeOrderCount}<span className="sr-only"> active {activeOrderCount === 1 ? "order" : "orders"}</span>
              </span>}
            </Link>
            <Link href="/cart" aria-label={`Cart (${cartCount})`}><ShoppingBag size={17} aria-hidden /> <span>Cart</span> <span className="nav-count">{cartCount}</span></Link>
          </>}
          {user ? <button type="button" className="nav-sign" disabled={signingOut} onClick={signOut}>
            {signingOut ? <PendingLabel>Signing out…</PendingLabel> : "Sign out"}</button> :
            <Link href="/login" className="nav-sign">Sign in <ArrowUpRight size={15} aria-hidden /></Link>}
        </nav>
      </div>
    </header>
    <main id="main">{logoutError && <p className="wrap callout" role="alert">{logoutError}</p>}{body}</main>
    <footer>
      <div className="wrap footer-row">
        <div><Link href="/" className="brand"><Sprout size={21} aria-hidden /> AMG Co-op Market</Link>
          <p>© 2026 AMG Co-op Market</p></div>
        <nav aria-label="Footer navigation">
          <Link href="/#catalog">Browse products</Link>
          {user?.role === "member" ? <Link href="/orders">My orders</Link>
            : user?.role === "admin" ? <Link href="/admin">Admin</Link> : <Link href="/register">Member registration</Link>}
        </nav>
      </div>
    </footer>
  </>;
}
