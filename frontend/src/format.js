// Small display helpers shared by the scoreboard, the match list and the profile.

// Visual identity of each side; the backend only sends "CT" / "T"
export const sides = {
  CT: {
    fallbackName: 'Counter-Terrorists',
    label: 'CT',
    text: 'text-sky-400',
    badge: 'bg-sky-400/10 text-sky-300 ring-sky-400/30',
    bar: 'bg-sky-400'
  },
  T: {
    fallbackName: 'Terrorists',
    label: 'T',
    text: 'text-amber-400',
    badge: 'bg-amber-400/10 text-amber-300 ring-amber-400/30',
    bar: 'bg-amber-400'
  }
}

// Matchmaking demos have no team names
export const teamName = (match, side) => match?.[side.toLowerCase()]?.name || sides[side].fallbackName

// Green above average, red below, white around 1.00
export const ratingClass = (value) => {
  if (value >= 1.1) return 'text-emerald-400'
  if (value < 0.9) return 'text-rose-400'
  return 'text-white'
}

export const diffClass = (value) => {
  if (value > 0) return 'text-emerald-400'
  if (value < 0) return 'text-rose-400'
  return 'text-zinc-400'
}

export const signed = (value) => (value > 0 ? `+${value}` : `${value}`)

// The DB only knows when a demo was uploaded, not when it was played
export const formatAdded = (iso) =>
  new Date(iso).toLocaleDateString('en-US', { month: 'short', day: 'numeric', year: 'numeric' })

export const formatAddedFull = (iso) =>
  new Date(iso).toLocaleString('en-US', { dateStyle: 'medium', timeStyle: 'short' })

// Result of a match for the team on `side` (its side at the end of the match,
// which is the side the final scores are reported for)
export const matchResult = (match, side) => {
  const own = match?.[side?.toLowerCase()]?.score
  const other = match?.[side === 'CT' ? 't' : 'ct']?.score
  if (own == null || other == null) return null
  if (own > other) return { label: 'W', own, other, class: 'bg-emerald-400/15 text-emerald-300' }
  if (own < other) return { label: 'L', own, other, class: 'bg-rose-400/15 text-rose-300' }
  return { label: 'T', own, other, class: 'bg-zinc-700/60 text-zinc-300' }
}
