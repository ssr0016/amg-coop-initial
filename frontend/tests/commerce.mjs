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
  await page.getByLabel(`Return quantity for ${rice.name} (up to 2)`, { exact: true }).fill("2");
  await page.getByLabel("Return reason", { exact: true }).fill("Items damaged in transit");
  const damagePhoto = {
    name: "damage.png", mimeType: "image/png",
    buffer: Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+c7ioAAAAASUVORK5CYII=", "base64"),
  };
  await page.getByLabel(/Damage photo/).setInputFiles(damagePhoto);
  await page.getByRole("button", { name: "Submit return request", exact: true }).click();
  await page.getByText("Return request submitted.", { exact: true }).waitFor();
  assert.ok(Date.now() - returnStarted < 120_000);
  const secondPage = await secondSession.newPage();
  await secondPage.goto("/orders");
  await secondPage.getByRole("region", { name: "Return status" }).getByText("Return pending", { exact: true }).waitFor();
  const [submitted] = await read(secondSession, "orders");
  assert.equal(submitted.returnCase.reason, "Items damaged in transit");
  assert.equal(submitted.returnCase.items[0].requestedQuantity, 2);

  await adminPage.getByRole("button", { name: "Returns", exact: true }).click();
  await adminPage.getByLabel("Filter returns by status").selectOption("pending");
  await adminPage.getByRole("button", { name: "View return", exact: true }).click();
  const returnDetail = adminPage.getByRole("article", { name: "Return details" });
  await returnDetail.getByText("Case messages", { exact: true }).click();
  const staffThread = returnDetail.getByRole("region", { name: "Case messages" });
  const intakePhoto = staffThread.getByRole("link", { name: /View photo/ });
  await intakePhoto.waitFor();
  const photoPath = await intakePhoto.getAttribute("href");
  assert.deepEqual(await (await admin.request.get(photoPath)).body(), damagePhoto.buffer);
  const orderMessagesPath = `/api/orders/${created.id}/return/messages`;
  const messageID = photoPath.split("/").at(-2);
  assert.equal((await other.request.get(`${orderMessagesPath}/${messageID}/photo`)).status(), 404);
  await staffThread.getByLabel("Message type", { exact: true }).selectOption("drop_off");
  const instructions = "Bring the affected items to the service desk before 5 PM.";
  await staffThread.getByLabel("Message", { exact: true }).fill(instructions);
  await staffThread.getByRole("button", { name: "Send message", exact: true }).click();
  await staffThread.getByText(instructions, { exact: true }).waitFor();
  await secondPage.getByText("Case messages", { exact: true }).click();
  const memberThread = secondPage.getByRole("region", { name: "Case messages" });
  await memberThread.getByText("Drop-off instructions", { exact: true }).waitFor();
  await memberThread.getByText(instructions, { exact: true }).waitFor();
  const reply = "I can bring them tomorrow afternoon.";
  await memberThread.getByLabel("Message", { exact: true }).fill(reply);
  await memberThread.getByLabel(/Photo \(optional/).setInputFiles(damagePhoto);
  await memberThread.getByRole("button", { name: "Send message", exact: true }).click();
  await memberThread.getByText(reply, { exact: true }).waitFor();
  await staffThread.getByRole("button", { name: "Refresh messages", exact: true }).click();
  await staffThread.getByText(reply, { exact: true }).waitFor();
  console.log("PASS return case messages, private photos, and staff drop-off instructions");
  await returnDetail.getByLabel(`Approved quantity for ${rice.name} (up to 2)`, { exact: true }).fill("1");
  await returnDetail.getByLabel("Returned items physically received").check();
  await returnDetail.getByRole("button", { name: "Approve return", exact: true }).click();
  await returnDetail.getByText("Explain to the member why some requested items were not approved.", { exact: true }).waitFor();
  const approvalReason = "Only one unit failed inspection.";
  await returnDetail.getByLabel(/Approval reason/).fill(approvalReason);
  await returnDetail.getByRole("button", { name: "Approve return", exact: true }).click();
  await returnDetail.getByRole("button", { name: "Record refund payment", exact: true }).waitFor();
  await returnDetail.getByRole("region", { name: "Return audit history" }).getByText(approvalReason).waitFor();

  const refundCents = originalReceipt.items[0].unitCents;
  const refundPesos = (Number(refundCents) / 100).toFixed(2);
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

  const evidence = returnDetail.getByRole("region", { name: "Refund payment evidence" });
  const originalProof = {
    name: "private-proof.png", mimeType: "image/png",
    buffer: Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAIAAACQd1PeAAAADElEQVR4nGN4ZmQEAANMAUurkF3nAAAAAElFTkSuQmCC", "base64"),
  };
  const attachProof = evidence.getByRole("form", { name: "Attach private original" });
  await attachProof.getByLabel(/Private original/).setInputFiles(originalProof);
  await attachProof.getByRole("button", { name: "Attach private original", exact: true }).click();
  const originalLink = evidence.getByRole("link", { name: "View private original", exact: true });
  await originalLink.waitFor();
  const originalEvidencePath = await originalLink.getAttribute("href");
  assert.deepEqual(await (await admin.request.get(originalEvidencePath)).body(), originalProof.buffer);
  assert.equal((await secondSession.request.get(originalEvidencePath)).status(), 403);
  const sharedEvidencePath = `/api/orders/${created.id}/return/payment-evidence`;
  assert.equal((await secondSession.request.get(sharedEvidencePath)).status(), 404);

  const shareProof = evidence.getByRole("form", { name: "Share redacted copy" });
  await shareProof.getByLabel(/Redacted copy/).setInputFiles(originalProof);
  await shareProof.getByRole("checkbox").check();
  await shareProof.getByRole("button", { name: "Share redacted copy", exact: true }).click();
  await shareProof.getByRole("alert").getByText("Attach the private original first, then choose a separate redacted copy.").waitFor();
  assert.equal((await secondSession.request.get(sharedEvidencePath)).status(), 404);
  await shareProof.getByLabel(/Redacted copy/).setInputFiles({
    name: "redacted-proof.png", mimeType: "image/png",
    buffer: Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAIAAACQd1PeAAAADElEQVR4nGNgYGAAAAAEAAH2FzhVAAAAAElFTkSuQmCC", "base64"),
  });
  await shareProof.getByRole("checkbox").check();
  await shareProof.getByRole("button", { name: "Share redacted copy", exact: true }).click();
  const sharedProofLink = evidence.getByRole("link", { name: "View shared redacted copy", exact: true });
  await sharedProofLink.waitFor();
  const staffCopy = await admin.request.get(await sharedProofLink.getAttribute("href"));
  const memberCopy = await secondSession.request.get(sharedEvidencePath);
  assert.equal(memberCopy.status(), 200);
  assert.deepEqual(await memberCopy.body(), await staffCopy.body());
  assert.notDeepEqual(await memberCopy.body(), originalProof.buffer);
  assert.equal((await other.request.get(sharedEvidencePath)).status(), 404);
  console.log("PASS staff-only payment proof and explicitly shared redacted member copy");

  await adminPage.getByLabel("Filter returns by status").selectOption("awaiting_reconciliation");
  await adminPage.getByText("No returns match this status.", { exact: true }).waitFor();
  await secondPage.reload();
  await secondPage.getByRole("region", { name: "Return status" }).getByText("Refund paid", { exact: true }).waitFor();
  assert.equal(await secondPage.getByRole("link", { name: "View shared payment proof", exact: true }).getAttribute("href"), sharedEvidencePath);
  await secondPage.getByRole("region", { name: "Return status" }).getByText(approvalReason).waitFor();
  const [afterRefund] = await read(secondSession, "orders");
  assert.equal(afterRefund.status, "completed");
  assert.equal(afterRefund.cashCollectedAt, submitted.cashCollectedAt);
  assert.deepEqual(afterRefund.items, created.items);
  assert.equal(afterRefund.returnCase.approvedAmountCents, refundCents);
  assert.equal(afterRefund.returnCase.items[0].approvedQuantity, 1);
  assert.equal(afterRefund.returnCase.approvalReason, approvalReason);
  assert.ok(!JSON.stringify(afterRefund).includes(refundReference));
  const { refund, ...retainedReceipt } = await read(secondSession, receiptPath);
  assert.deepEqual(retainedReceipt, originalReceipt);
  assert.equal(refund.amountCents, refundCents);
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

  for (const { product } of (await read(winner, "cart")).items) await quantity(winner, product.id, 0);
  const replacementCart = await quantity(winner, qaProduct.id, 1);
  const replacementCheckout = await checkout(winner, replacementCart);
  assert.equal(replacementCheckout.status(), 201);
  const replacementOrderID = (await replacementCheckout.json()).id;
  const replacementOrderCode = `AMG-${replacementOrderID.slice(0, 8).toUpperCase()}`;
  assert.equal((await update(admin, replacementOrderID, { status: "processing", expectedStatus: "confirmed" })).status(), 204);
  assert.equal((await update(admin, replacementOrderID, { status: "shipped", expectedStatus: "processing", trackingReference: "QA-ORIGINAL" })).status(), 204);
  assert.equal((await update(admin, replacementOrderID, { status: "completed", expectedStatus: "shipped", cashCollected: true })).status(), 204);
  const beforeReplacement = (await read(winner, `products/${qaProduct.id}`)).stock;
  await shopper.goto("/orders");
  const replacementOrder = shopper.getByRole("article").filter({ hasText: replacementOrderCode });
  await replacementOrder.getByRole("button", { name: "Request a return", exact: true }).click();
  await replacementOrder.getByLabel(`Return quantity for ${updatedName} (up to 1)`, { exact: true }).fill("1");
  await replacementOrder.getByLabel("Preferred resolution", { exact: true }).selectOption("replacement");
  await replacementOrder.getByLabel("Return reason", { exact: true }).fill("Item damaged on delivery");
  await replacementOrder.getByRole("button", { name: "Submit return request", exact: true }).click();
  await replacementOrder.getByText("Return request submitted.", { exact: true }).waitFor();

  await adminPage.goto("/admin/orders");
  await adminPage.getByRole("button", { name: "Returns", exact: true }).click();
  await adminPage.getByLabel("Filter returns by status").selectOption("pending");
  await adminPage.getByRole("button", { name: "View return", exact: true }).click();
  await returnDetail.getByLabel("Returned items physically received").check();
  await returnDetail.getByRole("button", { name: "Approve replacement", exact: true }).click();
  const issueForm = returnDetail.getByRole("form", { name: "Issue replacement" });
  await issueForm.waitFor();
  assert.equal((await read(winner, `products/${qaProduct.id}`)).stock, beforeReplacement);
  await issueForm.getByLabel("Replacement handoff", { exact: true }).selectOption("pickup");
  await issueForm.getByLabel(/Tracking or pickup details/).fill("Collect at the service desk.");
  await issueForm.getByLabel(/Outgoing photo/).setInputFiles(damagePhoto);
  await issueForm.getByRole("button", { name: "Issue replacement", exact: true }).click();
  await returnDetail.getByRole("region", { name: "Replacement details" }).getByText("Collect at the service desk.", { exact: true }).waitFor();
  assert.equal((await read(admin, adjustmentPath)).items[0].delta, -1);
  assert.equal((await read(winner, `products/${qaProduct.id}`)).stock, beforeReplacement - 1);

  await shopper.reload();
  const memberReplacement = replacementOrder.getByRole("region", { name: "Replacement details" });
  await checkPDF(shopper, memberReplacement, "Download replacement slip", "-replacement-slip.pdf", "Replacement slip");
  const confirmationForm = replacementOrder.getByRole("form", { name: "Confirm replacement received" });
  await confirmationForm.getByLabel(/Receipt note/).fill("Picked up in good condition.");
  await confirmationForm.getByLabel(/Received item photo/).setInputFiles(damagePhoto);
  await confirmationForm.getByRole("button", { name: "Confirm replacement received", exact: true }).click();
  await replacementOrder.getByText("Replacement received", { exact: true }).waitFor();
  const replacedOrder = (await read(winner, "orders")).find(({ id }) => id === replacementOrderID);
  assert.equal(replacedOrder.status, "completed");
  assert.equal(replacedOrder.returnCase.replacement.note, "Picked up in good condition.");
  assert.equal((await read(winner, `products/${qaProduct.id}`)).stock, beforeReplacement - 1);
  console.log("PASS replacement approval, one-time stock deduction, replacement slip, and receipt confirmation");

  assert.equal((await send(admin, adjustmentPath, { requestId: crypto.randomUUID(), delta: 1, reason: "Refund offer fixture" })).status(), 201);
  const fallbackCart = await quantity(winner, qaProduct.id, 1);
  const fallbackCheckout = await checkout(winner, fallbackCart);
  assert.equal(fallbackCheckout.status(), 201);
  const fallbackOrderID = (await fallbackCheckout.json()).id;
  assert.equal((await update(admin, fallbackOrderID, { status: "processing", expectedStatus: "confirmed" })).status(), 204);
  assert.equal((await update(admin, fallbackOrderID, { status: "shipped", expectedStatus: "processing", trackingReference: "QA-FALLBACK" })).status(), 204);
  assert.equal((await update(admin, fallbackOrderID, { status: "completed", expectedStatus: "shipped", cashCollected: true })).status(), 204);
  const fallbackReceiptPath = `orders/${fallbackOrderID}/receipt`;
  const fallbackOriginalReceipt = await read(winner, fallbackReceiptPath);
  assert.equal((await send(winner, `orders/${fallbackOrderID}/return`, {
    requestId: crypto.randomUUID(), reason: "Item damaged", preferredResolution: "replacement",
    items: [{ productId: qaProduct.id, quantity: 1 }],
  })).status(), 201);

  await adminPage.reload();
  await adminPage.getByRole("button", { name: "Returns", exact: true }).click();
  await adminPage.getByLabel("Filter returns by status").selectOption("pending");
  await adminPage.getByRole("button", { name: "View return", exact: true }).click();
  await returnDetail.getByLabel("Returned items physically received").check();
  await returnDetail.getByRole("button", { name: "Approve replacement", exact: true }).click();
  await returnDetail.getByRole("button", { name: "Offer refund for unavailable stock", exact: true }).click();
  await returnDetail.getByText(/Awaiting member acceptance/).waitFor();
  assert.equal(await returnDetail.getByRole("button", { name: "Record refund payment", exact: true }).count(), 0);

  await shopper.reload();
  const fallbackOrder = shopper.getByRole("article").filter({ hasText: fallbackOrderID.slice(0, 8).toUpperCase() });
  await fallbackOrder.getByText(/Accept the offered refund of/).waitFor();
  await fallbackOrder.getByRole("button", { name: "Accept refund offer", exact: true }).click();
  await fallbackOrder.getByText("Refund awaiting payment", { exact: true }).waitFor();

  await adminPage.reload();
  await adminPage.getByRole("button", { name: "Returns", exact: true }).click();
  await adminPage.getByLabel("Filter returns by status").selectOption("awaiting_payment");
  await adminPage.getByRole("button", { name: "View return", exact: true }).click();
  await returnDetail.getByRole("button", { name: "Record refund payment", exact: true }).waitFor();
  await returnDetail.getByText("Refund offer accepted", { exact: true }).waitFor();
  const fallbackAmount = (Number(fallbackOriginalReceipt.totalCents) / 100).toFixed(2);
  const fallbackReference = `${refundReference}-FALLBACK`;
  const fallbackPaidAt = new Date().toISOString();
  await returnDetail.getByLabel("Amount paid (PHP)", { exact: true }).fill(fallbackAmount);
  await returnDetail.getByLabel("Payment method", { exact: true }).selectOption("cash");
  await returnDetail.getByLabel("Receipt or transaction reference", { exact: true }).fill(fallbackReference);
  await returnDetail.getByLabel("Payment date and time").fill(fallbackPaidAt);
  await returnDetail.getByRole("button", { name: "Record refund payment", exact: true }).click();
  await returnDetail.getByLabel("Payment action", { exact: true }).waitFor();
  await returnDetail.getByLabel("Amount paid (PHP)", { exact: true }).fill(fallbackAmount);
  await returnDetail.getByLabel("Receipt or transaction reference", { exact: true }).fill(fallbackReference);
  await returnDetail.getByRole("button", { name: "Confirm reconciliation", exact: true }).click();
  await returnDetail.getByRole("region", { name: "Return audit history" }).getByText("Refund reconciled", { exact: true }).waitFor();

  await shopper.reload();
  await fallbackOrder.getByText("Refund paid", { exact: true }).waitFor();
  const { refund: fallbackRefund, ...fallbackRetainedReceipt } = await read(winner, fallbackReceiptPath);
  assert.deepEqual(fallbackRetainedReceipt, fallbackOriginalReceipt);
  assert.equal(fallbackRefund.amountCents, fallbackOriginalReceipt.totalCents);
  assert.equal(new Date(fallbackRefund.paidAt).toISOString(), fallbackPaidAt);
  await fallbackOrder.getByRole("button", { name: "View Receipt", exact: true }).click();
  const fallbackReceiptDialog = shopper.getByRole("dialog", { name: "Payment receipt" });
  await checkPDF(shopper, fallbackReceiptDialog, "Download PDF", "-receipt.pdf", "Payment receipt");
  await checkPDF(shopper, fallbackReceiptDialog, "Download Refund Confirmation", "-refund-confirmation.pdf", "Refund confirmation");
  assert.equal((await read(winner, `products/${qaProduct.id}`)).stock, 0);
  console.log("PASS out-of-stock refund offer through member acceptance, reconciliation, and both receipt downloads");
} finally {
  await browser.close();
}
