export type AdminLocationPinTone = 'chosen' | 'candidate' | 'former'

const TONES = {
  chosen:
    'z-10 size-11 bg-accent text-lg text-white shadow-[4px_4px_0_#27272a] cursor-grab active:cursor-grabbing',
  candidate: 'size-8 bg-surface text-sm text-ink cursor-pointer',
  former: 'size-8 border-dashed bg-surface text-base text-primary',
} satisfies Record<AdminLocationPinTone, string>

/** A numbered square on a tip whose dot is the point itself. */
export function createLocationPin(
  tone: AdminLocationPinTone,
  text: string,
  label: string,
): HTMLElement {
  const pin = document.createElement(tone === 'former' ? 'div' : 'button')
  if (pin instanceof HTMLButtonElement) pin.type = 'button'
  else pin.setAttribute('role', 'img')
  pin.setAttribute('aria-label', label)
  pin.dataset.locationPin = tone
  pin.className =
    'group flex flex-col items-center outline-none focus-visible:ring-0'
  const box = document.createElement('span')
  box.className = `grid place-items-center border-2 border-ink font-mono font-bold group-focus-visible:outline-[3px] group-focus-visible:outline-offset-2 group-focus-visible:outline-accent ${TONES[tone]}`
  box.textContent = text
  const tip = document.createElement('span')
  tip.className =
    'h-2 w-3 -mt-px bg-ink [clip-path:polygon(0_0,100%_0,50%_100%)]'
  const dot = document.createElement('span')
  dot.className = `-mt-1 -mb-1 size-2.5 rounded-full border-2 border-white bg-ink`
  pin.append(box, tip, dot)
  return pin
}
