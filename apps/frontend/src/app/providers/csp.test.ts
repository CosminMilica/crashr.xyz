import { afterEach, expect, it } from 'vitest'
import { cspNonce, nonceInsertedStyles } from './csp'

afterEach(() => document.head.querySelectorAll('meta[property="csp-nonce"]').forEach(meta => meta.remove()))

it('reads the nonce Vite writes into the csp-nonce meta tag', () => {
  const meta = document.createElement('meta')
  meta.setAttribute('property', 'csp-nonce')
  meta.setAttribute('nonce', 'r4nd0m')
  document.head.append(meta)
  expect(cspNonce()).toBe('r4nd0m')
})

it('is undefined without a policy', () => {
  expect(cspNonce()).toBeUndefined()
})

it('stamps the nonce on styles inserted without one, and leaves the rest alone', () => {
  const host = document.createElement('div')
  const target = {
    appendChild: <T extends Node>(node: T): T => host.appendChild(node),
    insertBefore: <T extends Node>(node: T, child: Node | null): T => host.insertBefore(node, child),
  }
  nonceInsertedStyles('r4nd0m', target)
  const bare = document.createElement('style')
  const stamped = document.createElement('style')
  stamped.setAttribute('nonce', 'theirs')
  const other = document.createElement('p')
  target.appendChild(bare)
  target.insertBefore(stamped, bare)
  target.appendChild(other)
  expect(bare.getAttribute('nonce')).toBe('r4nd0m')
  expect(stamped.getAttribute('nonce')).toBe('theirs')
  expect(other.hasAttribute('nonce')).toBe(false)
  expect([...host.children]).toEqual([stamped, bare, other])
})

it('changes nothing without a policy', () => {
  const appendChild = <T extends Node>(node: T): T => node
  const target = { appendChild, insertBefore: appendChild }
  nonceInsertedStyles(undefined, target)
  expect(target.appendChild).toBe(appendChild)
})
