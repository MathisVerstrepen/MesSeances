import type { AccountSession } from '../types/account'
import type { LocationQueryValue } from 'vue-router'

export function accountDestination(session: AccountSession): string {
  if (!session.enabled || session.state === 'anonymous') return '/connexion'
  if (session.state === 'pending_email') return '/verification'
  if (session.state === 'pending_username') return '/finaliser'
  return '/compte'
}

export function accountGoogleCallbackMessage(
  error: LocationQueryValue | LocationQueryValue[] | undefined,
): string {
  if (error === 'google_email_in_use')
    return 'Un compte utilise déjà cette adresse email. Connectez-vous avec votre moyen habituel, puis associez Google depuis votre compte.'
  if (error === 'google_failed')
    return 'La confirmation Google n’a pas abouti ou a expiré. Recommencez depuis votre compte ou utilisez votre moyen de connexion habituel.'
  return ''
}

export function normalizeAccountEmail(value: string): string {
  return value.trim().replace(/[A-Z]/g, (letter) => letter.toLowerCase())
}

export function accountWriteUncertain(cause: unknown): boolean {
  return (
    cause instanceof AccountApiError &&
    (cause.status === 0 || cause.status >= 500)
  )
}

export function normalizeAccountUsername(value: string): string {
  return value.replace(/[A-Z]/g, (letter) => letter.toLowerCase())
}

export function validAccountUsername(value: string): boolean {
  return /^[a-z][a-z0-9_]{2,29}$/.test(normalizeAccountUsername(value))
}

export function passwordCriteria(value: string) {
  const length = [...value].length
  return {
    minimum: length >= 10,
    maximum: length <= 128 && new TextEncoder().encode(value).length <= 512,
  }
}

export class AccountApiError extends Error {
  readonly status: number
  readonly code: string
  readonly retryAfter: number

  constructor(status = 0, code = '', retryAfter = 0) {
    super('Account request failed')
    this.status = status
    this.code = code
    this.retryAfter = retryAfter
  }
}

