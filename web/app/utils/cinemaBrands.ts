import type { CinemaBrand } from '../types/api'

// Brands of cinemas read through a ticketing platform (TicketingCiné, SCARE,
// Webedia, Cotecine, Ciné Digital, Notre-Billetterie, ArinaSoft, own sites). Their provider names the
// platform, so the brand is known by cinema, never guessed from its name. Mirrors brandTheaters in
// api/internal/schedule/chain_brands.go: an API test keeps both identical.
export const CINEMA_BRAND_THEATERS = {
  utopia: [
    'scare-2408323',
    'scare-3724360',
    'scare-4063411',
    'scare-4430455',
    'scare-4431352',
    'scare-7033772',
    'scare-7033791',
    'scare-7275205',
  ],
  confluences: [
    'cotecine-1824',
    'cotecine-1834',
    'cotecine-1844',
    'cotecine-3034',
    'cotecine-3939',
    'cotecine-4257',
    'cotecine-4458',
  ],
  cineplanet: ['webedia-P3010', 'webedia-W0660', 'webedia-W1332'],
  cineparadis: [
    'ticketingcine-EMS1060',
    'ticketingcine-EMS1128',
    'ticketingcine-EMS1129',
    'ticketingcine-EMS1130',
    'ticketingcine-EMS1375',
  ],
  dulac: [
    'ticketingcine-EMS0820',
    'ticketingcine-EMS0821',
    'ticketingcine-EMS0822',
    'ticketingcine-EMS0823',
    'ticketingcine-EMS0824',
  ],
  grandclub: [
    'webedia-G0FTD',
    'webedia-P0346',
    'webedia-P0347',
    'webedia-P0353',
    'webedia-P3949',
    'webedia-W4000',
  ],
} as const satisfies Record<CinemaBrand, readonly string[]>

export const CINEMA_BRAND_LABELS = {
  utopia: 'Utopia',
  confluences: 'Cinéma Confluences',
  cineplanet: 'Cineplanet',
  cineparadis: 'Cinéparadis',
  dulac: 'Dulac Cinémas',
  grandclub: 'Le Grand Club',
} as const satisfies Record<CinemaBrand, string>

// SAFETY: the label record exhaustively covers CinemaBrand identifiers.
const brands = Object.keys(CINEMA_BRAND_LABELS) as CinemaBrand[]
export const CINEMA_BRANDS: readonly CinemaBrand[] = brands

const brandsByTheater: ReadonlyMap<string, CinemaBrand> = new Map(
  CINEMA_BRANDS.flatMap((brand) =>
    CINEMA_BRAND_THEATERS[brand].map((id) => [id, brand] as const),
  ),
)

export function cinemaBrand(theaterId: string): CinemaBrand | undefined {
  return brandsByTheater.get(theaterId)
}

export function isCinemaBrand(chain: string): chain is CinemaBrand {
  return Object.hasOwn(CINEMA_BRAND_LABELS, chain)
}
