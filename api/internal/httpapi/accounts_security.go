package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"messeances/api/internal/accountavatar"
	"messeances/api/internal/accounts"
	"messeances/api/internal/schedule"
)

const accountCookieName = "__Host-messeances_session"
const accountDevCookieName = "messeances_session_dev"
const accountRegistrationCookieName = "__Host-messeances_registration"
const accountDevRegistrationCookieName = "messeances_registration_dev"

type accountHTTP struct {
	service                                              *accounts.Service
	schedule                                             *schedule.Service
	origin, cookieName                                   string
	secure                                               bool
	login, send, step                                    *tokenBucketLimiter
	theaters, pushTests, unsubscribes                    *tokenBucketLimiter
	activityReads                                        *tokenBucketLimiter
	watchlistWrites, watchlistSearches, watchlistImports *tokenBucketLimiter
}

func newAccountHTTP(options AccountOptions) (*accountHTTP, error) {
	u, err := url.Parse(options.Origin)
	if err != nil || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return nil, accounts.ErrUnavailable
	}
	secure := u.Scheme == "https"
	if !secure && (u.Scheme != "http" || (u.Hostname() != "localhost" && !net.ParseIP(u.Hostname()).IsLoopback())) {
		return nil, accounts.ErrUnavailable
	}
	name := accountCookieName
	if !secure {
		name = accountDevCookieName
	}
	return &accountHTTP{service: options.Service, schedule: options.schedule, origin: options.Origin, cookieName: name, secure: secure,
		activityReads:     newTokenBucketLimiter(expensiveReadBurst, expensiveReadRefillRate, expensiveReadIdleHorizon, maxRateLimitClients, time.Now),
		watchlistWrites:   newTokenBucketLimiter(120, 120.0/60, time.Minute, maxRateLimitClients, time.Now),
		watchlistSearches: newTokenBucketLimiter(60, 60.0/60, time.Minute, maxRateLimitClients, time.Now),
		watchlistImports:  newTokenBucketLimiter(10, 10.0/900, 15*time.Minute, maxRateLimitClients, time.Now),
		login:             newTokenBucketLimiter(20, 20.0/900, 15*time.Minute, maxRateLimitClients, time.Now),
		send:              newTokenBucketLimiter(10, 10.0/3600, time.Hour, maxRateLimitClients, time.Now),
		step:              newTokenBucketLimiter(10, 10.0/900, 15*time.Minute, maxRateLimitClients, time.Now),
		theaters:          newTokenBucketLimiter(120, 120.0/60, time.Minute, maxRateLimitClients, time.Now),
		pushTests:         newTokenBucketLimiter(5, 5.0/900, 15*time.Minute, maxRateLimitClients, time.Now),
		unsubscribes:      newTokenBucketLimiter(30, 30.0/900, 15*time.Minute, maxRateLimitClients, time.Now)}, nil
}

