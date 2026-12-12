"use client";

import { Fragment, useEffect, useRef, useState, type FormEvent } from "react";
import { Plus } from "lucide-react";
import { api, errorMessage, MarketAPIError } from "../lib/api";
import { downloadCsv } from "../lib/csv";
import {
  money, productCategories, type AdminProduct, type ProductInput, type StockAdjustmentInput, type StockHistory,
} from "../lib/models";
import { Empty, PendingLabel, ProductThumbnail, useAction } from "./shared";

function ProductForm({ product, saving, error, onSave, onClose }: {
  product?: AdminProduct;
  saving: boolean;
  error: string;
  onSave: (input: ProductInput) => void;
  onClose: () => void;
}) {
  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const fields = new FormData(event.currentTarget);
    const value = (key: string) => String(fields.get(key) ?? "").trim();
    onSave({
      name: value("name"), category: value("category"), description: value("description"),
      unit: value("unit"), price: value("price"), image: value("image"),
    });
  }

  return <form className="panel stack" onSubmit={submit}>
    <h2>{product ? "Edit product" : "Add product"}</h2>
    <div className="field-grid">
      <label>Product name<input name="name" defaultValue={product?.name} required maxLength={100} /></label>
      <label>Category<select name="category" defaultValue={product?.category ?? productCategories[0]} required>
        {productCategories.map((category) => <option key={category}>{category}</option>)}
      </select></label>
      <label>Price (PHP)<input name="price" inputMode="decimal" pattern="[0-9]+([.][0-9]{1,2})?"
        defaultValue={product?.price.toFixed(2)} placeholder="0.00" required /></label>
      <label>Selling unit<input name="unit" placeholder="e.g. 250 g" defaultValue={product?.unit} required maxLength={35} /></label>
    </div>
    <label>Description<textarea name="description" rows={3} defaultValue={product?.description} required maxLength={500} /></label>
    <label>Image reference<input name="image" defaultValue={product?.image} placeholder="/images/rice.webp"
      required maxLength={2048} aria-describedby="product-image-hint" /></label>
    <p id="product-image-hint" className="muted text-sm">Use an HTTPS image URL or a path beginning with a single slash.</p>
    {error && <p role="alert" className="callout error-text">{error}</p>}
    <div className="row-actions">
      <button className="button" disabled={saving}>{saving ? <PendingLabel>Saving…</PendingLabel> : "Save product"}</button>
      <button type="button" className="button secondary" disabled={saving} onClick={onClose}>Cancel</button>
    </div>
  </form>;
}

