/** Sum of a claim's line item fees, in integer cents. A claim with no line items totals 0. */
export function claimTotal(claim: { line_items?: readonly { fee: number }[] | null }): number {
  return (claim.line_items ?? []).reduce((sum, item) => sum + item.fee, 0);
}
