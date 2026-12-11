import { act, fireEvent, render, screen } from "@testing-library/react";
import { useState } from "react";
import { describe, expect, it } from "vitest";

import { DateTimeField, stepped } from "@app/components/DateTimeField";
import { isoDay } from "@app/format";

const shown = () => document.querySelector("output")?.textContent;

const at = (y: number, mo: number, d: number, h = 9, mi = 0) =>
  Math.floor(new Date(y, mo - 1, d, h, mi).getTime() / 1000);

function Harness({ start }: { start: string }) {
  const [value, setValue] = useState(start);
  return (
    <>
      <DateTimeField label="Publish at" value={value} onChange={setValue} />
      <output>{value}</output>
    </>
  );
}

describe("a date and time", () => {
  it("is typed as YYYY-MM-DD HH:MM, and says so when it is not", () => {
    render(<Harness start="2030-01-15 09:00" />);
    const field = screen.getByLabelText("Publish at");
    fireEvent.change(field, { target: { value: "01/15/2030 9:00 AM" } });
    expect(screen.getByText("Use YYYY-MM-DD HH:MM, 24-hour.")).toBeTruthy();
    fireEvent.change(field, { target: { value: "2030-01-15 21:30" } });
    expect(screen.queryByText("Use YYYY-MM-DD HH:MM, 24-hour.")).toBeNull();
  });

  it("takes a day from the calendar and keeps the time", () => {
    render(<Harness start="2030-01-15 21:30" />);
    fireEvent.click(screen.getByRole("button", { name: "Pick a day" }));
    expect(screen.getByText("January 2030")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "2030-01-20" }));
    expect(document.querySelector("output")?.textContent).toBe(
      "2030-01-20 21:30",
    );
  });

  it("shuts the calendar on Escape, and on a press anywhere else", () => {
    render(<Harness start="2030-01-15 21:30" />);
    const pick = screen.getByRole("button", { name: "Pick a day" });
    fireEvent.click(pick);
    const escape = new KeyboardEvent("keydown", {
      key: "Escape",
      bubbles: true,
      cancelable: true,
    });
    act(() => {
      document.dispatchEvent(escape);
    });
    // Taken, so a dialog the field is in stays open.
    expect(escape.defaultPrevented).toBe(true);
    expect(screen.queryByText("January 2030")).toBeNull();

    fireEvent.click(pick);
    expect(screen.getByText("January 2030")).toBeTruthy();
    fireEvent.pointerDown(document.body);
    expect(screen.queryByText("January 2030")).toBeNull();
  });

  it("offers no day before today", () => {
    const today = new Date();
    render(<Harness start={`${isoDay(today)} 10:00`} />);
    fireEvent.click(screen.getByRole("button", { name: "Pick a day" }));
    const yesterday = new Date(
      today.getFullYear(),
      today.getMonth(),
      today.getDate() - 1,
    );
    const before = screen.queryByRole("button", { name: isoDay(yesterday) });
    // Yesterday may be in the month before, which is not drawn.
    if (before) expect((before as HTMLButtonElement).disabled).toBe(true);
  });

  it("steps the part under the cursor with up and down, and selects it", () => {
    render(<Harness start="2030-01-31 23:59" />);
    const field = screen.getByLabelText("Publish at") as HTMLInputElement;
    const press = (caret: number, key: string, shiftKey = false) => {
      field.setSelectionRange(caret, caret);
      fireEvent.keyDown(field, { key, shiftKey });
    };
    press(15, "ArrowUp");
    expect(shown()).toBe("2030-02-01 00:00");
    press(6, "ArrowDown");
    expect(shown()).toBe("2030-01-01 00:00");
    press(12, "ArrowUp", true);
    expect(shown()).toBe("2030-01-01 10:00");
  });
});

describe("a moment stepped", () => {
  it("keeps the day within the month a month or a year lands in", () => {
    expect(stepped(at(2030, 1, 31), "month", 1)).toBe(at(2030, 2, 28));
    expect(stepped(at(2028, 2, 29), "year", 1)).toBe(at(2029, 2, 28));
    expect(stepped(at(2030, 12, 31), "day", 1)).toBe(at(2031, 1, 1));
    expect(stepped(at(2030, 1, 1, 0, 0), "minute", -1)).toBe(
      at(2029, 12, 31, 23, 59),
    );
  });
});
