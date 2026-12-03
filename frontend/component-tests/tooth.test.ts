import { describe, expect, it } from "vitest";
import { ToothSystem } from "@bindings/domain/models.js";
import { toothDisplayLabel } from "../src/lib/tooth";

describe("toothDisplayLabel permanent teeth", () => {
  it("formats the maxillary right quadrant (1-8) for each system", () => {
    expect(toothDisplayLabel(1, ToothSystem.ToothSystemUniversal)).toBe("1");
    expect(toothDisplayLabel(8, ToothSystem.ToothSystemUniversal)).toBe("8");
    expect(toothDisplayLabel(1, ToothSystem.ToothSystemFDI)).toBe("18");
    expect(toothDisplayLabel(8, ToothSystem.ToothSystemFDI)).toBe("11");
    expect(toothDisplayLabel(1, ToothSystem.ToothSystemPalmer)).toBe("UR8");
    expect(toothDisplayLabel(8, ToothSystem.ToothSystemPalmer)).toBe("UR1");
  });

  it("formats the maxillary left quadrant (9-16) for each system", () => {
    expect(toothDisplayLabel(9, ToothSystem.ToothSystemUniversal)).toBe("9");
    expect(toothDisplayLabel(16, ToothSystem.ToothSystemUniversal)).toBe("16");
    expect(toothDisplayLabel(9, ToothSystem.ToothSystemFDI)).toBe("21");
    expect(toothDisplayLabel(16, ToothSystem.ToothSystemFDI)).toBe("28");
    expect(toothDisplayLabel(9, ToothSystem.ToothSystemPalmer)).toBe("UL1");
    expect(toothDisplayLabel(16, ToothSystem.ToothSystemPalmer)).toBe("UL8");
  });

  it("formats the mandibular left quadrant (17-24) for each system", () => {
    expect(toothDisplayLabel(17, ToothSystem.ToothSystemUniversal)).toBe("17");
    expect(toothDisplayLabel(24, ToothSystem.ToothSystemUniversal)).toBe("24");
    expect(toothDisplayLabel(17, ToothSystem.ToothSystemFDI)).toBe("38");
    expect(toothDisplayLabel(24, ToothSystem.ToothSystemFDI)).toBe("31");
    expect(toothDisplayLabel(17, ToothSystem.ToothSystemPalmer)).toBe("LL8");
    expect(toothDisplayLabel(24, ToothSystem.ToothSystemPalmer)).toBe("LL1");
  });

  it("formats the mandibular right quadrant (25-32) for each system", () => {
    expect(toothDisplayLabel(25, ToothSystem.ToothSystemUniversal)).toBe("25");
    expect(toothDisplayLabel(32, ToothSystem.ToothSystemUniversal)).toBe("32");
    expect(toothDisplayLabel(25, ToothSystem.ToothSystemFDI)).toBe("41");
    expect(toothDisplayLabel(32, ToothSystem.ToothSystemFDI)).toBe("48");
    expect(toothDisplayLabel(25, ToothSystem.ToothSystemPalmer)).toBe("LR1");
    expect(toothDisplayLabel(32, ToothSystem.ToothSystemPalmer)).toBe("LR8");
  });
});

describe("toothDisplayLabel primary teeth", () => {
  it("formats the upper right primary quadrant (101-105) for each system", () => {
    expect(toothDisplayLabel(101, ToothSystem.ToothSystemUniversal)).toBe("A");
    expect(toothDisplayLabel(105, ToothSystem.ToothSystemUniversal)).toBe("E");
    expect(toothDisplayLabel(101, ToothSystem.ToothSystemFDI)).toBe("55");
    expect(toothDisplayLabel(105, ToothSystem.ToothSystemFDI)).toBe("51");
    expect(toothDisplayLabel(101, ToothSystem.ToothSystemPalmer)).toBe("URE");
    expect(toothDisplayLabel(105, ToothSystem.ToothSystemPalmer)).toBe("URA");
  });

  it("formats the upper left primary quadrant (106-110) for each system", () => {
    expect(toothDisplayLabel(106, ToothSystem.ToothSystemUniversal)).toBe("F");
    expect(toothDisplayLabel(110, ToothSystem.ToothSystemUniversal)).toBe("J");
    expect(toothDisplayLabel(106, ToothSystem.ToothSystemFDI)).toBe("61");
    expect(toothDisplayLabel(110, ToothSystem.ToothSystemFDI)).toBe("65");
    expect(toothDisplayLabel(106, ToothSystem.ToothSystemPalmer)).toBe("ULA");
    expect(toothDisplayLabel(110, ToothSystem.ToothSystemPalmer)).toBe("ULE");
  });

  it("formats the lower left primary quadrant (111-115) for each system", () => {
    expect(toothDisplayLabel(111, ToothSystem.ToothSystemUniversal)).toBe("K");
    expect(toothDisplayLabel(115, ToothSystem.ToothSystemUniversal)).toBe("O");
    expect(toothDisplayLabel(111, ToothSystem.ToothSystemFDI)).toBe("75");
    expect(toothDisplayLabel(115, ToothSystem.ToothSystemFDI)).toBe("71");
    expect(toothDisplayLabel(111, ToothSystem.ToothSystemPalmer)).toBe("LLE");
    expect(toothDisplayLabel(115, ToothSystem.ToothSystemPalmer)).toBe("LLA");
  });

  it("formats the lower right primary quadrant (116-120) for each system", () => {
    expect(toothDisplayLabel(116, ToothSystem.ToothSystemUniversal)).toBe("P");
    expect(toothDisplayLabel(120, ToothSystem.ToothSystemUniversal)).toBe("T");
    expect(toothDisplayLabel(116, ToothSystem.ToothSystemFDI)).toBe("81");
    expect(toothDisplayLabel(120, ToothSystem.ToothSystemFDI)).toBe("85");
    expect(toothDisplayLabel(116, ToothSystem.ToothSystemPalmer)).toBe("LRA");
    expect(toothDisplayLabel(120, ToothSystem.ToothSystemPalmer)).toBe("LRE");
  });
});

describe("toothDisplayLabel out-of-range values", () => {
  it("falls back to the plain number for every system", () => {
    for (const system of [
      ToothSystem.ToothSystemUniversal,
      ToothSystem.ToothSystemFDI,
      ToothSystem.ToothSystemPalmer,
    ]) {
      expect(toothDisplayLabel(0, system)).toBe("0");
      expect(toothDisplayLabel(33, system)).toBe("33");
      expect(toothDisplayLabel(100, system)).toBe("100");
      expect(toothDisplayLabel(121, system)).toBe("121");
    }
  });
});
