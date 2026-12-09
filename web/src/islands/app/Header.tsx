import { useQuery } from "@tanstack/react-query";

import { getAccounts } from "@app/api/actions";
import { qk } from "@app/api/keys";
import { CogIcon } from "@app/components/icons/Icon";
import { SchemeSwitch } from "@app/components/SchemeSwitch";
import { Wordmark } from "@app/components/Wordmark";
import { AgentAccessMenu } from "@app/islands/app/AgentAccess";
import { Link } from "@app/islands/app/Link";
import { paths, type Route } from "@app/islands/app/route";

const link =
  "inline-flex min-h-8 items-center gap-1.5 rounded-md px-2 text-sm whitespace-nowrap text-muted hover:bg-fill hover:text-fg aria-[current=page]:bg-fill aria-[current=page]:text-fg";

/**
 * The bar across the top: the name, which is the queue; Accounts, which says when one needs
 * connecting again; agent access, the agents let in and a link for another; the color scheme;
 * and Settings.
 */
export function Header({ route }: { route: Route }) {
  const accounts = useQuery({ queryKey: qk.accounts, queryFn: getAccounts });
  const needy = (accounts.data?.accounts ?? []).filter(
    (a) => a.state !== "connected",
  ).length;

  return (
    <header className="border-b border-line bg-bg">
      <div className="mx-auto flex w-full max-w-5xl items-center gap-2 px-(--h-padding) py-1.5">
        <Link href={paths.posts()} className="mr-2 font-semibold">
          <Wordmark />
        </Link>
        <nav className="flex min-w-0 flex-1 gap-0.5">
          <Link
            href={paths.posts()}
            aria-current={route.page === "posts" ? "page" : undefined}
            className={link}
          >
            Posts
          </Link>
          <Link
            href={paths.accounts}
            aria-current={route.page === "accounts" ? "page" : undefined}
            className={link}
            title={
              needy
                ? `${needy === 1 ? "An account needs" : `${needy} accounts need`} connecting again`
                : undefined
            }
          >
            Accounts
            {needy ? (
              <span className="size-2 rounded-full bg-warn" aria-hidden />
            ) : null}
          </Link>
        </nav>
        <AgentAccessMenu />
        <SchemeSwitch />
        <Link
          href={paths.settings}
          aria-current={route.page === "settings" ? "page" : undefined}
          className={link}
          title="Settings"
        >
          <CogIcon />
          <span className="hidden sm:inline">Settings</span>
        </Link>
      </div>
    </header>
  );
}
