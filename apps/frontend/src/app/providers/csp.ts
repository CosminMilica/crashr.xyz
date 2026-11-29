import { z } from 'zod'

// The production policy (security.csp) forbids eval, which zod would probe for
// to compile its object parsers. main.ts imports this module first, so every
// schema is built after this setting and parses without eval.
z.config({ jitless: true })

/**
 * The response's Content-Security-Policy nonce, or `undefined` without one.
 *
 * With `security.csp`, Vite writes a nonce placeholder on its own tags and into
 * `<meta property="csp-nonce">` (`html.cspNonce`), and nginx replaces it per
 * response. Code that inserts `<style>` elements at runtime passes it on, so a
 * policy without 'unsafe-inline' still admits them. Browsers hide a parsed
 * nonce attribute and keep the value on the `nonce` property.
 */
export function cspNonce(doc: Document = document): string | undefined {
  const meta = doc.querySelector<HTMLMetaElement>('meta[property="csp-nonce"]')
  return meta?.nonce || meta?.getAttribute('nonce') || undefined
}

interface Inserts {
  appendChild: <T extends Node>(node: T) => T
  insertBefore: <T extends Node>(node: T, child: Node | null) => T
}

/**
 * Stamp the nonce on `<style>` elements inserted without one, as the policy
 * judges a style when it is inserted: Nuxt UI's palette placeholder and VueUse's
 * colour-mode switch add theirs directly. Runs once, before the app starts.
 */
export function nonceInsertedStyles(nonce: string | undefined, target: Inserts = Node.prototype): void {
  if (!nonce) return
  const stamp = (node: Node) => {
    if (node instanceof HTMLStyleElement && !node.nonce && !node.getAttribute('nonce')) node.setAttribute('nonce', nonce)
  }
  const { appendChild, insertBefore } = target
  target.appendChild = function <T extends Node>(this: Node, node: T): T {
    stamp(node)
    return appendChild.call(this, node) as T
  }
  target.insertBefore = function <T extends Node>(this: Node, node: T, child: Node | null): T {
    stamp(node)
    return insertBefore.call(this, node, child) as T
  }
}
