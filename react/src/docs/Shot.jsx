import { useEffect, useState } from 'react'
import { createPortal } from 'react-dom'
import { DZoom, DClose } from './DocsIcons.jsx'

/**
 * Intrinsic size [width, height] of each file in public/guide, so the image holds its space
 * while it lazy-loads (no layout shift). Update an entry when a screenshot is retaken at a new size.
 * Names missing here fall back to the default for their kind.
 */
export const SHOT_SIZES = {
  budget: [1280, 758],
  'calendar-month': [1280, 1172],
  'calendar-week': [1280, 914],
  chores: [1280, 1210],
  dashboard: [1280, 1003],
  family: [1280, 730],
  goals: [1280, 800],
  meals: [1280, 1599],
  'reminders-calendar': [1280, 2834],
  'settings-members': [1280, 800],
  spending: [1280, 765],
  today: [1280, 1336],
  'tv-board': [1280, 720],
  'widgets-edit': [1280, 1308],
}
const DEFAULT_DESKTOP = [1280, 800]
const DEFAULT_PHONE = [390, 844]

/** A screenshot of the real app (react/public/guide/<name>.jpg). Click to zoom. */
export default function Shot({ name, alt, phone = false }) {
  const [open, setOpen] = useState(false)
  useEffect(() => {
    if (!open) return
    const onKey = e => { if (e.key === 'Escape') setOpen(false) }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [open])
  const src = `/guide/${name}.jpg?v=4`
  const [width, height] = SHOT_SIZES[name] || (phone ? DEFAULT_PHONE : DEFAULT_DESKTOP)
  return (
    <figure className={`dx-shot ${phone ? 'phone' : ''}`}>
      <button type="button" className="dx-shot-btn" onClick={() => setOpen(true)} aria-label={`Enlarge screenshot: ${alt}`}>
        <img src={src} alt={alt} loading="lazy" width={width} height={height} />
        <span className="dx-shot-zoom"><DZoom width={14} height={14} style={{ verticalAlign: '-2px' }} /> Click to zoom</span>
      </button>
      <figcaption>{alt}</figcaption>
      {open && typeof document !== 'undefined' && createPortal(
        <div className="dx dx-lightbox" role="dialog" aria-modal="true" aria-label={alt} onClick={() => setOpen(false)}>
          <button type="button" className="dx-lightbox-close" aria-label="Close" autoFocus onClick={() => setOpen(false)}><DClose /></button>
          <img src={src} alt={alt} />
          <div className="dx-lightbox-cap">{alt}</div>
        </div>,
        document.body,
      )}
    </figure>
  )
}
