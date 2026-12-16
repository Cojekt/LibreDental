import { test, expect, onboard, createPatient, PROVIDER, type Page } from "./fixtures";

async function signInSecond(page: Page, url: string) {
  await page.goto(url);
  await page.getByRole("button", { name: new RegExp(PROVIDER.name) }).click();
  await page.locator("#pin-input").fill(PROVIDER.pin);
  await page.getByRole("button", { name: "Sign In", exact: true }).click();
  await expect(page.locator("header").getByText(PROVIDER.name, { exact: true })).toBeVisible();
}

async function openEditAppt(page: Page) {
  await page.getByRole("button", { name: "Appointments", exact: true }).click();
  await page.getByRole("button", { name: "Agenda View", exact: true }).click();
  await page
    .getByRole("row")
    .filter({ hasText: "Appointment Patient" })
    .getByRole("button", { name: "Edit", exact: true })
    .click();
  await expect(page.getByRole("heading", { name: "Edit Appointment" })).toBeVisible();
}

// Two staff editing the same appointment must not silently clobber each other: the
// save handler re-fetches the row (to keep fields the form never shows, like color)
// but then overwrites every form field with its own stale copy, so the second save
// would restore the notes its editor saw when the form opened. The backend row carries
// a version; carrying the open-time version into the save lets a stale write be rejected
// as a conflict instead of overwriting a change the second editor never saw.
test("a concurrent appointment edit is rejected instead of losing data", async ({
  page,
  browser,
  server,
}) => {
  await onboard(page, server);
  await createPatient(page, "Appointment", "Patient");

  server.exec(
    `INSERT INTO operatories (id, name, created_at, updated_at)
     VALUES ('precision-room', 'Precision Room', 0, 0)`
  );
  // Tomorrow at 01:00 UTC falls on a stable future day in the browser's timezone.
  const startSeconds = (Math.floor(Date.now() / 86_400_000) + 1) * 86_400 + 3_600;
  server.exec(
    `INSERT INTO appointments (
       id, patient_id, provider_id, operatory_id, start_time, end_time, status, reason, notes, created_at, updated_at
     )
     SELECT 'precision-appointment', patients.id, providers.id, 'precision-room',
       CAST(? AS INTEGER) * 1000000000, (CAST(? AS INTEGER) + 3600) * 1000000000,
       'scheduled', '', '', 0, 0
     FROM patients CROSS JOIN providers WHERE patients.first_name = 'Appointment'`,
    startSeconds,
    startSeconds
  );

  const second = await (await browser.newContext()).newPage();
  // The page fixture only guards the first page's console; watch the second too.
  const secondErrors: string[] = [];
  second.on("pageerror", (e) => secondErrors.push(e.message));
  await signInSecond(second, server.url);

  // The first page onboarded before the appointment existed; reload so both forms
  // open from the same stored version.
  await page.reload();
  await openEditAppt(page);
  await openEditAppt(second);

  // First editor records notes and saves successfully.
  await page.locator("#appt-notes").fill("Pre-med required");
  await page.getByRole("button", { name: "Save Changes", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Edit Appointment" })).toBeHidden();

  // Second editor, working from the now-stale version, changes a different field.
  await second.locator("#appt-reason").fill("Cleaning");
  await second.getByRole("button", { name: "Save Changes", exact: true }).click();

  // The stale save must be rejected: the second editor sees a conflict error (which
  // keeps the modal open) instead of silently restoring the empty notes it opened with.
  await expect(
    second.getByText("This record was changed by someone else. Reload it and try again.")
  ).toBeVisible();
  await expect(second.getByRole("heading", { name: "Edit Appointment" })).toBeVisible();

  const [row] = server.query<{ reason: string; notes: string }>(
    "main",
    "SELECT COALESCE(reason,'') AS reason, COALESCE(notes,'') AS notes FROM appointments WHERE id = 'precision-appointment'"
  );
  expect(row.notes).toBe("Pre-med required");
  expect(row.reason).not.toBe("Cleaning");
  expect(secondErrors, "uncaught errors on the second editor's page").toEqual([]);
});
