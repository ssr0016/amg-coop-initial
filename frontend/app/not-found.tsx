import Link from "next/link";
import { ArrowRight, Sprout } from "lucide-react";

export default function NotFound() {
  return <main className="wrap inner">
    <section className="panel stack max-w-xl">
      <Link href="/" className="brand"><Sprout size={21} aria-hidden /> AMG Co-op Market</Link>
      <h1>Page not found</h1>
      <div><Link href="/#catalog" className="button">Browse products <ArrowRight size={17} aria-hidden /></Link></div>
    </section>
  </main>;
}
