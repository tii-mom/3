import { onBeforeUnmount, onMounted, ref, type Ref } from 'vue'

/**
 * Lightweight section spy for the docs table of contents.
 * Uses one passive scroll listener plus requestAnimationFrame coalescing.
 */
export function useScrollSpy(ids: readonly string[], offset = 148): { activeId: Ref<string> } {
  const activeId = ref('')
  let frame = 0

  function update() {
    frame = 0
    if (typeof window === 'undefined') return

    let current = ''
    for (const id of ids) {
      const element = document.getElementById(id)
      if (!element) continue
      if (element.getBoundingClientRect().top <= offset) current = id
      else break
    }

    const root = document.documentElement
    if (window.innerHeight + window.scrollY >= root.scrollHeight - 2) {
      current = ids[ids.length - 1] || current
    }
    activeId.value = current
  }

  function schedule() {
    if (frame) return
    frame = window.requestAnimationFrame(update)
  }

  onMounted(() => {
    update()
    window.addEventListener('scroll', schedule, { passive: true })
    window.addEventListener('resize', schedule, { passive: true })
  })

  onBeforeUnmount(() => {
    if (frame) window.cancelAnimationFrame(frame)
    window.removeEventListener('scroll', schedule)
    window.removeEventListener('resize', schedule)
  })

  return { activeId }
}