func accountError(w http.ResponseWriter, err error) {
	status, code, message := http.StatusServiceUnavailable, "accounts_unavailable", "Les comptes sont indisponibles."
	var rate *accounts.RateLimitError
	switch {
	case errors.Is(err, accountavatar.ErrTooLarge):
		status, code, message = 413, "avatar_too_large", "La photo dépasse la taille autorisée."
	case errors.Is(err, accountavatar.ErrUnsupported):
		status, code, message = 415, "avatar_unsupported", "Format de photo non pris en charge."
	case errors.Is(err, accountavatar.ErrInvalid):
		status, code, message = 422, "avatar_invalid", "Photo invalide."
	case errors.Is(err, accountavatar.ErrBusy):
		status, code, message = 503, "avatar_busy", "Réessayez dans un instant."
		w.Header().Set("Retry-After", "1")
	case errors.Is(err, accounts.ErrAvatarChanged):
		status, code, message = 409, "avatar_changed", "La photo a changé. Vérifiez son état."
	case errors.Is(err, accounts.ErrTheaterSelectionChanged):
		status, code, message = 409, "theater_selection_changed", "Vos cinémas ont changé sur un autre appareil. Vérifiez la sélection avant de recommencer."
	case errors.Is(err, accounts.ErrTheaterFollowsChanged):
		status, code, message = 409, "theater_follows_changed", "Vos cinémas suivis ont changé. Vérifiez leur état avant de recommencer."
	case errors.Is(err, accounts.ErrTheaterFollowLimit):
		status, code, message = 409, "theater_follow_limit_reached", "Vous suivez déjà le nombre maximal de cinémas. Arrêtez de suivre un cinéma avant de réessayer."
	case errors.Is(err, accounts.ErrNotificationRuleNotFound):
		status, code, message = 404, "notification_rule_not_found", "Cette alerte n’existe plus. Rechargez la liste."
	case errors.Is(err, accounts.ErrNotificationRuleExists):
		status, code, message = 409, "notification_rule_exists", "Une alerte existe déjà pour ce réalisateur."
	case errors.Is(err, accounts.ErrNotificationRuleLimit):
		status, code, message = 409, "notification_rule_limit_reached", "Vous avez atteint le nombre maximal d’alertes. Supprimez une alerte avant d’en créer une autre."
	case errors.Is(err, accounts.ErrPlanningItemNotFound):
		status, code, message = 404, "planning_item_not_found", "Cette séance n’est plus dans votre planning. Rechargez le planning."
	case errors.Is(err, accounts.ErrPlanningItemLimit):
		status, code, message = 409, "planning_item_limit_reached", "Votre planning contient déjà le nombre maximal de séances à venir. Retirez une séance à venir avant d’en ajouter une autre."
	case errors.Is(err, accounts.ErrPlanningShowtimeNotFound):
		status, code, message = 404, "planning_showtime_not_found", "Cette séance n’est plus programmée."
	case errors.Is(err, accounts.ErrPlanningBlockNotFound):
		status, code, message = 404, "planning_block_not_found", "Ce créneau n’existe plus. Rechargez le planning."
	case errors.Is(err, accounts.ErrPlanningBlockLimit):
		status, code, message = 409, "planning_block_limit_reached", "Vous avez atteint le nombre maximal de créneaux indisponibles. Supprimez un créneau avant d’en ajouter un autre."
	case errors.Is(err, accounts.ErrPushUnavailable):
		status, code, message = 503, "push_unavailable", "Les notifications push sont indisponibles."
	case errors.Is(err, accounts.ErrPushNoDevice):
		status, code, message = 409, "push_no_device", "Activez d’abord les notifications sur un appareil."
	case errors.Is(err, accounts.ErrMailNotReady):
		status, code, message = 409, "email_not_verified", "Vérifiez votre adresse e-mail avant de recevoir des e-mails."
	case errors.Is(err, accounts.ErrPushDeviceLimit):
		status, code, message = 409, "push_device_limit_reached", "Vous avez atteint le nombre maximal d’appareils. Retirez un appareil avant d’en ajouter un autre."
	case errors.Is(err, accounts.ErrPushDeviceNotFound):
		status, code, message = 404, "push_device_not_found", "Cet appareil n’est plus enregistré."
	case errors.Is(err, accounts.ErrPushDeviceExpired):
		status, code, message = 410, "push_device_expired", "Cet appareil n’accepte plus les notifications. Réactivez-les depuis cet appareil."
	case errors.Is(err, accounts.ErrPushDelivery):
		status, code, message = 502, "push_delivery_failed", "Le service de notifications du navigateur n’a pas accepté le message. Réessayez plus tard."
	case errors.Is(err, accounts.ErrAvatarNotFound):
		status, code, message = 404, "avatar_not_found", "Photo indisponible."
	case errors.As(err, &rate):
		status, code, message = 429, "rate_limited", "Trop de requêtes. Réessayez plus tard."
		w.Header().Set("Retry-After", strconv.Itoa(rate.RetryAfter))
	case errors.Is(err, accounts.ErrInvalidInput):
		status, code, message = 400, "invalid_input", "Requête invalide."
	case errors.Is(err, accounts.ErrCommonPassword):
		status, code, message = 400, "common_password", "Ce mot de passe est trop courant. Choisissez un mot de passe plus difficile à deviner."
	case errors.Is(err, accounts.ErrInvalidLink):
		status, code, message = 400, "invalid_link", "Ce lien est invalide ou expiré."
	case errors.Is(err, accounts.ErrVerificationBrowser):
		status, code, message = 403, "verification_browser_required", "Rouvrez ce lien dans le navigateur où vous avez commencé votre inscription."
	case errors.Is(err, accounts.ErrUnauthorized):
		status, code, message = 401, "authentication_required", "Connectez-vous pour continuer."
	case errors.Is(err, accounts.ErrCredentials):
		status, code, message = 401, "invalid_credentials", "Email ou mot de passe incorrect."
	case errors.Is(err, accounts.ErrPending):
		status, code, message = 403, "onboarding_required", "Terminez votre inscription."
	case errors.Is(err, accounts.ErrRecentAuth):
		status, code, message = 403, "recent_auth_required", "Confirmez votre identité."
	case errors.Is(err, accounts.ErrUsernameUnavailable):
		status, code, message = 409, "username_unavailable", "Ce nom d’utilisateur est indisponible."
	case errors.Is(err, accounts.ErrEmailUnavailable):
		status, code, message = 409, "email_unavailable", "Cette adresse email est indisponible."
	case errors.Is(err, accounts.ErrIdentityUnavailable):
		status, code, message = 409, "identity_unavailable", "Cette connexion Google est indisponible."
	case errors.Is(err, accounts.ErrLastMethod):
		status, code, message = 409, "last_login_method", "Ajoutez un mot de passe avant de retirer Google."
	}
	writeError(w, status, code, message)
}

