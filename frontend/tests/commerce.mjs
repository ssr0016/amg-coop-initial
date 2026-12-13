import assert from "node:assert/strict";
import { randomBytes } from "node:crypto";
import { readFile } from "node:fs/promises";
import { PDFDocument } from "pdf-lib";
import { chromium } from "playwright";

const baseURL = process.env.MARKET_TEST_URL ?? "http://localhost:3000";
const headers = { Origin: new URL(baseURL).origin };
const adminEmail = process.env.ADMIN_EMAIL;
const adminPassword = process.env.ADMIN_PASSWORD;
assert.ok(adminEmail && adminPassword, "Export the seeded ADMIN_EMAIL and ADMIN_PASSWORD.");

const browser = await chromium.launch({ executablePath: process.env.MARKET_CHROMIUM });
try {
  const admin = await browser.newContext({ baseURL });
  const guest = await browser.newContext({ baseURL });
  const member = await browser.newContext({ baseURL });
  const other = await browser.newContext({ baseURL });

  async function send(context, path, data, method = "POST") {
    return context.request.fetch(`/api/${path}`, { method, headers, data });
  }
  async function read(context, path) {
    const response = await context.request.get(`/api/${path}`);
    assert.equal(response.status(), 200, `Read ${path}`);
    return response.json();
  }
  async function approve(context) {
    const suffix = randomBytes(6).toString("hex");
    const credentials = { email: `commerce-${suffix}@example.test`, password: randomBytes(16).toString("hex") };
    assert.equal((await send(context, "auth/register", {
      ...credentials, name: `Commerce Test ${suffix} 李`, memberId: `COM-${suffix}`, contact: "09171234567",
    })).status(), 201);
    const accounts = await read(admin, "admin/members");
    const account = accounts.find(({ email }) => email === credentials.email);
    assert.ok(account);
    assert.equal((await send(admin, `admin/members/${account.id}`, { status: "approved" }, "PATCH")).status(), 200);
    assert.equal((await send(context, "auth/login", credentials)).status(), 200);
    return credentials;
  }
  async function quantity(context, productId, count) {
    const response = await send(context, `cart/${productId}`, { quantity: count }, "PATCH");
    assert.equal(response.status(), 200, `Set ${productId} quantity to ${count}`);
    return response.json();
  }
  const address = "123 Test Street, Quezon City";
  function checkout(context, { revision, totalCents }, deliveryAddress = address) {
    return send(context, "checkout", { revision, totalCents, address: deliveryAddress });
  }

  assert.equal((await guest.request.get("/api/cart")).status(), 401);
  assert.equal((await send(admin, "auth/login", { email: adminEmail, password: adminPassword })).status(), 200);
  assert.equal((await admin.request.get("/api/cart")).status(), 403);
  const credentials = await approve(member);
  await approve(other);
  assert.equal((await member.request.get("/api/admin/orders")).status(), 403);

  const [rice, coffee] = await read(member, "products");
  assert.ok(rice.stock >= 3 && coffee.stock >= 2, "Use a fresh disposable catalog.");
  const page = await member.newPage();
  const pageErrors = [];
  page.on("pageerror", (error) => pageErrors.push(error.message));
  await page.goto(`/products/${rice.id}`);
  await page.getByRole("button", { name: "Add to cart", exact: true }).click();
  await page.getByRole("link", { name: "Cart (1)", exact: true }).click();
  const quantityInput = page.getByRole("spinbutton", { name: `Quantity for ${rice.name}` });
  const changed = page.waitForResponse((response) => response.request().method() === "PATCH" && response.ok());
  await quantityInput.fill("2");
  await changed;
  await page.getByRole("link", { name: "Cart (2)", exact: true }).waitFor();

  const secondSession = await browser.newContext({ baseURL });
  assert.equal((await send(secondSession, "auth/login", credentials)).status(), 200);
  const reviewed = await read(secondSession, "cart");
  assert.equal(reviewed.items[0].quantity, 2);
  assert.deepEqual((await read(other, "cart")).items, []);
  assert.equal((await member.request.patch(`/api/cart/${rice.id}`, { data: { quantity: 1 } })).status(), 403);
  assert.equal((await checkout(member, reviewed, " ")).status(), 400);
  assert.equal((await checkout(member, { ...reviewed, totalCents: reviewed.totalCents - 1 })).status(), 409);
  assert.equal((await read(member, `products/${rice.id}`)).stock, rice.stock);
  console.log("PASS cart persistence across sessions, member ownership, Origin checking, and server-side checkout validation");

  await page.getByRole("link", { name: "Checkout", exact: true }).click();
  await page.getByLabel("Delivery address", { exact: true }).fill(address);
  await page.getByRole("button", { name: "Place order", exact: true }).click();
  await page.getByRole("heading", { name: "Order placed", exact: true }).waitFor();
  await page.getByRole("link", { name: "Cart (0)", exact: true }).waitFor();
  await page.getByRole("link", { name: "View my orders", exact: true }).click();
  await page.getByText("View order details", { exact: true }).click();
  await page.getByText(address, { exact: true }).waitFor();
  const [created] = await read(member, "orders");
  assert.equal(created.total, reviewed.totalCents / 100);
  assert.equal(created.items[0].price, rice.price);
  assert.equal(created.items[0].quantity, 2);
  assert.equal(created.paymentMethod, "cod");
  const receiptPath = `orders/${created.id}/receipt`;
  assert.equal((await member.request.get(`/api/${receiptPath}`)).status(), 404);
  assert.equal(await page.getByRole("button", { name: "View Receipt", exact: true }).count(), 0);
  assert.equal((await read(member, `products/${rice.id}`)).stock, rice.stock - 2);

  const replay = await checkout(secondSession, reviewed);
  assert.equal(replay.status(), 200);
  assert.equal((await replay.json()).id, created.id);
  assert.equal((await checkout(secondSession, reviewed, "Different address")).status(), 409);
  assert.equal((await read(member, "orders")).length, 1);
  assert.deepEqual(await read(other, "orders"), []);
  const adminPage = await admin.newPage();
  await adminPage.goto("/admin/orders");
  const orderCard = adminPage.getByRole("article").filter({ hasText: created.id.slice(0, 8).toUpperCase() });
  await orderCard.getByRole("button", { name: "View order", exact: true }).click();
  await orderCard.getByText(address, { exact: true }).waitFor();
  const badgeColor = (badge) => badge.evaluate((element) => getComputedStyle(element).backgroundColor);
  const confirmedColor = await badgeColor(orderCard.getByText("Confirmed", { exact: true }));
  console.log("PASS checkout UI, durable checkout, replay, member history, and admin queue");

  const update = (context, id, data) => send(context, `admin/orders/${id}`, data, "PATCH");
  assert.equal((await update(member, created.id, { status: "processing", expectedStatus: "confirmed" })).status(), 403);
  assert.equal((await update(admin, created.id, {
    status: "completed", expectedStatus: "confirmed", cashCollected: true,
  })).status(), 409);
  assert.equal((await send(other, `orders/${created.id}/cancel`, undefined, "PATCH")).status(), 404);
  await orderCard.getByRole("button", { name: "Start processing" }).click();
  const processingColor = await badgeColor(orderCard.getByText("Processing", { exact: true }));
  assert.equal((await send(member, `orders/${created.id}/cancel`, undefined, "PATCH")).status(), 409);
  const tracking = "AMG-TEST-TRACK";
  await orderCard.getByRole("textbox", { name: "Tracking reference" }).fill(tracking);
  await orderCard.getByRole("button", { name: "Mark shipped" }).click();
  const shippedColor = await badgeColor(orderCard.getByText("Shipped", { exact: true }));
  assert.equal((await update(admin, created.id, { status: "completed", expectedStatus: "shipped" })).status(), 400);
  assert.equal((await update(admin, created.id, { status: "cancelled", expectedStatus: "shipped" })).status(), 409);
  await orderCard.getByRole("checkbox", { name: "Order delivered and cash collected" }).check();
  await orderCard.getByRole("button", { name: "Complete delivery" }).click();
  const completedColor = await badgeColor(orderCard.getByText("Completed", { exact: true }));
  assert.equal(new Set([confirmedColor, processingColor, shippedColor, completedColor]).size, 4);
  await page.reload();
  await page.getByText("View order details", { exact: true }).click();
  await page.getByText(tracking, { exact: true }).waitFor();
  await page.getByText("Cash collected on delivery.", { exact: true }).waitFor();
  assert.ok((await read(member, "orders"))[0].cashCollectedAt);
  console.log("PASS authorized COD fulfillment, shipment tracking, and recorded cash collection");

  assert.equal((await other.request.get(`/api/${receiptPath}`)).status(), 404);
  assert.equal((await guest.request.get(`/api/${receiptPath}`)).status(), 401);
  assert.equal((await admin.request.get(`/api/${receiptPath}`)).status(), 403);
  const originalReceipt = await read(member, receiptPath);
  assert.equal(originalReceipt.totalCents, String(reviewed.totalCents));
  assert.deepEqual(originalReceipt.items, [{
    name: rice.name, quantity: 2, unitCents: String(Math.round(rice.price * 100)),
    lineCents: String(reviewed.totalCents),
  }]);
  assert.equal(originalReceipt.refund, undefined);

  async function checkPDF(orderPage, dialog, button, filenameSuffix, title) {
    const pendingDownload = orderPage.waitForEvent("download");
    await dialog.getByRole("button", { name: button, exact: true }).click();
    const download = await pendingDownload;
    assert.ok(download.suggestedFilename().endsWith(filenameSuffix));
    const pdf = await PDFDocument.load(await readFile(await download.path()));
    assert.equal(pdf.getPageCount(), 1);
    assert.ok(pdf.getTitle()?.startsWith(title));
  }

  await page.getByRole("button", { name: "View Receipt", exact: true }).click();
  const receiptDialog = page.getByRole("dialog", { name: "Payment receipt" });
  await receiptDialog.getByText(rice.name, { exact: true }).waitFor();
  await receiptDialog.getByText(originalReceipt.buyer, { exact: true }).waitFor();
  await checkPDF(page, receiptDialog, "Download PDF", "-receipt.pdf", "Payment receipt");
  await receiptDialog.getByRole("button", { name: "Close", exact: true }).click();
  console.log("PASS owner-only payment receipt preview and PDF download");

  const returnStarted = Date.now();
  await page.getByRole("button", { name: "Request a return", exact: true }).click();
  await page.getByLabel("Return reason", { exact: true }).fill("Items damaged in transit");
  await page.getByRole("button", { name: "Submit return request", exact: true }).click();
  await page.getByText("Return request submitted.", { exact: true }).waitFor();
  assert.ok(Date.now() - returnStarted < 120_000);
  const secondPage = await secondSession.newPage();
  await secondPage.goto("/orders");
  await secondPage.getByRole("region", { name: "Return status" }).getByText("Return pending", { exact: true }).waitFor();
  const [submitted] = await read(secondSession, "orders");
  assert.equal(submitted.returnCase.reason, "Items damaged in transit");

  await adminPage.getByRole("button", { name: "Returns", exact: true }).click();
  await adminPage.getByLabel("Filter returns by status").selectOption("pending");
  await adminPage.getByRole("button", { name: "View return", exact: true }).click();
  const returnDetail = adminPage.getByRole("article", { name: "Return details" });
  await returnDetail.getByLabel("Returned items physically received").check();
  await returnDetail.getByRole("button", { name: "Approve return", exact: true }).click();
  await returnDetail.getByRole("button", { name: "Record refund payment", exact: true }).waitFor();

  const refundPesos = (reviewed.totalCents / 100).toFixed(2);
  const refundReference = `COD-QA-${randomBytes(4).toString("hex")}`;
  const paidAt = new Date().toISOString();
  await returnDetail.getByLabel("Amount paid (PHP)", { exact: true }).fill(refundPesos);
  await returnDetail.getByLabel("Payment method", { exact: true }).selectOption("cash");
  await returnDetail.getByLabel("Receipt or transaction reference", { exact: true }).fill(refundReference);
  await returnDetail.getByLabel("Payment date and time").fill(paidAt);
  await returnDetail.getByRole("button", { name: "Record refund payment", exact: true }).click();
  await returnDetail.getByLabel("Payment action").selectOption("correct");
  const correctedReference = `${refundReference}-CORRECTED`;
  await returnDetail.getByLabel("Receipt or transaction reference", { exact: true }).fill(correctedReference);
  await returnDetail.getByLabel("Reason for correction").fill("Receipt transcription corrected");
  await returnDetail.getByRole("button", { name: "Save payment correction", exact: true }).click();
  await returnDetail.getByText("Payment details corrected", { exact: true }).waitFor();

  await returnDetail.getByLabel("Amount paid (PHP)", { exact: true }).fill(refundPesos);
  await returnDetail.getByLabel("Receipt or transaction reference", { exact: true }).fill(correctedReference);
  await returnDetail.getByRole("button", { name: "Confirm reconciliation", exact: true }).click();
  await returnDetail.getByRole("region", { name: "Return audit history" }).getByText("Refund reconciled", { exact: true }).waitFor();
  await adminPage.getByLabel("Filter returns by status").selectOption("awaiting_reconciliation");
  await adminPage.getByText("No returns match this status.", { exact: true }).waitFor();
  await secondPage.reload();
  await secondPage.getByRole("region", { name: "Return status" }).getByText("Refund paid", { exact: true }).waitFor();
  const [afterRefund] = await read(secondSession, "orders");
  assert.equal(afterRefund.status, "completed");
  assert.equal(afterRefund.cashCollectedAt, submitted.cashCollectedAt);
  assert.deepEqual(afterRefund.items, created.items);
  assert.equal(afterRefund.returnCase.approvedAmountCents, String(reviewed.totalCents));
  assert.ok(!JSON.stringify(afterRefund).includes(refundReference));
  const { refund, ...retainedReceipt } = await read(secondSession, receiptPath);
  assert.deepEqual(retainedReceipt, originalReceipt);
  assert.equal(refund.amountCents, String(reviewed.totalCents));
  assert.equal(new Date(refund.paidAt).toISOString(), paidAt);
  assert.equal(Object.keys(refund).length, 2);
  await secondPage.getByRole("button", { name: "View Receipt", exact: true }).click();
  const refundedDialog = secondPage.getByRole("dialog", { name: "Payment receipt" });
  await checkPDF(secondPage, refundedDialog, "Download Refund Confirmation", "-refund-confirmation.pdf", "Refund confirmation");
  await refundedDialog.getByRole("button", { name: "Close", exact: true }).click();
  assert.deepEqual(await read(other, "orders"), []);
  assert.equal((await read(member, `products/${rice.id}`)).stock, rice.stock - 2);
  console.log("PASS live COD return, approval, refund recording and correction, reconciliation, and member privacy");

  const remaining = rice.stock - 2;
  await quantity(member, coffee.id, 1);
  const memberCart = await quantity(member, rice.id, remaining);
  await quantity(other, coffee.id, 1);
  const otherCart = await quantity(other, rice.id, remaining);
  assert.equal((await checkout(member, { ...memberCart, revision: memberCart.revision - 1 })).status(), 409);
  const results = await Promise.all([checkout(member, memberCart), checkout(other, otherCart)]);
  assert.deepEqual(results.map((result) => result.status()).sort(), [201, 409]);
  assert.equal((await read(member, `products/${rice.id}`)).stock, 0);
  const memberWon = results[0].status() === 201;
  assert.equal((await read(member, `products/${coffee.id}`)).stock, coffee.stock - 1);
  const loser = memberWon ? other : member;
  const losingCart = await read(loser, "cart");
  const expected = memberWon ? otherCart : memberCart;
  const quantities = (cart) => cart.items.map(({ product, quantity }) => [product.id, quantity]);
  assert.equal(losingCart.revision, expected.revision);
  assert.equal(losingCart.totalCents, expected.totalCents);
  assert.deepEqual(quantities(losingCart), quantities(expected));
  await quantity(loser, rice.id, 0);
  assert.ok(!(await read(loser, "cart")).items.some(({ product }) => product.id === rice.id));
  assert.deepEqual(pageErrors, []);
  console.log("PASS concurrent checkout, no overselling, and intact losing cart");

  const winner = memberWon ? member : other;
  const winnerResult = results[memberWon ? 0 : 1];
  const { id: cancellable } = await winnerResult.json();
  const cancellations = await Promise.all([
    send(winner, `orders/${cancellable}/cancel`, undefined, "PATCH"),
    update(admin, cancellable, { status: "cancelled", expectedStatus: "confirmed" }),
  ]);
  assert.deepEqual(cancellations.map((result) => result.status()), [204, 204]);
  assert.equal((await read(member, `products/${rice.id}`)).stock, remaining);
  assert.equal((await read(member, `products/${coffee.id}`)).stock, coffee.stock);
  assert.equal((await read(winner, "orders")).find(({ id }) => id === cancellable).status, "cancelled");
  console.log("PASS concurrent cancellation restores all order lines exactly once");
  await adminPage.goto("/admin/products");
  const productName = `QA Rice ${randomBytes(3).toString("hex")}`;
  await adminPage.getByRole("button", { name: "Add product", exact: true }).click();
  await adminPage.getByLabel("Product name", { exact: true }).fill(productName);
  await adminPage.getByLabel("Price (PHP)", { exact: true }).fill("165.50");
  await adminPage.getByLabel("Selling unit", { exact: true }).fill("2 kg");
  await adminPage.getByLabel("Description", { exact: true }).fill("Test item for the cooperative catalog.");
  await adminPage.getByLabel("Image reference", { exact: true }).fill("/images/rice.webp");
  await adminPage.getByRole("button", { name: "Save product", exact: true }).click();
  const productRow = adminPage.getByRole("article").filter({ hasText: productName });
  await productRow.getByText("0 in stock", { exact: true }).waitFor();
  const qaProduct = (await read(guest, "products")).find(({ name }) => name === productName);
  assert.ok(qaProduct);
  assert.equal(qaProduct.price, 165.5);

  const shopper = await winner.newPage();
  await shopper.goto(`/products/${qaProduct.id}`);
  await shopper.getByRole("heading", { name: productName, exact: true }).waitFor();
  await shopper.getByRole("button", { name: "Out of stock", exact: true }).waitFor();

  const adjustmentPath = `admin/products/${qaProduct.id}/stock-adjustments`;
  const adjustmentRoute = `**/api/${adjustmentPath}`;
  let interruptedRequest;
  const loseResponse = async (route) => {
    if (route.request().method() !== "POST") return route.continue();
    const result = await route.fetch();
    interruptedRequest = { status: result.status(), input: route.request().postDataJSON() };
    await route.abort();
  };
  await adminPage.route(adjustmentRoute, loseResponse);
  await productRow.getByRole("button", { name: "Manage stock" }).click();
  await adminPage.getByLabel("Stock change", { exact: true }).fill("10");
  await adminPage.getByLabel("Reason", { exact: true }).fill("Delivery received");
  await adminPage.getByRole("button", { name: "Record adjustment" }).click();
  await adminPage.getByRole("button", { name: "Retry adjustment" }).waitFor();
  assert.equal(interruptedRequest.status, 201);
  await adminPage.unroute(adjustmentRoute, loseResponse);
  await adminPage.reload();
  await productRow.getByRole("button", { name: "Manage stock" }).click();
  const replayed = adminPage.waitForResponse((response) => response.url().endsWith(adjustmentPath) && response.request().method() === "POST");
  await adminPage.getByRole("button", { name: "Retry adjustment" }).click();
  const adjustmentReplay = await replayed;
  assert.equal(adjustmentReplay.status(), 200);
  assert.deepEqual(adjustmentReplay.request().postDataJSON(), interruptedRequest.input);
  await adminPage.getByText("Stock adjustment recorded.", { exact: true }).waitFor();
  assert.equal((await read(admin, adjustmentPath)).items.length, 1);
  assert.equal((await read(guest, `products/${qaProduct.id}`)).stock, 10);
  console.log("PASS live admin product creation and adjustment replay after a lost response and tab reload");

  const originalCart = await quantity(winner, qaProduct.id, 1);
  const originalResult = await checkout(winner, originalCart);
  assert.equal(originalResult.status(), 201);
  const originalOrderID = (await originalResult.json()).id;
  await quantity(winner, qaProduct.id, 1);
  await shopper.goto("/checkout");
  await shopper.getByLabel("Delivery address", { exact: true }).fill(address);

  const updatedName = `${productName} 2 kg`;
  await productRow.getByRole("button", { name: "Edit", exact: true }).click();
  await adminPage.getByLabel("Product name", { exact: true }).fill(updatedName);
  await adminPage.getByLabel("Price (PHP)", { exact: true }).fill("175.25");
  await adminPage.getByRole("button", { name: "Save product", exact: true }).click();
  const updatedRow = adminPage.getByRole("article").filter({ hasText: updatedName });
  await updatedRow.getByRole("heading", { name: updatedName, exact: true }).waitFor();
  await page.goto("/");
  await page.getByRole("searchbox", { name: "Search products" }).fill(updatedName);
  await page.getByRole("link", { name: updatedName, exact: true }).click();
  await page.getByRole("heading", { name: updatedName, exact: true }).waitFor();

  await shopper.getByRole("button", { name: "Place order", exact: true }).click();
  await shopper.getByRole("alert").getByText(/Prices changed/).waitFor();
  assert.equal(await shopper.getByLabel("Delivery address", { exact: true }).inputValue(), address);
  assert.equal((await read(winner, "cart")).totalCents, 17525);
  let originalOrder = (await read(winner, "orders")).find(({ id }) => id === originalOrderID);
  assert.equal(originalOrder.items[0].name, productName);
  assert.equal(originalOrder.items[0].price, 165.5);
  await shopper.getByRole("button", { name: "Place order", exact: true }).click();
  await shopper.getByRole("heading", { name: "Order placed", exact: true }).waitFor();
  console.log("PASS shopper-visible edits, stale checkout review, and original order price and name");

  await quantity(winner, qaProduct.id, 1);
  await quantity(winner, coffee.id, 1);
  await updatedRow.getByRole("button", { name: "Discontinue", exact: true }).click();
  await updatedRow.getByText("Discontinued", { exact: true }).waitFor();
  assert.equal((await guest.request.get(`/api/products/${qaProduct.id}`)).status(), 404);
  await shopper.goto("/cart");
  const unavailableLine = shopper.locator(".line-item").filter({ hasText: updatedName });
  await unavailableLine.getByText("Unavailable", { exact: true }).waitFor();
  await unavailableLine.getByRole("button", { name: "Remove" }).click();
  await unavailableLine.waitFor({ state: "detached" });
  assert.deepEqual((await read(winner, "cart")).items.map(({ product }) => product.id), [coffee.id]);

  for (let attempt = 0; attempt < 2; attempt += 1) {
    assert.equal((await send(winner, `orders/${originalOrderID}/cancel`, undefined, "PATCH")).status(), 204);
  }
  assert.equal((await guest.request.get(`/api/products/${qaProduct.id}`)).status(), 404);
  await updatedRow.getByRole("button", { name: "Relist", exact: true }).click();
  await updatedRow.getByText("Active", { exact: true }).waitFor();
  assert.equal((await read(guest, `products/${qaProduct.id}`)).stock, 9);
  originalOrder = (await read(winner, "orders")).find(({ id }) => id === originalOrderID);
  assert.equal(originalOrder.items[0].name, productName);
  assert.equal(originalOrder.status, "cancelled");
  assert.equal((await read(admin, adjustmentPath)).items.length, 1);
  console.log("PASS discontinue and relist, mixed-cart cleanup, and one-time restoration while off sale");

  await quantity(winner, qaProduct.id, 8);
  await updatedRow.getByRole("button", { name: "Manage stock" }).click();
  await adminPage.getByLabel("Stock change", { exact: true }).fill("-7");
  await adminPage.getByLabel("Reason", { exact: true }).fill("Damaged stock");
  await adminPage.getByRole("button", { name: "Record adjustment" }).click();
  await adminPage.getByText("Stock adjustment recorded.", { exact: true }).waitFor();
  await shopper.reload();
  await unavailableLine.getByText("Only 2 in stock", { exact: true }).waitFor();
  assert.equal(await shopper.getByRole("link", { name: "Checkout", exact: true }).count(), 0);
  const reduce = shopper.waitForResponse((response) => response.url().endsWith(`cart/${qaProduct.id}`) && response.request().method() === "PATCH");
  await unavailableLine.getByRole("spinbutton").fill("3");
  assert.equal((await reduce).status(), 200);
  assert.equal((await read(winner, "cart")).items.length, 2);
  assert.deepEqual(pageErrors, []);
  console.log("PASS saved cart quantity can be reduced after a stock drop");
} finally {
  await browser.close();
}
