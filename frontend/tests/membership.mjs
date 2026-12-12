import assert from "node:assert/strict";
import { randomBytes } from "node:crypto";
import { chromium } from "playwright";

const baseURL = process.env.MARKET_TEST_URL ?? "http://localhost:3000";
const origin = new URL(baseURL).origin;
const adminEmail = process.env.ADMIN_EMAIL;
const adminPassword = process.env.ADMIN_PASSWORD;
assert.ok(adminEmail && adminPassword, "Export the seeded ADMIN_EMAIL and ADMIN_PASSWORD.");

const browser = await chromium.launch({ executablePath: process.env.MARKET_CHROMIUM });
try {
  const member = await browser.newContext({ baseURL });
  const admin = await browser.newContext({ baseURL });
  const page = await member.newPage();
  const adminPage = await admin.newPage();
  const pageErrors = [];
  for (const tab of [page, adminPage]) {
    tab.on("pageerror", (error) => pageErrors.push(error.message));
  }

  const suffix = randomBytes(6).toString("hex");
  const applicant = {
    name: `Integration Applicant ${suffix}`, email: `applicant-${suffix}@example.test`,
    memberId: `TEST-${suffix.toUpperCase()}`, password: randomBytes(16).toString("hex"), contact: "09171234567",
  };
  async function login(tab, email, password) {
    await tab.goto("/login");
    await tab.getByLabel("Email", { exact: true }).fill(email);
    await tab.getByLabel("Password", { exact: true }).fill(password);
    await tab.getByRole("button", { name: "Sign in", exact: true }).click();
  }
  const headers = { Origin: origin };
  async function application(context, email) {
    const result = await context.request.get("/api/admin/members");
    assert.equal(result.status(), 200);
    const members = await result.json();
    assert.ok(members.every((account) => !("password" in account) && !("passwordHash" in account)));
    const user = members.find((account) => account.email === email);
    assert.ok(user);
    return user;
  }

  const catalog = await member.request.get("/api/products");
  assert.equal(catalog.status(), 200);
  const [product] = await catalog.json();
  assert.ok(product.price > 0);
  await page.goto("/");
  await page.getByRole("heading", { name: product.name, exact: true }).first().waitFor();
  await page.goto(`/products/${product.id}`);
  await page.getByRole("heading", { name: product.name, exact: true }).waitFor();
  assert.equal((await member.request.get("/api/products/missing-product")).status(), 404);
  console.log("PASS public catalog listing and detail");

  await page.goto("/register");
  for (const [label, value] of Object.entries({
    Name: applicant.name, Email: applicant.email, Password: applicant.password,
    "Member ID": applicant.memberId, "Contact number": applicant.contact,
  })) await page.getByLabel(label, { exact: true }).fill(value);
  await page.getByRole("button", { name: "Create account" }).click();
  await page.getByRole("status").getByText("Your account is awaiting admin approval.").waitFor();
  assert.equal((await member.request.post("/api/auth/register", {
    headers, data: { ...applicant, email: applicant.email.toUpperCase(), memberId: "ALT-" + suffix },
  })).status(), 409);
  assert.equal((await member.request.post("/api/auth/register", {
    headers, data: { ...applicant, email: "other-" + applicant.email, memberId: applicant.memberId.toLowerCase() },
  })).status(), 409);
  await login(page, applicant.email, applicant.password);
  await page.getByRole("alert").getByText("Your account is awaiting admin approval.").waitFor();
  assert.equal((await member.request.get("/api/auth/me")).status(), 401);
  console.log("PASS pending application, duplicate constraints, and pending login denial");

  await login(adminPage, adminEmail, adminPassword);
  await adminPage.waitForURL("**/admin");
  await adminPage.getByRole("link", { name: "Members", exact: true }).click();
  const row = adminPage.getByRole("article").filter({ hasText: applicant.email });
  await row.getByText("Pending", { exact: true }).waitFor();
  const pending = await application(admin, applicant.email);
  assert.equal(pending.status, "pending");
  await row.getByRole("button", { name: "Approve", exact: true }).click();
  await row.getByText("Approved", { exact: true }).waitFor();
  const duplicateReview = await admin.request.patch(`/api/admin/members/${pending.id}`, {
    headers, data: { status: "rejected" },
  });
  assert.equal(duplicateReview.status(), 409);

  await login(page, applicant.email, applicant.password);
  await page.waitForURL((url) => url.pathname === "/");
  await page.reload();
  await page.getByRole("button", { name: "Sign out", exact: true }).waitFor();
  const session = (await member.cookies()).find(({ name }) => name === "amg_session");
  assert.ok(session?.httpOnly);
  assert.equal(session.sameSite, "Lax");
  assert.ok(!(await page.evaluate(() => document.cookie)).includes("amg_session"));
  const demo = await page.evaluate(() => JSON.parse(localStorage.getItem("ani-coop-market.v1")));
  assert.ok(!("users" in demo) && !("session" in demo));
  assert.equal((await member.request.get("/api/admin/members")).status(), 403);

  const second = { ...applicant, name: "Rejected " + applicant.name,
    email: "rejected-" + applicant.email, memberId: "REJECT-" + suffix };
  assert.equal((await member.request.post("/api/auth/register", { headers, data: second })).status(), 201);
  const reject = await application(admin, second.email);
  assert.equal((await member.request.patch(`/api/admin/members/${reject.id}`, {
    headers, data: { status: "approved" },
  })).status(), 403);
  assert.equal((await admin.request.patch(`/api/admin/members/${reject.id}`, {
    headers: { Origin: "https://invalid.example.test" }, data: { status: "approved" },
  })).status(), 403);
  await adminPage.reload();
  const rejectedRow = adminPage.getByRole("article").filter({ hasText: second.email });
  await rejectedRow.getByRole("button", { name: "Reject", exact: true }).click();
  await rejectedRow.getByText("Rejected", { exact: true }).waitFor();
  const guest = await browser.newContext({ baseURL });
  assert.equal((await guest.request.post("/api/auth/login", {
    headers, data: { email: second.email, password: second.password },
  })).status(), 403);
  console.log("PASS admin approval and rejection, rejected login denial, and member authorization");

  await page.getByRole("button", { name: "Sign out", exact: true }).click();
  await page.getByRole("link", { name: "Sign in", exact: false }).first().waitFor();
  assert.equal((await member.request.get("/api/auth/me")).status(), 401);
  assert.equal((await guest.request.get("/api/auth/me", {
    headers: { Cookie: `amg_session=${session.value}` },
  })).status(), 401);
  assert.deepEqual(pageErrors, []);
  console.log("PASS browser session persistence, no localStorage credentials, and logout revocation");
} finally {
  await browser.close();
}
