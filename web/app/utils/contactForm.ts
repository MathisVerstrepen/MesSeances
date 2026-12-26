export const contactEmail = 'contact@messeances.fr'

// Mirrors api/internal/contact/contact.go.
export const CONTACT_MESSAGE_MIN = 10
export const CONTACT_MESSAGE_MAX = 5000

export function contactFailureMessage(status?: number, code?: string): string {
  if (code === 'invalid_email')
    return 'Vérifiez votre adresse e-mail : elle semble incorrecte.'
  if (code === 'invalid_message')
    return 'Le message doit contenir entre 10 et 5 000 caractères.'
  if (status === 429)
    return `Trop de messages envoyés. Réessayez plus tard ou écrivez à ${contactEmail}.`
  return `Le message n’a pas pu être envoyé. Réessayez ou écrivez à ${contactEmail}.`
}
