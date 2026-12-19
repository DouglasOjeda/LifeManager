import { useRegisterSW } from "virtual:pwa-register/react";

/**
 * "New version available" after a deploy. The app never reloads by itself
 * (a half typed expense would be lost); it waits for this tap. Sheets and
 * dialogs cover the banner, so it cannot be tapped while quick add is open.
 */
export function UpdateBanner() {
  const {
    needRefresh: [needRefresh],
    updateServiceWorker,
  } = useRegisterSW();

  if (!needRefresh) return null;
  return (
    <div className="mx-auto w-full max-w-3xl px-4 pb-2">
      <button
        type="button"
        onClick={() => void updateServiceWorker(true)}
        className="flex min-h-11 w-full items-center justify-center rounded-lg bg-teal-700 px-4 text-sm font-medium text-white hover:bg-teal-800"
      >
        New version available, tap to update
      </button>
    </div>
  );
}
