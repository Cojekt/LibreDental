import { test, expect, onboard, PROVIDER } from "./fixtures";

test("fresh install onboards a provider and signs them in", async ({ page, server }) => {
  await onboard(page, server);
  await expect(page.locator("header").getByText(PROVIDER.name, { exact: true })).toBeVisible();

  const providers = server.query<{ name: string }>("main", "SELECT name FROM providers");
  expect(providers.map((p) => p.name)).toEqual([PROVIDER.name]);
});

// The frontend reads the error code from err.cause.code; this shape is produced by
// services.MarshalError and the Wails transport, which the Vitest mocks only imitate.
test("backend error codes reach the UI as translated messages", async ({
  page,
  browser,
  server,
}) => {
  await onboard(page, server);

  const other = await (await browser.newContext()).newPage();
  await other.goto(server.url);
  await other.getByRole("button", { name: new RegExp(PROVIDER.name) }).click();
  await other.locator("#pin-input").fill("0000");
  await other.getByRole("button", { name: "Sign In", exact: true }).click();
  await expect(other.getByText("Incorrect PIN", { exact: true })).toBeVisible();

  await other.locator("#pin-input").fill(PROVIDER.pin);
  await other.getByRole("button", { name: "Sign In", exact: true }).click();
  await expect(other.locator("header").getByText(PROVIDER.name, { exact: true })).toBeVisible();
});

test("the app is locked behind staff sign-in until a session exists", async ({
  page,
  browser,
  server,
}) => {
  await onboard(page, server);

  const other = await (await browser.newContext()).newPage();
  await other.goto(server.url);
  await expect(other.getByRole("heading", { name: "Staff Login", exact: true })).toBeVisible();
  await expect(other.getByRole("button", { name: "Patients", exact: true })).toHaveCount(0);
  await expect(other.getByRole("button", { name: "Clinic", exact: true })).toHaveCount(0);
});

test("switch user ends the session and returns to staff sign-in", async ({ page, server }) => {
  await onboard(page, server);
  await page.getByRole("button", { name: "Patients", exact: true }).click();
  await page.getByRole("button", { name: "Switch user", exact: true }).click();

  await expect(page.getByRole("heading", { name: "Staff Login", exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Patients", exact: true })).toHaveCount(0);

  // The stored token was destroyed with the session, so a reload stays locked.
  await page.reload();
  await expect(page.getByRole("heading", { name: "Staff Login", exact: true })).toBeVisible();

  await page.getByRole("button", { name: new RegExp(PROVIDER.name) }).click();
  await page.locator("#pin-input").fill(PROVIDER.pin);
  await page.getByRole("button", { name: "Sign In", exact: true }).click();
  await expect(page.locator("header").getByText(PROVIDER.name, { exact: true })).toBeVisible();
  // Signing back in lands on the default tab, not the previous user's screen.
  await expect(page.getByRole("button", { name: "New Patient", exact: true })).toHaveCount(0);
});

test("a signed-in session survives a reload", async ({ page, server }) => {
  await onboard(page, server);
  await page.reload();
  await expect(page.locator("header").getByText(PROVIDER.name, { exact: true })).toBeVisible();
});
