import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it, vi } from "vitest";
import { MoneyField, type MoneyFieldProps } from "./MoneyField";

function Harness(
  props: Partial<MoneyFieldProps> & { initial?: number | null },
) {
  const { initial = null, onChange, ...rest } = props;
  const [cents, setCents] = useState<number | null>(initial);
  return (
    <>
      <MoneyField
        label="Amount"
        cents={cents}
        onChange={(c) => {
          setCents(c);
          onChange?.(c);
        }}
        {...rest}
      />
      <output data-testid="cents">{String(cents)}</output>
      <button type="button" onClick={() => setCents(999)}>
        Set
      </button>
    </>
  );
}

const input = () => screen.getByLabelText<HTMLInputElement>("Amount");
const cents = () => screen.getByTestId("cents").textContent;

describe("MoneyField", () => {
  it("opens the decimal keypad and uses a 16px font", () => {
    render(<Harness />);
    expect(input().getAttribute("inputmode")).toBe("decimal");
    expect(input().className).toContain("text-base");
  });

  it("reports cents as you type and keeps the text as typed", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(<Harness onChange={onChange} />);

    await user.type(input(), "1234.");
    expect(input().value).toBe("1234.");
    expect(cents()).toBe("123400");

    await user.type(input(), "5");
    expect(cents()).toBe("123450");
    expect(onChange).toHaveBeenLastCalledWith(123450);
  });

  it("tidies the text on blur", async () => {
    const user = userEvent.setup();
    render(<Harness />);

    await user.type(input(), "1234.5");
    await user.tab();

    expect(input().value).toBe("1,234.50");
    expect(cents()).toBe("123450");
  });

  it("shows a parse error after blur and reports null", async () => {
    const user = userEvent.setup();
    render(<Harness />);

    await user.type(input(), "12.345");
    expect(screen.queryByText("Enter an amount like 12.34")).toBeNull();
    await user.tab();

    expect(screen.getByText("Enter an amount like 12.34")).toBeTruthy();
    expect(input().getAttribute("aria-invalid")).toBe("true");
    expect(input().value).toBe("12.345");
    expect(cents()).toBe("null");
  });

  it("refuses a typed negative by default", async () => {
    const user = userEvent.setup();
    render(<Harness />);

    await user.type(input(), "-5");
    await user.tab();

    expect(cents()).toBe("null");
    expect(
      screen.getByText("Enter the amount without a minus sign"),
    ).toBeTruthy();
  });

  it("refuses zero when allowZero is false", async () => {
    const user = userEvent.setup();
    render(<Harness allowZero={false} />);

    await user.type(input(), "0");
    await user.tab();

    expect(cents()).toBe("null");
    expect(screen.getByText("Enter an amount more than $0")).toBeTruthy();
  });

  it("shows an amount the form sets", async () => {
    const user = userEvent.setup();
    render(<Harness initial={4512} />);
    expect(input().value).toBe("45.12");

    await user.click(screen.getByRole("button", { name: "Set" }));
    expect(input().value).toBe("9.99");
  });

  it("shows the form's error over its own", () => {
    render(<Harness error="Enter an amount" />);
    expect(screen.getByText("Enter an amount")).toBeTruthy();
  });

  it("can hide its label and still be named by it", () => {
    render(<Harness hideLabel />);
    expect(input()).toBeTruthy();
    expect(screen.getByText("Amount").className).toContain("sr-only");
  });
});