export function Products({ userID }: { userID: string }) {
  const act = useAction();
  const [products, setProducts] = useState<AdminProduct[]>();
  const [editing, setEditing] = useState<AdminProduct | null>();
  const [selectedStock, setSelectedStock] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [version, setVersion] = useState(0);
  const submission = useRef(false);

  useEffect(() => {
    const controller = new AbortController();
    api.adminProducts(controller.signal).then((items) => {
      if (!controller.signal.aborted) setProducts(items);
    }).catch((failure) => {
      if (!controller.signal.aborted) setError(errorMessage(failure));
    });
    return () => controller.abort();
  }, [version]);

  async function update(action: () => Promise<AdminProduct>, message: string) {
    if (submission.current) return;
    submission.current = true;
    setBusy(true);
    setError("");
    try {
      const saved = await action();
      setProducts((items) => items?.some(({ id }) => id === saved.id)
        ? items.map((item) => item.id === saved.id ? saved : item) : [...(items ?? []), saved]);
      setEditing(undefined);
      setVersion((current) => current + 1);
      act(() => {}, message);
    } catch (failure) {
      if (editing === undefined) act(() => { throw new Error(errorMessage(failure)); });
      else setError(errorMessage(failure));
    } finally {
      submission.current = false;
      setBusy(false);
    }
  }

  return <div className="stack mt-6">
    <div className="admin-product-toolbar row">
      <span className="muted">{products ? `${products.length} ${products.length === 1 ? "product" : "products"}` : "Catalog"}</span>
      <div className="row-actions">
        <button type="button" className="button secondary" disabled={!products} onClick={() => act(() => downloadCsv("inventory.csv",
          ["Product Name", "Category", "Price", "Stock", "Unit", "Availability"],
          (products ?? []).map((product) => [product.name, product.category, product.price, product.stock, product.unit,
            product.active ? "Active" : "Discontinued"])), "Inventory exported.")}>Export CSV</button>
        <button type="button" className="button" disabled={!products || busy} onClick={() => {
          setError("");
          setEditing(null);
          setSelectedStock(undefined);
        }}><Plus size={17} aria-hidden /> Add product</button>
      </div>
    </div>
    {error && editing === undefined && <div className="callout error-text" role="alert">{error}{!products && <>
      {" "}<button type="button" className="text-link" onClick={() => { setError(""); setVersion((current) => current + 1); }}>Try again</button>
    </>}</div>}
    {editing === null && <ProductForm saving={busy} error={error}
      onClose={() => { setEditing(undefined); setError(""); }}
      onSave={(input) => void update(() => api.createProduct(input), "Product saved.")} />}
    {!products && !error && <p role="status">Loading products…</p>}
    {products?.length === 0 && <Empty>No products in the catalog.</Empty>}
    {products?.map((product) => <Fragment key={product.id}>
      <article className="panel admin-product-row row">
        <div className="admin-product-identity">
          <ProductThumbnail source={product.image} />
          <div>
            <h2>{product.name}</h2>
            <p className="muted text-sm">{product.category} · {money(product.price)} / {product.unit}</p>
            <p className="admin-product-status"><span className={`status ${product.active ? "member-approved" : "status-cancelled"}`}>
              {product.active ? "Active" : "Discontinued"}</span><span>{product.stock} in stock</span></p>
          </div>
        </div>
        <div className="row-actions">
          <button type="button" className="button secondary" disabled={busy} aria-expanded={editing?.id === product.id} onClick={() => {
            setError("");
            setEditing(editing?.id === product.id ? undefined : product);
            setSelectedStock(undefined);
          }}>Edit</button>
          <button type="button" className="button secondary" disabled={busy} aria-expanded={selectedStock === product.id} onClick={() => {
            setEditing(undefined);
            setSelectedStock(selectedStock === product.id ? undefined : product.id);
          }}>Manage stock</button>
          <button type="button" className="button secondary" disabled={busy} onClick={() => {
            setEditing(undefined);
            setSelectedStock(undefined);
            void update(() => api.setProductAvailability(product.id, !product.active), product.active ? "Product discontinued." : "Product relisted.");
          }}>{product.active ? "Discontinue" : "Relist"}</button>
        </div>
      </article>
      {editing?.id === product.id && <ProductForm product={editing} saving={busy} error={error}
        onClose={() => { setEditing(undefined); setError(""); }}
        onSave={(input) => void update(() => api.editProduct(product.id, input), "Product saved.")} />}
      {selectedStock === product.id && <StockPanel product={product} userID={userID}
        onClose={() => setSelectedStock(undefined)} onAdjusted={() => setVersion((current) => current + 1)} />}
    </Fragment>)}
  </div>;
}