func (h *accountHTTP) mutation(next http.HandlerFunc, limiter *tokenBucketLimiter) http.HandlerFunc {
	return h.mutationBoundary(func(w http.ResponseWriter, r *http.Request) {
		media, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if len(r.Header.Values("Content-Type")) != 1 || err != nil || media != "application/json" || len(params) > 1 || (len(params) == 1 && strings.ToLower(params["charset"]) != "utf-8") {
			accountInvalidInput(w, r)
			return
		}
		next(w, r)
	}, limiter)
}

func (h *accountHTTP) mutationBoundary(next http.HandlerFunc, limiter *tokenBucketLimiter) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if len(r.Header.Values("Origin")) != 1 || r.Header.Get("Origin") != h.origin || len(r.Header.Values("X-Messeances-CSRF")) != 1 || r.Header.Get("X-Messeances-CSRF") != "1" {
			writeError(w, 403, "invalid_origin", "Requête interdite.")
			return
		}
		fetch := r.Header.Get("Sec-Fetch-Site")
		if len(r.Header.Values("Sec-Fetch-Site")) > 1 || (fetch != "" && fetch != "same-origin" && fetch != "none") {
			writeError(w, 403, "invalid_origin", "Requête interdite.")
			return
		}
		if r.URL.RawQuery != "" || r.URL.ForceQuery {
			accountInvalidInput(w, r)
			return
		}
		if allowed, retry := limiter.allow(requestIdentityFromContext(r.Context()).publicKey); !allowed {
			accountError(w, &accounts.RateLimitError{RetryAfter: retry})
			return
		}
		next(w, r)
	}
}

// The account contract is flat, string-only JSON. Validate exact names, duplicate
// keys (including escaped aliases), null, invalid UTF-8 and trailing values before
// decoding. encoding/json alone accepts duplicates and case-insensitive names.
func accountJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	return accountJSONLimit(w, r, dst, 8192)
}

