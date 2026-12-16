import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import { z } from "zod";
import { ApiError } from "@/core/api/client";
import { useLogin } from "./api";

// Mirrors the API: both fields are required, nothing more. The password
// rules (length) are checked when it is set with lmctl, not at login.
const loginSchema = z.object({
  email: z.string().trim().min(1, "Enter your email"),
  password: z.string().min(1, "Enter your password"),
});

type LoginValues = z.infer<typeof loginSchema>;

const inputClass =
  "mt-1 block min-h-11 w-full rounded-lg border border-slate-300 bg-white px-3 text-base text-slate-900 focus:border-teal-700 focus:ring-2 focus:ring-teal-700/30 focus:outline-none aria-invalid:border-red-600";

export function LoginPage() {
  const login = useLogin();
  const {
    register,
    handleSubmit,
    formState: { errors },
  } = useForm<LoginValues>({
    resolver: zodResolver(loginSchema),
    defaultValues: { email: "", password: "" },
  });

  const onSubmit = handleSubmit((values) => login.mutate(values));

  return (
    <main className="flex min-h-dvh items-center justify-center bg-slate-50 px-4 pt-[env(safe-area-inset-top)] pb-[env(safe-area-inset-bottom)]">
      <div className="w-full max-w-sm rounded-2xl border border-slate-200 bg-white p-6 shadow-sm">
        <p className="text-lg font-bold text-teal-700">Life Manager</p>
        <h1 className="mt-1 text-2xl font-semibold text-slate-900">Log in</h1>

        <form
          noValidate
          onSubmit={onSubmit}
          className="mt-6 flex flex-col gap-4"
        >
          <div>
            <label
              htmlFor="email"
              className="text-sm font-medium text-slate-700"
            >
              Email
            </label>
            <input
              id="email"
              type="email"
              inputMode="email"
              autoComplete="username"
              autoCapitalize="none"
              autoCorrect="off"
              spellCheck={false}
              aria-invalid={errors.email ? true : undefined}
              aria-describedby={errors.email ? "email-error" : undefined}
              className={inputClass}
              {...register("email")}
            />
            {errors.email && (
              <p id="email-error" className="mt-1 text-sm text-red-700">
                {errors.email.message}
              </p>
            )}
          </div>

          <div>
            <label
              htmlFor="password"
              className="text-sm font-medium text-slate-700"
            >
              Password
            </label>
            <input
              id="password"
              type="password"
              autoComplete="current-password"
              aria-invalid={errors.password ? true : undefined}
              aria-describedby={errors.password ? "password-error" : undefined}
              className={inputClass}
              {...register("password")}
            />
            {errors.password && (
              <p id="password-error" className="mt-1 text-sm text-red-700">
                {errors.password.message}
              </p>
            )}
          </div>

          <button
            type="submit"
            disabled={login.isPending}
            className="mt-2 min-h-11 rounded-lg bg-teal-700 px-4 font-medium text-white disabled:opacity-60"
          >
            {login.isPending ? "Logging in…" : "Log in"}
          </button>

          {login.error && (
            <p role="alert" className="text-sm text-red-700">
              {loginErrorMessage(login.error)}
            </p>
          )}
        </form>
      </div>
    </main>
  );
}

function loginErrorMessage(err: Error): string {
  // The API's messages are written for people ("invalid email or password",
  // "too many failed login attempts, try again later") but start lowercase,
  // Go style, so capitalize the first letter for display.
  if (err instanceof ApiError && err.code !== "unexpected_response") {
    return err.message.charAt(0).toUpperCase() + err.message.slice(1);
  }
  if (err instanceof ApiError) {
    return "Something went wrong on the server. Try again in a moment.";
  }
  // fetch rejects with a TypeError when the network is down.
  return "Could not reach the server. Check your connection and try again.";
}
