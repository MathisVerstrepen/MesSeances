export function formatCinemaCity(city: string): string {
  // Recase only all-uppercase source labels; preserve mixed casing and accents.
  if (city !== city.toLocaleUpperCase('fr-FR')) return city
  return city
    .toLocaleLowerCase('fr-FR')
    .replace(/(^|[\s'’-])\p{L}/gu, (letter) =>
      letter.toLocaleUpperCase('fr-FR'),
    )
}

function normalizeLocationPart(value: string): string {
  return value
    .normalize('NFD')
    .replace(/[\u0300-\u036f]/g, '')
    .toLocaleLowerCase('fr-FR')
    .replace(/[^a-z0-9]+/g, ' ')
    .trim()
}

/** Address of a cinema, and its postal code and city unless the address ends with them. */
export function cinemaLocation(theater: {
  address: string
  postal_code: string
  city: string
}) {
  const address = theater.address.trim()
  const postalCode = theater.postal_code.trim()
  const city = theater.city.trim()
  const normalizedAddress = ` ${normalizeLocationPart(address)} `
  const normalizedLocality = normalizeLocationPart(
    [postalCode, city].filter(Boolean).join(' '),
  )
  const hasFullLocality = Boolean(
    postalCode && city && normalizedAddress.includes(` ${normalizedLocality} `),
  )
  const locality = hasFullLocality
    ? ''
    : [postalCode, city].filter(Boolean).join(' ')

  return { address, locality }
}
