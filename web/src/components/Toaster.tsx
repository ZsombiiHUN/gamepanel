import { Toaster as Sonner } from "sonner";
import { CircleAlert, CircleCheck } from "lucide-react";

/**
 * Short confirmations for one-click actions (power, delete, run now) that have no form to show a result in.
 * Unstyled so it uses the panel's own tokens and follows the light and dark themes with them.
 */
export function Toaster() {
  return (
    <Sonner
      position="bottom-right"
      gap={8}
      icons={{
        success: <CircleCheck className="h-4 w-4 text-good-text" aria-hidden />,
        error: <CircleAlert className="h-4 w-4 text-bad-text" aria-hidden />,
      }}
      toastOptions={{
        unstyled: true,
        classNames: {
          toast:
            "flex w-[var(--width)] items-center gap-2.5 rounded-lg border border-line bg-zinc-900 px-4 py-3 text-sm text-zinc-100 shadow-2xl",
          icon: "shrink-0",
        },
      }}
    />
  );
}
