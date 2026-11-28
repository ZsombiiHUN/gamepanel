<script setup lang="ts">
// Motion for the whole site, kept small because readers see it on every page:
// a short crossfade between pages, a sidebar marker that slides to the page you
// opened, and a theme switch that spreads from the button you pressed. All of it
// is skipped when the reader has asked for reduced motion.
import DefaultTheme from 'vitepress/theme'
import { useData, useRouter } from 'vitepress'
import { nextTick, onBeforeUnmount, onMounted, provide, watch } from 'vue'

const { isDark } = useData()
const router = useRouter()

const still = () => !('startViewTransition' in document) || matchMedia('(prefers-reduced-motion: reduce)').matches

/* ---------- theme: a circle grows from the switch ---------- */

provide('toggle-appearance', async (e: MouseEvent) => {
  if (still()) {
    isDark.value = !isDark.value
    return
  }
  // A keyboard press has no pointer position; start from the button instead.
  let { clientX: x, clientY: y } = e
  if (!e.detail && e.currentTarget instanceof Element) {
    const r = e.currentTarget.getBoundingClientRect()
    x = r.left + r.width / 2
    y = r.top + r.height / 2
  }
  const radius = Math.hypot(Math.max(x, innerWidth - x), Math.max(y, innerHeight - y))
  const root = document.documentElement
  root.classList.add('vt-theme')
  const t = document.startViewTransition(async () => {
    isDark.value = !isDark.value
    await nextTick()
  })
  t.finished.finally(() => root.classList.remove('vt-theme'))
  await t.ready
  root.animate(
    { clipPath: [`circle(0px at ${x}px ${y}px)`, `circle(${radius}px at ${x}px ${y}px)`] },
    { duration: 420, easing: 'cubic-bezier(0.4, 0, 0.2, 1)', pseudoElement: '::view-transition-new(root)' },
  )
})

/* ---------- pages: a short crossfade ----------
   The browser holds a picture of the old page while VitePress swaps in the
   new one, then fades between them. If the new page is slow to load, the
   picture lets go after a moment instead of freezing the screen. */

let settle: (() => void) | undefined
const prevBefore = router.onBeforePageLoad
router.onBeforePageLoad = async (href) => {
  if ((await prevBefore?.(href)) === false) return false
  if (settle || still()) return
  const to = new URL(href, location.href).pathname
  if (to === router.route.path) return
  const done = new Promise<void>((resolve) => {
    const timer = setTimeout(() => finish(), 800)
    const finish = () => {
      clearTimeout(timer)
      settle = undefined
      resolve()
    }
    settle = finish
  })
  document.startViewTransition(() => done)
}

watch(
  () => router.route.path,
  async () => {
    if (!settle) return
    await nextTick()
    // VitePress scrolls in its own nextTick; let that land in the new picture.
    setTimeout(() => settle?.())
  },
  { flush: 'post' },
)

/* ---------- sidebar: one marker that slides ---------- */

let marker: HTMLElement | undefined
let observed: Element | undefined
const ro = typeof ResizeObserver === 'undefined' ? undefined : new ResizeObserver(() => place(false))

function place(animate: boolean) {
  const nav = document.getElementById('VPSidebarNav')
  if (!nav) return
  if (observed !== nav) {
    if (observed) ro?.unobserve(observed)
    ro?.observe(nav)
    observed = nav
  }
  if (!marker || marker.parentElement !== nav) {
    marker = document.createElement('div')
    marker.className = 'gp-sidebar-marker'
    marker.setAttribute('aria-hidden', 'true')
    nav.append(marker)
    animate = false
  }
  nav.classList.add('has-marker')
  const items = nav.querySelectorAll('.VPSidebarItem.is-active > .item')
  const item = items[items.length - 1]
  if (!item || !(item as HTMLElement).offsetParent) {
    marker.style.opacity = '0'
    return
  }
  const n = nav.getBoundingClientRect()
  const r = item.getBoundingClientRect()
  const wasHidden = marker.style.opacity === '0'
  marker.classList.toggle('instant', !animate || wasHidden)
  marker.style.transform = `translate(${r.left - n.left}px, ${r.top - n.top}px)`
  marker.style.width = `${r.width}px`
  marker.style.height = `${r.height}px`
  marker.style.opacity = '1'
}

watch(
  () => router.route.path,
  () => nextTick(() => requestAnimationFrame(() => place(true))),
)
onMounted(() => requestAnimationFrame(() => place(false)))
onBeforeUnmount(() => ro?.disconnect())
</script>

<template>
  <DefaultTheme.Layout />
</template>
