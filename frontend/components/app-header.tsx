import { Logo } from "@/components/logo";
import { ThemeToggle } from "@/components/theme-toggle";
import { NotificationBell } from "@/components/notification-bell";
import { cn } from "@/lib/utils";

/**
 * Shared sticky header for the authenticated app pages. `children` is the
 * right-side content (links / actions); the theme toggle is always present.
 * `width` matches the page's main content max-width so they align.
 */
export function AppHeader({
  children,
  width = "max-w-6xl",
}: {
  children?: React.ReactNode;
  width?: string;
}) {
  return (
    <header className="sticky top-0 z-40 border-b border-line bg-paper/85 backdrop-blur-md">
      <div className={cn("mx-auto flex h-16 items-center justify-between px-5", width)}>
        <Logo />
        <div className="flex items-center gap-2 sm:gap-3">
          {children}
          <NotificationBell />
          <ThemeToggle />
        </div>
      </div>
    </header>
  );
}
