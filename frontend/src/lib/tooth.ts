import { ToothSystem } from "@bindings/domain/models.js";

/**
 * Convert an internal tooth number to its display label for the given numbering
 * system. Permanent teeth are 1..32; primary teeth are 101..120 (A..T).
 * Out-of-range values fall back to the plain number.
 */
export function toothDisplayLabel(num: number, system: ToothSystem): string {
  if (num >= 1 && num <= 32) {
    if (system === ToothSystem.ToothSystemFDI) {
      if (num >= 1 && num <= 8) return `1${9 - num}`;
      if (num >= 9 && num <= 16) return `2${num - 8}`;
      if (num >= 17 && num <= 24) return `3${25 - num}`;
      if (num >= 25 && num <= 32) return `4${num - 24}`;
    } else if (system === ToothSystem.ToothSystemPalmer) {
      if (num >= 1 && num <= 8) return `UR${9 - num}`;
      if (num >= 9 && num <= 16) return `UL${num - 8}`;
      if (num >= 17 && num <= 24) return `LL${25 - num}`;
      if (num >= 25 && num <= 32) return `LR${num - 24}`;
    }
    return String(num);
  }

  if (num >= 101 && num <= 120) {
    const idx = num - 101;
    if (system === ToothSystem.ToothSystemFDI) {
      if (idx >= 0 && idx <= 4) return `5${5 - idx}`;
      if (idx >= 5 && idx <= 9) return `6${idx - 4}`;
      if (idx >= 10 && idx <= 14) return `7${15 - idx}`;
      if (idx >= 15 && idx <= 19) return `8${idx - 14}`;
    } else if (system === ToothSystem.ToothSystemPalmer) {
      const letters = ["A", "B", "C", "D", "E"];
      if (idx >= 0 && idx <= 4) return `UR${letters[4 - idx]}`;
      if (idx >= 5 && idx <= 9) return `UL${letters[idx - 5]}`;
      if (idx >= 10 && idx <= 14) return `LL${letters[14 - idx]}`;
      if (idx >= 15 && idx <= 19) return `LR${letters[idx - 15]}`;
    }
    const universalPrimary = [
      "A",
      "B",
      "C",
      "D",
      "E",
      "F",
      "G",
      "H",
      "I",
      "J",
      "K",
      "L",
      "M",
      "N",
      "O",
      "P",
      "Q",
      "R",
      "S",
      "T",
    ];
    return universalPrimary[idx] || String(num);
  }

  return String(num);
}
