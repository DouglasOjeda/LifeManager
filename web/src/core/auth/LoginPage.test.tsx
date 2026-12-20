import { act, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import {
  apiError,
  jsonResponse,
  renderApp,
  stubSession,
  testMe,
} from "@/test/renderApp";
import { currentMonth, formatMonth } from "@/lib/dates";

type LoginHandler = (
  init: RequestInit | undefined,
) => Response | Promise<Response>;

/** Renders /login logged out. A 2xx from `login` starts the stub session. */
async function renderLogin(login: LoginHandler) {
  const { session, fetchMock } = stubSession({
    extra: {
      "POST /auth/login": async (init) => {
        const response = await login(init);
        if (response.ok) session.loggedIn = true;
        return response;
      },
    },
  });
  const result = renderApp("/login");
  await screen.findByRole("heading", { name: "Log in" });
  return { ...result, fetchMock };
}

async function fillAndSubmit(email: string, password: string) {
  const user = userEvent.setup();
  if (email) await user.type(screen.getByLabelText("Email"), email);
  if (password) await user.type(screen.getByLabelText("Password"), password);
  await user.click(screen.getByRole("button", { name: "Log in" }));
}

function loginCalls(
  fetchMock: Awaited<ReturnType<typeof renderLogin>>["fetchMock"],
) {
  return fetchMock.mock.calls.filter(([url]) => url === "/api/v1/auth/login");
}

describe("LoginPage", () => {
  it("sets autocomplete so iPhone password autofill works", async () => {
    await renderLogin(() => jsonResponse(200, testMe));

    const email = screen.getByLabelText("Email");
    const password = screen.getByLabelText("Password");
    expect(email.getAttribute("autocomplete")).toBe("username");
    expect(password.getAttribute("autocomplete")).toBe("current-password");
    expect(password.getAttribute("type")).toBe("password");
  });

  it("requires email and password without calling the API", async () => {
    const { fetchMock } = await renderLogin(() => jsonResponse(200, testMe));

    await fillAndSubmit("", "");

    expect(await screen.findByText("Enter your email")).toBeTruthy();
    expect(screen.getByText("Enter your password")).toBeTruthy();
    expect(screen.getByLabelText("Email").getAttribute("aria-invalid")).toBe(
      "true",
    );
    expect(loginCalls(fetchMock)).toHaveLength(0);
  });

  it("treats a blank email as missing", async () => {
    const { fetchMock } = await renderLogin(() => jsonResponse(200, testMe));

    await fillAndSubmit("   ", "correct horse battery");

    expect(await screen.findByText("Enter your email")).toBeTruthy();
    expect(screen.queryByText("Enter your password")).toBeNull();
    expect(loginCalls(fetchMock)).toHaveLength(0);
  });

  it("posts the trimmed email and the password", async () => {
    const { fetchMock } = await renderLogin(() => jsonResponse(200, testMe));

    await fillAndSubmit(" douglas@example.com ", "correct horse battery");

    await screen.findByText(formatMonth(currentMonth()));
    const [, init] = loginCalls(fetchMock)[0] ?? [];
    expect(init?.method).toBe("POST");
    expect(JSON.parse(String(init?.body))).toEqual({
      email: "douglas@example.com",
      password: "correct horse battery",
    });
  });

  it("shows the API message for a wrong password", async () => {
    await renderLogin(() =>
      apiError(401, "unauthenticated", "invalid email or password"),
    );

    await fillAndSubmit("douglas@example.com", "wrong password!");

    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toBe("Invalid email or password");
    expect(screen.getByLabelText("Password")).toBeTruthy();
  });

  it("shows the API message when rate limited", async () => {
    await renderLogin(() =>
      apiError(
        429,
        "rate_limited",
        "too many failed login attempts, try again later",
      ),
    );

    await fillAndSubmit("douglas@example.com", "wrong password!");

    expect((await screen.findByRole("alert")).textContent).toBe(
      "Too many failed login attempts, try again later",
    );
  });

  it("explains a network failure", async () => {
    await renderLogin(() => {
      throw new TypeError("Failed to fetch");
    });

    await fillAndSubmit("douglas@example.com", "correct horse battery");

    expect((await screen.findByRole("alert")).textContent).toContain(
      "Could not reach the server",
    );
  });

  it("disables the button while logging in", async () => {
    let answer: (r: Response) => void = () => {};
    await renderLogin(() => new Promise<Response>((r) => (answer = r)));

    await fillAndSubmit("douglas@example.com", "correct horse battery");

    const button = await screen.findByRole("button", { name: "Logging in…" });
    expect(button.hasAttribute("disabled")).toBe(true);

    act(() => answer(jsonResponse(200, testMe)));
    await screen.findByText(formatMonth(currentMonth()));
  });
});
