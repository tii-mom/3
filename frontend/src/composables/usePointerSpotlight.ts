/**
 * Writes pointer coordinates as CSS custom properties so decorative spotlight
 * layers can follow the cursor without triggering Vue re-renders.
 *
 * Disabled for touch/pen pointers and prefers-reduced-motion. The markup still
 * has a deterministic CSS fallback position when no pointer is present.
 */
export function usePointerSpotlight() {
  function allowed(event: PointerEvent): boolean {
    if (typeof window === 'undefined') return false
    if (event.pointerType === 'touch') return false
    return !window.matchMedia('(prefers-reduced-motion: reduce)').matches
  }

  function updateSpotlight(event: PointerEvent) {
    if (!allowed(event)) return
    const target = event.currentTarget
    if (!(target instanceof HTMLElement)) return
    const rect = target.getBoundingClientRect()
    target.style.setProperty('--api-pointer-x', `${Math.round(event.clientX - rect.left)}px`)
    target.style.setProperty('--api-pointer-y', `${Math.round(event.clientY - rect.top)}px`)
  }

  function resetSpotlight(event: PointerEvent) {
    const target = event.currentTarget
    if (!(target instanceof HTMLElement)) return
    target.style.removeProperty('--api-pointer-x')
    target.style.removeProperty('--api-pointer-y')
  }

  return { updateSpotlight, resetSpotlight }
}
