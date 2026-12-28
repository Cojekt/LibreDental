import { expect, it } from "vitest";
import { claimTotal } from "../src/lib/billing";

it("sums line item fees in cents", () => {
  expect(claimTotal({ line_items: [{ fee: 12000 }, { fee: 4550 }, { fee: 1 }] })).toBe(16551);
});

it("totals 0 when a claim has no line items", () => {
  expect(claimTotal({ line_items: [] })).toBe(0);
  expect(claimTotal({ line_items: null })).toBe(0);
  expect(claimTotal({})).toBe(0);
});
