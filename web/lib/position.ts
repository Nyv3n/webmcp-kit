// Popups (menus, combobox lists) are placed with position: fixed next to the control that opened them, so a
// scrolling table, a dialog body or any other overflow container cannot clip them.

export interface AnchorOptions {
  /** left: left edges line up; right: right edges line up; stretch: as wide as the anchor. */
  align?: 'left' | 'right' | 'stretch';
  /** Pixels between the anchor and the popup. */
  gap?: number;
}

/**
 * anchorPopup places pop below anchor (above it when there is no room below), inside the viewport, and keeps
 * it there while the page scrolls or resizes. An ancestor with a transform or a backdrop filter moves the
 * origin of position: fixed; the popup measures that origin and corrects for it. Returns a function that
 * stops following.
 */
export function anchorPopup(anchor: HTMLElement, pop: HTMLElement, opts: AnchorOptions = {}): () => void {
  const align = opts.align ?? 'left';
  const gap = opts.gap ?? 8;

  function place() {
    const a = anchor.getBoundingClientRect();
    const s = pop.style;
    s.position = 'fixed';
    s.top = '0px';
    s.left = '0px';
    s.right = 'auto';
    s.bottom = 'auto';
    if (align === 'stretch') s.width = `${a.width}px`;
    const origin = pop.getBoundingClientRect();
    const vw = window.innerWidth || document.documentElement.clientWidth;
    const vh = window.innerHeight || document.documentElement.clientHeight;
    let top = a.bottom + gap;
    if (top + origin.height > vh && a.top - gap - origin.height >= 0) top = a.top - gap - origin.height;
    let left = align === 'right' ? a.right - origin.width : a.left;
    left = Math.max(0, Math.min(left, vw - origin.width));
    s.top = `${top - origin.top}px`;
    s.left = `${left - origin.left}px`;
  }

  place();
  window.addEventListener('scroll', place, true);
  window.addEventListener('resize', place);
  return () => {
    window.removeEventListener('scroll', place, true);
    window.removeEventListener('resize', place);
  };
}
