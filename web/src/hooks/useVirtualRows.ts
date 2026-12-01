import { useState } from "react";
import { useWindowVirtualizer } from "@tanstack/react-virtual";

/**
 * Past this many rows only the ones near the viewport are rendered. Below it every row stays in the
 * page, so find-in-page, screen readers and tests see them all, as before.
 */
export const VIRTUAL_THRESHOLD = 300;

/**
 * Window-scrolled virtual rows for a table body. Put `anchor` on the <tbody>, render `indexes`, give each
 * row `ref={measure}` and `data-index`, and pad with spacer rows of `top` and `bottom` pixels so the
 * scroll height stays true.
 */
export function useVirtualRows(count: number, estimate = 45) {
  const enabled = count > VIRTUAL_THRESHOLD;
  // Where the body starts on the page; rows are positioned from there. A callback ref measures it on mount.
  const [margin, setMargin] = useState(0);
  const anchor = (el: HTMLElement | null) => {
    if (!el) return;
    const top = el.getBoundingClientRect().top + window.scrollY;
    if (Math.abs(top - margin) > 1) setMargin(top);
  };
  const v = useWindowVirtualizer({
    count,
    estimateSize: () => estimate,
    // A row that is not laid out (a hidden tab, jsdom) measures 0; keep the estimate rather than packing in every row.
    measureElement: (el) => el.getBoundingClientRect().height || estimate,
    overscan: 12,
    scrollMargin: margin,
    enabled,
  });
  if (!enabled)
    return {
      anchor,
      indexes: Array.from({ length: count }, (_, i) => i),
      top: 0,
      bottom: 0,
      measure: undefined,
    };
  const items = v.getVirtualItems();
  const first = items[0];
  const last = items.at(-1);
  return {
    anchor,
    indexes: items.map((i) => i.index),
    top: first ? first.start - margin : 0,
    bottom: last ? v.getTotalSize() - (last.end - margin) : 0,
    measure: v.measureElement,
  };
}