function StockPanel({ product, userID, onClose, onAdjusted }: {
  product: AdminProduct;
  userID: string;
  onClose: () => void;
  onAdjusted: () => void;
}) {
  const key = `market:stock:${userID}:${product.id}`;
  const id = product.id;
  const [draft, setDraft] = useState<StockAdjustmentInput>();
  const [draftReady, setDraftReady] = useState(false);
  const [deltaInput, setDeltaInput] = useState("");
  const [reasonInput, setReasonInput] = useState("");
  const [version, setVersion] = useState(0);
  const [saving, setSaving] = useState(false);
  const [feedback, setFeedback] = useState("");
  const [error, setError] = useState("");
  const [history, setHistory] = useState<StockHistory>();
  const [historyError, setHistoryError] = useState("");
  const [loadingMore, setLoadingMore] = useState(false);
  const loadingRequest = useRef<AbortController | undefined>(undefined);
  const submitting = useRef(false);

  useEffect(() => {
    try {
      const saved = sessionStorage.getItem(key);
      if (saved) {
        const stored = JSON.parse(saved) as StockAdjustmentInput;
        if (typeof stored.requestId !== "string" || typeof stored.reason !== "string" || !Number.isInteger(stored.delta)) {
          throw new Error("Invalid saved adjustment.");
        }
        setDraft(stored);
      }
      setDraftReady(true);
    } catch {
      setError("Saved adjustments could not be loaded. Enable session storage and reopen this panel.");
    }
  }, [key]);

  useEffect(() => {
    const controller = new AbortController();
    api.stockHistory(id, controller.signal).then((page) => {
      if (!controller.signal.aborted) {
        setHistory(page);
        setHistoryError("");
      }
    }).catch((failure) => {
      if (!controller.signal.aborted) setHistoryError(errorMessage(failure));
    });
    return () => {
      controller.abort();
      loadingRequest.current?.abort();
    };
  }, [id, version]);

  async function moreHistory() {
    if (!history?.nextBefore || loadingRequest.current) return;
    const controller = new AbortController();
    loadingRequest.current = controller;
    setLoadingMore(true);
    try {
      const page = await api.stockHistory(id, controller.signal, history.nextBefore);
      if (!controller.signal.aborted) {
        setHistory({ items: [...history.items, ...page.items], nextBefore: page.nextBefore });
        setHistoryError("");
      }
    } catch (failure) {
      if (!controller.signal.aborted) setHistoryError(errorMessage(failure));
    } finally {
      loadingRequest.current = undefined;
      setLoadingMore(false);
    }
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!draftReady || submitting.current) return;
    const delta = Number(deltaInput);
    const reason = reasonInput.trim();
    if (!draft && (!Number.isInteger(delta) || delta === 0 || !reason)) {
      setError("Enter a nonzero whole number of units and a reason.");
      return;
    }
    setError("");
    setFeedback("");
    let input = draft;
    if (!input) {
      try {
        input = { requestId: crypto.randomUUID(), delta, reason };
        sessionStorage.setItem(key, JSON.stringify(input));
        setDraft(input);
      } catch {
        setError("Could not save this adjustment for retry. Check the browser’s session storage settings.");
        return;
      }
    }
    submitting.current = true;
    setSaving(true);
    try {
      await api.adjustStock(id, input);
      sessionStorage.removeItem(key);
      setDraft(undefined);
      setDeltaInput("");
      setReasonInput("");
      setHistory(undefined);
      onAdjusted();
      setVersion((current) => current + 1);
      setFeedback("Stock adjustment recorded.");
    } catch (failure) {
      if (failure instanceof MarketAPIError && [400, 404, 409].includes(failure.status)) {
        try {
          sessionStorage.removeItem(key);
          setDraft(undefined);
        } catch {
          setError("Could not clear the saved submission. Check the browser’s session storage settings.");
          return;
        }
      }
      setError(errorMessage(failure));
    } finally {
      submitting.current = false;
      setSaving(false);
    }
  }

  return <section className="panel stack stock-panel" aria-label={`Manage stock for ${product.name}`}>
    <div className="row">
      <div><h2>Stock for {product.name}</h2><p className="muted">{product.stock} units available</p></div>
      <button type="button" className="button secondary" disabled={saving} onClick={onClose}>Close stock panel</button>
    </div>
    <form className="stack" onSubmit={submit}>
      <div className="field-grid">
        <label>Stock change<input name="delta" type="number" step="1" placeholder="e.g. 5 or -3"
          disabled={Boolean(draft) || !draftReady} value={draft?.delta ?? deltaInput} onChange={(event) => setDeltaInput(event.target.value)} required /></label>
        <label>Reason<input name="reason" maxLength={500} placeholder="e.g. Delivery received"
          disabled={Boolean(draft) || !draftReady} value={draft?.reason ?? reasonInput} onChange={(event) => setReasonInput(event.target.value)} required /></label>
      </div>
      {draft && !saving && <p className="muted">Retry this submission to confirm the recorded adjustment.</p>}
      {error && <p className="callout error-text" role="alert">{error}</p>}
      {feedback && <p className="callout" role="status">{feedback}</p>}
      <div><button className="button" disabled={saving || !draftReady}>{saving ? <PendingLabel>Submitting…</PendingLabel>
        : draft ? "Retry adjustment" : "Record adjustment"}</button></div>
    </form>
    <div className="stock-history stack">
      <h3>Adjustment history</h3>
      {historyError && <p className="callout error-text" role="alert">{historyError}{" "}
        <button type="button" className="text-link" onClick={() => setVersion((current) => current + 1)}>Refresh history</button></p>}
      {!history && !historyError && <p role="status">Loading history…</p>}
      {history?.items.length === 0 && <p className="muted">No adjustments recorded.</p>}
      {history && history.items.length > 0 && <ul className="stock-history-list">
        {history.items.map((item) => <li key={item.id}>
          <div><strong>{item.delta > 0 ? "+" : ""}{item.delta} units</strong> · {item.resultingStock} after adjustment
            <p>{item.reason}</p></div>
          <div className="muted text-sm"><time dateTime={item.createdAt}>{new Date(item.createdAt).toLocaleString("en-PH")}</time>
            <p>Administrator {item.actorId}</p></div>
        </li>)}
      </ul>}
      {history?.nextBefore && <div><button type="button" className="button secondary" disabled={loadingMore || saving}
        onClick={() => void moreHistory()}>Load older adjustments</button></div>}
    </div>
  </section>;
}
