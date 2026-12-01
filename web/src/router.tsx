import { noop, type QueryClient } from "@tanstack/react-query";
import {
  createRootRouteWithContext,
  createRoute,
  createRouter,
  Link,
  Outlet,
  redirect,
  type ErrorComponentProps,
  type RouterHistory,
} from "@tanstack/react-router";
import { AlertTriangle, Compass, Lock } from "lucide-react";
import { ApiError } from "./api/client";
import {
  authOptionsQuery,
  auditQuery,
  databaseHostsQuery,
  eggsQuery,
  meQuery,
  nodesQuery,
  serverQuery,
  serversQuery,
} from "./api/queries";
import { Empty } from "./components/ui";
import { errorText } from "./lib/problem";
import { GROUPS } from "./lib/servers";
import { oneOf, page, text } from "./lib/search";
import { TABS } from "./lib/tabs";
import { AccountPage } from "./pages/AccountPage";
import { AppShell } from "./pages/AppShell";
import { AuditPage } from "./pages/AuditPage";
import { CreateServerPage } from "./pages/CreateServerPage";
import { DatabaseHostsPage } from "./pages/DatabaseHostsPage";
import { EggsPage } from "./pages/EggsPage";
import { LoginPage } from "./pages/LoginPage";
import { NodesPage } from "./pages/NodesPage";
import { ForgotPage, RegisterPage, ResetPage } from "./pages/PasswordPages";
import { ServerDetailPage } from "./pages/ServerDetailPage";
import { ServersPage } from "./pages/ServersPage";
import { SetupPage } from "./pages/SetupPage";
import { useTranslation } from "react-i18next";

export interface RouterContext {
  queryClient: QueryClient;
}

function NotFound() {
  const { t } = useTranslation();
  return (
    <div className="mx-auto max-w-md px-6 pt-24">
      <Empty icon={<Compass className="h-5 w-5" aria-hidden />} title={t("router.pageNotFound")}>
        {t("router.noSuchAddress")}{" "}
        <Link to="/" className="link">
          {t("router.backToYourServers")}
        </Link>
      </Empty>
    </div>
  );
}

/** Last stop for a page that failed to load or crashed: a plain message and a way out, never a stack trace. */
function AppError({ error }: ErrorComponentProps) {
  const { t } = useTranslation();
  return (
    <div role="alert" className="mx-auto max-w-md px-6 pt-24">
      <Empty
        icon={<AlertTriangle className="h-5 w-5" aria-hidden />}
        title={t("router.thisPageCouldNotBe")}
      >
        {errorText(error)}{" "}
        <button type="button" className="link" onClick={() => window.location.reload()}>
          {t("router.reload")}
        </button>
      </Empty>
    </div>
  );
}

class Forbidden extends Error {}

function ForbiddenPage({ error }: ErrorComponentProps) {
  const { t } = useTranslation();
  if (!(error instanceof Forbidden)) throw error;
  return (
    <div role="alert" className="mx-auto max-w-md pt-10">
      <Empty icon={<Lock className="h-5 w-5" aria-hidden />} title={t("router.administratorsOnly")}>
        {t("router.youNeedAdministratorAccessTo")}
      </Empty>
    </div>
  );
}

/** The signed-in user, or null when there is no session. Other failures are real errors. */
async function currentUser(queryClient: QueryClient) {
  try {
    return await queryClient.query({ ...meQuery, staleTime: "static" });
  } catch (err) {
    if (err instanceof ApiError && err.status === 401) return null;
    throw err;
  }
}

/** A fresh panel with no account yet: everyone goes to first-run setup. A failure to ask is not fatal here. */
async function setupOpen(queryClient: QueryClient) {
  try {
    return (await queryClient.query({ ...authOptionsQuery, staleTime: 0 })).setup;
  } catch {
    return false;
  }
}

const rootRoute = createRootRouteWithContext<RouterContext>()({
  component: Outlet,
  notFoundComponent: NotFound,
  errorComponent: AppError,
});

const loginRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/login",
  component: LoginPage,
  validateSearch: (s: Record<string, unknown>): { sso?: string; sso_error?: string } => ({
    sso: text(s.sso),
    sso_error: text(s.sso_error),
  }),
  // Already signed in: skip the form. A panel without accounts has nobody to sign in yet.
  beforeLoad: async ({ context }) => {
    if (await currentUser(context.queryClient)) throw redirect({ to: "/" });
    if (await setupOpen(context.queryClient)) throw redirect({ to: "/setup" });
  },
});

const setupRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/setup",
  component: SetupPage,
});

// Pages for people who are not signed in. Signed-in visitors skip forgot and sign-up.
const skipWhenSignedIn = async ({ context }: { context: RouterContext }) => {
  if (await currentUser(context.queryClient)) throw redirect({ to: "/" });
};
const forgotRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/forgot",
  component: ForgotPage,
  beforeLoad: skipWhenSignedIn,
});
const resetRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/reset",
  component: ResetPage,
});
const registerRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/register",
  component: RegisterPage,
  beforeLoad: skipWhenSignedIn,
});

