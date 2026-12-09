import { Boundary } from "@app/components/Boundary";
import { Accounts } from "@app/islands/app/Accounts";
import { Header } from "@app/islands/app/Header";
import { Link } from "@app/islands/app/Link";
import { Posts } from "@app/islands/app/Posts";
import { paths, useRoute, type Route } from "@app/islands/app/route";
import { Settings } from "@app/islands/app/Settings";

export function App() {
  const route = useRoute();
  return (
    <div className="flex min-h-dvh flex-col">
      <Header route={route} />
      <Boundary what="This page" key={route.page}>
        <Page route={route} />
      </Boundary>
    </div>
  );
}

function Page({ route }: { route: Route }) {
  switch (route.page) {
    case "posts":
      return <Posts tab={route.tab} open={route.open} tag={route.tag} />;
    case "accounts":
      return <Accounts />;
    case "settings":
      return <Settings />;
    case "missing":
      return (
        <main className="flex flex-1 flex-col items-center justify-center gap-3 p-4">
          <p className="text-sm text-muted">
            There is nothing at this address.
          </p>
          <Link href={paths.posts()} className="text-sm underline">
            Go to the queue
          </Link>
        </main>
      );
  }
}
