import { beforeEach, afterEach, expect, it, vi } from "vitest";
import { render, screen, cleanup, waitFor } from "@testing-library/svelte";
import PayrollSection from "../src/views/accounting/PayrollSection.svelte";
import ProvidersSection from "../src/views/clinic/ProvidersSection.svelte";
import TimecardsModal from "../src/views/accounting/TimecardsModal.svelte";
import { testAuth } from "./auth.svelte";

const api = vi.hoisted(() => ({
  getTotalOwed: vi.fn(),
  getActiveTimecard: vi.fn(),
  listTimecards: vi.fn(),
}));

vi.mock("../src/stores/auth.svelte.js", async () => ({
  auth: (await import("./auth.svelte")).testAuth,
}));

vi.mock("@bindings/services/index.js", () => ({
  TimecardService: {
    GetTotalOwed: api.getTotalOwed,
    GetActiveTimecard: api.getActiveTimecard,
    ListTimecards: api.listTimecards,
    PaySalary: vi.fn(),
  },
  PracticeConfigService: {
    GetProviderPin: vi.fn(),
  },
}));

const eurMeta = { code: "DE", default_currency: "EUR" } as any;
const usdMeta = { code: "US", default_currency: "USD" } as any;
const providers = [
  {
    id: "prov-1",
    name: "Ada Dentist",
    role: "dentist",
    hourly_rate: 4500,
    is_active: true,
    color: "#3b82f6",
  },
] as any[];

beforeEach(() => {
  vi.clearAllMocks();
  testAuth.token = "session";
  api.getTotalOwed.mockResolvedValue(12500);
  api.getActiveTimecard.mockResolvedValue(null);
  api.listTimecards.mockResolvedValue([
    {
      id: "tc-1",
      provider_id: "prov-1",
      clock_in: "2026-12-01T09:00:00.000Z",
      total_minutes: 480,
      total_pay: 36000,
      is_manual: false,
      paid_at: null,
    },
  ]);
});

afterEach(() => {
  cleanup();
});

it("formats payroll wage and amount owed with the saved practice currency", async () => {
  render(PayrollSection, {
    props: { providers, countryMeta: usdMeta, currency: "EUR" },
  });

  expect(screen.getByText(/Wage:\s*€45\.00\/hr/)).toBeTruthy();
  await waitFor(() => {
    expect(screen.getByText("€125.00")).toBeTruthy();
  });
  expect(screen.queryByText(/\$45\.00/)).toBeNull();
  expect(screen.queryByText(/\$125\.00/)).toBeNull();
});

it("formats staff hourly rate with the saved practice currency", () => {
  render(ProvidersSection, {
    props: {
      providers,
      canEdit: false,
      countryMeta: usdMeta,
      currency: "EUR",
      openAddProviderModal: () => {},
      openEditProviderModal: () => {},
      handleDeleteProvider: () => {},
      handleSaveProvider: () => {},
      showProviderModal: false,
      isEditingProvider: false,
      provId: "",
      provName: "",
      provRole: "dentist",
      provSpecialty: "",
      provLicense: "",
      provNpi: "",
      provTaxonomy: "",
      provError: "",
      provEmail: "",
      provPhone: "",
      provColor: "#3b82f6",
      provPin: "",
      provIsActive: true,
      provHourlyRate: 0,
    },
  });

  expect(screen.getByText(/Wage:\s*€45\.00\/hr/)).toBeTruthy();
  expect(screen.queryByText(/\$45\.00/)).toBeNull();
});

it("formats timecard total_pay with a non-dollar currency", async () => {
  render(TimecardsModal, {
    props: {
      showModal: true,
      providerId: "prov-1",
      providerName: "Ada Dentist",
      countryMeta: eurMeta,
      currency: "EUR",
      onrefresh: async () => {},
    },
  });

  await waitFor(() => {
    expect(screen.getByText("€360.00")).toBeTruthy();
  });
  expect(screen.queryByText(/\$360\.00/)).toBeNull();
});