func accountJSONLimit(w http.ResponseWriter, r *http.Request, dst any, limit int64) bool {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err != nil || !utf8.Valid(body) {
		accountInvalidInput(w, r)
		return false
	}
	fields := map[string]bool{}
	t := reflect.TypeOf(dst).Elem()
	for i := 0; i < t.NumField(); i++ {
		fields[t.Field(i).Tag.Get("json")] = true
	}
	d := json.NewDecoder(bytes.NewReader(body))
	opening, err := d.Token()
	if err != nil || opening != json.Delim('{') {
		accountInvalidInput(w, r)
		return false
	}
	seen := map[string]bool{}
	for d.More() {
		key, e := d.Token()
		name, ok := key.(string)
		if e != nil || !ok || seen[name] || !fields[name] {
			accountInvalidInput(w, r)
			return false
		}
		seen[name] = true
		var value json.RawMessage
		if err = d.Decode(&value); err != nil || len(value) == 0 || value[0] != '"' || !accountJSONString(value) {
			accountInvalidInput(w, r)
			return false
		}
	}
	closing, err := d.Token()
	var extra any
	if err != nil || closing != json.Delim('}') || !errors.Is(d.Decode(&extra), io.EOF) || json.Unmarshal(body, dst) != nil {
		accountInvalidInput(w, r)
		return false
	}
	return true
}

// encoding/json replaces unpaired UTF-16 surrogates with U+FFFD. Reject them
// rather than silently changing a password; properly paired escapes stay valid.
func accountJSONString(raw []byte) bool {
	for i := 1; i < len(raw)-1; i++ {
		if raw[i] != '\\' {
			continue
		}
		i++
		if raw[i] != 'u' {
			continue
		}
		code, err := strconv.ParseUint(string(raw[i+1:i+5]), 16, 16)
		if err != nil {
			return false
		}
		i += 4
		if code >= 0xDC00 && code <= 0xDFFF {
			return false
		}
		if code < 0xD800 || code > 0xDBFF {
			continue
		}
		if i+6 >= len(raw) || raw[i+1] != '\\' || raw[i+2] != 'u' {
			return false
		}
		low, err := strconv.ParseUint(string(raw[i+3:i+7]), 16, 16)
		if err != nil || low < 0xDC00 || low > 0xDFFF {
			return false
		}
		i += 6
	}
	return true
}

func (h *accountHTTP) cookie(r *http.Request) (string, error) {
	return accountNamedCookie(r, h.cookieName)
}

func (h *accountHTTP) registrationCookieName() string {
	if h.secure {
		return accountRegistrationCookieName
	}
	return accountDevRegistrationCookieName
}

func (h *accountHTTP) registrationCookie(r *http.Request) string {
	raw, err := accountNamedCookie(r, h.registrationCookieName())
	if err != nil {
		return ""
	}
	return raw
}

func accountNamedCookie(r *http.Request, name string) (string, error) {
	var result string
	count := 0
	for _, cookie := range r.Cookies() {
		if cookie.Name == name {
			count++
			result = cookie.Value
		}
	}
	if count > 1 {
		return "", accounts.ErrUnauthorized
	}
	if result != "" {
		if _, err := accounts.TokenDigest(result); err != nil {
			return "", accounts.ErrUnauthorized
		}
	}
	return result, nil
}

func (h *accountHTTP) setCookie(w http.ResponseWriter, c accounts.Cookie) {
	h.setNamedCookie(w, h.cookieName, c)
}

func (h *accountHTTP) setNamedCookie(w http.ResponseWriter, name string, c accounts.Cookie) {
	maxAge := int(time.Until(c.ExpiresAt).Seconds())
	if maxAge < 1 {
		maxAge = 1
	}
	http.SetCookie(w, &http.Cookie{Name: name, Value: c.Token, Path: "/", Expires: c.ExpiresAt, MaxAge: maxAge, HttpOnly: true, Secure: h.secure, SameSite: http.SameSiteLaxMode})
}

func (h *accountHTTP) clearCookie(w http.ResponseWriter) {
	h.clearNamedCookie(w, h.cookieName)
}

func (h *accountHTTP) clearNamedCookie(w http.ResponseWriter, name string) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: "", Path: "/", Expires: time.Unix(1, 0), MaxAge: -1, HttpOnly: true, Secure: h.secure, SameSite: http.SameSiteLaxMode})
}
