import { fromLocalInput, span, toLocalInput, when } from "@app/format";

const at = (d: Date) => Math.floor(d.getTime() / 1000);

describe("format", () => {
  it("says a span in its two largest units", () => {
    expect(span(90061)).toBe("1d 1h");
    expect(span(59)).toBe("59s");
  });

  it("reads back the moment a datetime field was given", () => {
    const christmasEve = at(new Date(2026, 11, 24, 18, 30));
    expect(toLocalInput(christmasEve)).toBe("2026-12-24T18:30");
    expect(fromLocalInput(toLocalInput(christmasEve))).toBe(christmasEve);
    expect(fromLocalInput("")).toBeNull();
  });

  it("says a day near today by its name", () => {
    const now = new Date(2026, 11, 9, 10, 0);
    expect(when(at(new Date(2026, 11, 9, 15, 0)), now)).toMatch(/^today, /);
    expect(when(at(new Date(2026, 11, 10, 9, 0)), now)).toMatch(/^tomorrow, /);
    expect(when(at(new Date(2027, 0, 20, 9, 0)), now)).toMatch(/2027/);
  });
});
