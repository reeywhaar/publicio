import {
  dateTime,
  fromLocalInput,
  playTime,
  span,
  toLocalInput,
  when,
} from "@app/format";

const at = (d: Date) => Math.floor(d.getTime() / 1000);

describe("format", () => {
  it("says a span in its two largest units", () => {
    expect(span(90061)).toBe("1d 1h");
    expect(span(59)).toBe("59s");
  });

  it("says a video's length as a player does", () => {
    expect(playTime(12_400)).toBe("0:12");
    expect(playTime(245_000)).toBe("4:05");
    expect(playTime(3_723_000)).toBe("1:02:03");
  });

  it("reads back the moment a datetime field was given", () => {
    const christmasEve = at(new Date(2026, 11, 24, 18, 30));
    expect(toLocalInput(christmasEve)).toBe("2026-12-24 18:30");
    expect(fromLocalInput(toLocalInput(christmasEve))).toBe(christmasEve);
    expect(fromLocalInput("2026-12-24 9:05")).toBe(
      at(new Date(2026, 11, 24, 9, 5)),
    );
    for (const nothing of [
      "",
      "12/24/2026 6:30 PM",
      "2026-02-31 10:00",
      "2026-12-24 24:00",
    ]) {
      expect(fromLocalInput(nothing)).toBeNull();
    }
  });

  it("says a day near today by its name", () => {
    const now = new Date(2026, 11, 9, 10, 0);
    expect(when(at(new Date(2026, 11, 9, 15, 0)), now)).toMatch(/^today, /);
    expect(when(at(new Date(2026, 11, 10, 9, 0)), now)).toMatch(/^tomorrow, /);
    expect(when(at(new Date(2026, 11, 9, 15, 0)), now)).toBe("today, 15:00");
    expect(when(at(new Date(2027, 0, 20, 9, 0)), now)).toBe("2027-01-20 09:00");
    expect(dateTime(at(new Date(2026, 11, 11, 15, 0)))).toBe(
      "2026-12-11 15:00",
    );
  });
});
