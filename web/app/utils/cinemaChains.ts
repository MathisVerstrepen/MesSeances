import type { CinemaChain, IndependentProvider, Provider } from '../types/api'
import { cinemaBrand, isCinemaBrand } from './cinemaBrands.ts'

// TicketingCiné, SCARE, Webedia, Cotecine, Ciné Digital, Notre-Billetterie, ArinaSoft and cinema sites serve independent
// cinemas, not chains: public filters, map legend and statistics group them as one chain, except
// cinemas of a known brand (see cinemaBrands.ts).
export const INDEPENDENT_CHAIN = 'independants'
export const INDEPENDENT_CHAIN_LABEL = 'Cinémas indépendants'

const independentProviders: ReadonlySet<string> = new Set([
  'ticketingcine',
  'scare',
  'webedia',
  'cotecine',
  'cinedigital',
  'notrebilletterie',
  'cinemasites',
  'arinasoft',
] satisfies IndependentProvider[])

export function isIndependentProvider(
  provider: Provider,
): provider is IndependentProvider {
  return independentProviders.has(provider)
}

/** Chain of a provider, or of one of its cinemas when its ID is given. */
export function publicChain(
  provider: Provider,
  theaterId?: string,
): CinemaChain {
  if (!isIndependentProvider(provider)) return provider
  return (theaterId && cinemaBrand(theaterId)) || INDEPENDENT_CHAIN
}

/** Provider whose logo represents the chain; a brand has its own logo. */
export function chainDisplayProvider(chain: CinemaChain): Provider {
  return chain === INDEPENDENT_CHAIN || isCinemaBrand(chain)
    ? 'ticketingcine'
    : chain
}