/** Everything behind sign-in. `me` is resolved before any page renders, so pages never handle "not signed in". */
const appRoute = createRoute({
  getParentRoute: () => rootRoute,
  id: "app",
  component: AppShell,
  beforeLoad: async ({ context, location }) => {
    const me = await currentUser(context.queryClient);
    if (!me) throw redirect({ to: (await setupOpen(context.queryClient)) ? "/setup" : "/login" });
    // The panel requires two factors and this session has not used them yet:
    // only the account page (where they are set up) works.
    if (me.mfa_required && location.pathname !== "/account") throw redirect({ to: "/account" });
    return { me };
  },
});

/*
 * Loaders only start fetching early (and on link hover); pages still read their data with
 * useQuery, so loading and error states stay inline instead of replacing the whole page.
 */
const indexRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/",
  component: ServersPage,
  validateSearch: (
    s: Record<string, unknown>,
  ): { q?: string; status?: (typeof GROUPS)[number] } => ({
    q: text(s.q),
    status: oneOf(s.status, GROUPS),
  }),
  loader: ({ context }) => void context.queryClient.query(serversQuery).catch(noop),
});
const serverRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/servers/$uuid",
  component: ServerDetailPage,
  validateSearch: (
    s: Record<string, unknown>,
  ): { tab: (typeof TABS)[number]; dir?: string; q?: string } => ({
    tab: oneOf(s.tab, TABS) ?? "console",
    dir: text(s.dir),
    q: text(s.q),
  }),
  loader: ({ context, params }) =>
    void context.queryClient.query(serverQuery(params.uuid)).catch(noop),
});

/**
 * Pterodactyl's address for a server, /server/<first 8 characters of its id>: billing
 * modules (WHMCS, Paymenter) link customers there. Opens that server, or the server
 * list searched for it when the identifier matches none or several.
 */
const pteroServerRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/server/$identifier",
  beforeLoad: async ({ context, params }) => {
    const id = params.identifier.toLowerCase();
    const servers = await context.queryClient.query(serversQuery).catch(() => []);
    const hits = /^[0-9a-f-]{8,36}$/.test(id) ? servers.filter((s) => s.uuid.startsWith(id)) : [];
    const [only, ...more] = hits;
    if (only && more.length === 0)
      throw redirect({
        to: "/servers/$uuid",
        params: { uuid: only.uuid },
        search: { tab: "console" },
      });
    throw redirect({ to: "/", search: { q: params.identifier } });
  },
});

const accountRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/account",
  component: AccountPage,
  validateSearch: (s: Record<string, unknown>): { sso_linked?: string; sso_error?: string } => ({
    sso_linked: text(s.sso_linked),
    sso_error: text(s.sso_error),
  }),
});

/** Pages only administrators may open. */
const adminRoute = createRoute({
  getParentRoute: () => appRoute,
  id: "admin",
  // Checked before any child loader runs, so a non-admin never triggers admin requests.
  beforeLoad: ({ context }) => {
    if (!context.me.is_admin) throw new Forbidden();
  },
  errorComponent: ForbiddenPage,
});
const newServerRoute = createRoute({
  getParentRoute: () => adminRoute,
  path: "/servers/new",
  component: CreateServerPage,
  loader: ({ context }) => {
    void context.queryClient.query(nodesQuery).catch(noop);
    void context.queryClient.query(eggsQuery).catch(noop);
  },
});
const nodesRoute = createRoute({
  getParentRoute: () => adminRoute,
  path: "/nodes",
  component: NodesPage,
  loader: ({ context }) => void context.queryClient.query(nodesQuery).catch(noop),
});
const eggsRoute = createRoute({
  getParentRoute: () => adminRoute,
  path: "/eggs",
  component: EggsPage,
  loader: ({ context }) => void context.queryClient.query(eggsQuery).catch(noop),
});
const databaseHostsRoute = createRoute({
  getParentRoute: () => adminRoute,
  path: "/database-hosts",
  component: DatabaseHostsPage,
  loader: ({ context }) => {
    void context.queryClient.query(databaseHostsQuery).catch(noop);
    void context.queryClient.query(nodesQuery).catch(noop);
  },
});
const auditRoute = createRoute({
  getParentRoute: () => adminRoute,
  path: "/audit",
  component: AuditPage,
  validateSearch: (s: Record<string, unknown>): { q?: string; page?: number } => ({
    q: text(s.q),
    page: page(s.page),
  }),
  loaderDeps: ({ search }) => ({ q: search.q ?? "", page: search.page ?? 0 }),
  loader: ({ context, deps }) =>
    void context.queryClient.query(auditQuery(deps.q, deps.page)).catch(noop),
});

const routeTree = rootRoute.addChildren([
  loginRoute,
  setupRoute,
  forgotRoute,
  resetRoute,
  registerRoute,
  appRoute.addChildren([
    indexRoute,
    serverRoute,
    pteroServerRoute,
    accountRoute,
    adminRoute.addChildren([newServerRoute, nodesRoute, eggsRoute, databaseHostsRoute, auditRoute]),
  ]),
]);

export function createAppRouter(queryClient: QueryClient, history?: RouterHistory) {
  return createRouter({ routeTree, history, context: { queryClient }, defaultPreload: "intent" });
}

declare module "@tanstack/react-router" {
  interface Register {
    router: ReturnType<typeof createAppRouter>;
  }
}