export function accountErrorMessage(cause: unknown): string {
  if (!(cause instanceof AccountApiError))
    return 'Action interrompue. Réessayez après avoir vérifié votre connexion.'
  if (cause.status === 429)
    return 'Trop de tentatives. Patientez un instant avant de réessayer.'
  if (cause.code === 'theater_follows_changed')
    return 'Vos cinémas suivis ont changé. Vérifiez leur état avant de recommencer.'
  if (cause.code === 'theater_follow_limit_reached')
    return 'Vous suivez déjà le nombre maximal de cinémas. Arrêtez de suivre un cinéma avant de réessayer.'
  if (cause.code === 'notification_rule_not_found')
    return 'Cette alerte n’existe plus. Vérifiez la liste actualisée avant de recommencer.'
  if (cause.code === 'notification_rule_limit_reached')
    return 'Vous avez atteint le nombre maximal d’alertes. Supprimez une alerte avant d’en créer une autre.'
  if (cause.code === 'planning_item_not_found')
    return 'Cette séance n’est plus dans votre planning. Vérifiez le planning actualisé.'
  if (cause.code === 'planning_item_limit_reached')
    return 'Votre planning contient déjà le nombre maximal de séances à venir. Retirez une séance à venir avant d’en ajouter une autre.'
  if (cause.code === 'planning_showtime_not_found')
    return 'Cette séance n’est plus programmée par le cinéma.'
  if (cause.code === 'planning_block_not_found')
    return 'Ce créneau n’existe plus. Vérifiez le planning actualisé.'
  if (cause.code === 'planning_block_limit_reached')
    return 'Vous avez atteint le nombre maximal de créneaux indisponibles. Supprimez un créneau avant d’en ajouter un autre.'
  if (cause.code === 'push_no_device')
    return 'Activez d’abord les notifications sur un appareil.'
  if (cause.code === 'email_not_verified')
    return 'Vérifiez votre adresse e-mail avant de recevoir des e-mails.'
  if (cause.code === 'push_unavailable')
    return 'Les notifications push ne sont pas disponibles pour le moment.'
  if (cause.code === 'push_device_limit_reached')
    return 'Vous avez atteint le nombre maximal d’appareils. Retirez un appareil avant d’en ajouter un autre.'
  if (cause.code === 'push_device_not_found')
    return 'Cet appareil n’est plus enregistré. Vérifiez la liste actualisée.'
  if (cause.code === 'push_device_expired')
    return 'Cet appareil n’accepte plus les notifications. Réactivez-les depuis cet appareil.'
  if (cause.code === 'push_delivery_failed')
    return 'Le service de notifications du navigateur n’a pas accepté le message de test. Réessayez plus tard.'
  if (cause.code === 'theater_selection_changed')
    return 'Vos cinémas ont changé sur un autre appareil. Vérifiez la sélection avant de recommencer.'
  if (cause.code === 'watchlist_changed')
    return 'Votre watchlist a changé sur un autre appareil. Vérifiez son contenu avant de recommencer.'
  if (cause.code === 'watched_changed')
    return 'Vos films vus ou leurs préférences ont changé. Vérifiez leur état actualisé, puis enregistrez à nouveau votre choix.'
  if (cause.code === 'watched_limit_reached')
    return 'Vous avez déjà 1 000 films vus. Retirez un film avant d’en ajouter un autre.'
  if (cause.code === 'watched_unavailable')
    return 'Les films vus sont indisponibles. Vérifiez votre connexion, puis réessayez.'
  if (cause.code === 'watchlist_tag_name_taken')
    return 'Ce nom de tag existe déjà. Choisissez un autre nom.'
  if (cause.code === 'watchlist_tag_limit_reached')
    return 'Vous avez déjà 50 tags. Supprimez un tag avant d’en créer un autre.'
  if (cause.code === 'watchlist_tag_not_found')
    return 'Ce tag n’est plus disponible. Choisissez un tag dans la liste actualisée.'
  if (cause.code === 'watchlist_movie_not_saved')
    return 'Ce film n’est plus dans votre watchlist. Ajoutez-le avant de lui associer un tag.'
  if (cause.code === 'watchlist_limit_reached')
    return 'Votre watchlist contient déjà 1 000 films. Retirez un film avant d’en ajouter un autre.'
  if (cause.code === 'watchlist_external_unavailable')
    return 'La recherche externe est indisponible. Réessayez plus tard ou choisissez un film du catalogue.'
  if (cause.code === 'watchlist_unavailable')
    return 'La watchlist est indisponible. Vérifiez votre connexion, puis réessayez.'
  if (cause.code === 'movie_not_found')
    return 'Ce film n’est plus disponible. Relancez la recherche avant de recommencer.'
  if (cause.code === 'movie_not_importable')
    return 'Ce film ne peut pas être ajouté au catalogue. Choisissez un autre film.'
  if (cause.code === 'avatar_changed')
    return 'La photo a changé pendant cette action. Vérifiez son état avant de recommencer.'
  if (cause.code === 'avatar_too_large')
    return 'La photo est trop volumineuse. Choisissez un fichier de 5 Mio maximum.'
  if (cause.code === 'avatar_unsupported')
    return 'Ce format est refusé. Choisissez une photo JPEG, PNG ou WebP non animée.'
  if (cause.code === 'avatar_invalid')
    return 'Cette photo ne peut pas être traitée. Choisissez une autre image, de 8192 pixels par côté et 16 mégapixels maximum.'
  if (cause.code === 'avatar_busy')
    return 'Le traitement des photos est occupé. Patientez un instant avant de recommencer.'
  if (cause.code === 'avatar_not_found')
    return 'La photo n’est plus disponible. Rechargez son aperçu ou choisissez une autre photo.'
  if (cause.code === 'accounts_disabled')
    return 'Les comptes ne sont pas encore disponibles. Vous pouvez continuer à explorer les séances.'
  if (cause.status === 503)
    return 'Le service de comptes est indisponible. Réessayez dans quelques instants.'
  if (cause.code === 'verification_browser_required')
    return 'Rouvrez ce lien dans le navigateur où vous avez commencé votre inscription. Si vous n’y avez plus accès, recommencez votre inscription.'
  if (cause.status === 401)
    return 'Connexion refusée ou session expirée. Vérifiez votre email et votre mot de passe, puis reconnectez-vous.'
  if (cause.code === 'email_unavailable')
    return 'Cet email est indisponible. Votre adresse actuelle reste inchangée. Choisissez une autre adresse.'
  if (cause.code === 'invalid_link')
    return 'Ce lien est invalide ou expiré. Demandez un nouveau lien puis ouvrez le dernier email reçu.'
  if (cause.code === 'recent_auth_required')
    return 'La confirmation d’identité a expiré. Recommencez la vérification depuis votre compte.'
  if (cause.code === 'identity_unavailable')
    return 'Ce compte Google ne peut pas être associé. Utilisez un autre compte Google ou conservez votre connexion actuelle.'
  if (cause.code === 'last_login_method')
    return 'Google est votre seul moyen de connexion. Ajoutez un mot de passe avant de le dissocier.'
  if (cause.status === 409)
    return 'Ce nom d’utilisateur est indisponible. Choisissez-en un autre.'
  if (cause.status === 400 && cause.code === 'common_password')
    return 'Ce mot de passe est trop courant. Choisissez un mot de passe plus difficile à deviner.'
  if (cause.status === 400)
    return 'Les informations ou le lien ne sont pas valides. Vérifiez les champs ou demandez un nouveau lien.'
  if (cause.status === 403)
    return 'Cette action nécessite une nouvelle connexion ou une vérification. Reconnectez-vous pour continuer.'
  return 'Le service ne répond pas. Vérifiez votre connexion, puis réessayez.'
}
