import { useHome } from "@/screens/home/hook";
import { HomeView } from "@/screens/home/view";

export function Home() {
  return <HomeView screen={useHome()} />;
}
