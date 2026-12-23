package schedule

type Provider string
type Scope string
type Language string
type Format string

const (
	ProviderUGC        Provider = "ugc"
	ProviderKinepolis  Provider = "kinepolis"
	ProviderPathe      Provider = "pathe"
	ProviderCGR        Provider = "cgr"
	ProviderMegarama   Provider = "megarama"
	ProviderCineville  Provider = "cineville"
	ProviderMK2        Provider = "mk2"
	ProviderCinewest   Provider = "cinewest"
	ProviderGrandEcran Provider = "grandecran"
	ProviderNoeCinemas Provider = "noecinemas"
	ProviderVeo        Provider = "veo"
	ProviderMajestic   Provider = "majestic"
	ProviderCineode    Provider = "cineode"
	ProviderCinemovida Provider = "cinemovida"
	ProviderOcine      Provider = "ocine"
	// ProviderTicketingcine serves independent TicketingCiné cinemas configured
	// as sync sources.
	ProviderTicketingcine Provider = "ticketingcine"
	// ProviderScare serves independent cinemas of the SCARE open programme
	// configured as sync sources.
	ProviderScare Provider = "scare"
	// ProviderWebedia serves independent Webedia Movies Pro (Boxoffice)
	// cinemas configured as sync sources.
	ProviderWebedia Provider = "webedia"
	// ProviderCotecine serves independent Cotecine (Cinegroup) cinemas
	// configured as sync sources.
	ProviderCotecine Provider = "cotecine"
	// ProviderCinedigital serves independent Ciné Digital (Cine Office)
	// cinemas configured as sync sources.
	ProviderCinedigital Provider = "cinedigital"
	// ProviderNotreBilletterie serves the cinemas of theatres and cultural
	// centres sold through Notre-Billetterie, configured as sync sources.
	ProviderNotreBilletterie Provider = "notrebilletterie"
	// ProviderCinemaSites serves cinemas read on their own website, configured
	// as sync sources.
	ProviderCinemaSites Provider = "cinemasites"
	// ProviderArinasoft serves the cinemas whose ticketing site is made by
	// ArinaSoft, configured as sync sources.
	ProviderArinasoft Provider = "arinasoft"
	ProviderCombined  Provider = "combined"

	ScopeAll    Scope = "all_cinemas"
	ScopeSingle Scope = "single_cinema"

	LanguageAll Language = "ALL"
	// LanguageOriginal is a query filter, never a stored screening language.
	LanguageOriginal Language = "ORIGINAL"
	// LanguageVOF is a French-original query filter, never a stored screening language.
	LanguageVOF    Language = "VOF"
	LanguageVOSTFR Language = "VOSTFR"
	LanguageVF     Language = "VF"
	LanguageVO     Language = "VO"
	LanguageVFSME  Language = "VF_SME"
	LanguageVFSTF  Language = "VFSTF"

	FormatAll            Format = "ALL"
	Format2D             Format = "2D"
	Format3D             Format = "3D"
	FormatIMAX           Format = "IMAX"
	FormatDolby          Format = "DOLBY"
	FormatScreenX        Format = "SCREENX"
	FormatLaserUltra     Format = "LASER_ULTRA"
	Format4DX            Format = "4DX"
	FormatICE            Format = "ICE"
	FormatInfinityVision Format = "INFINITY_VISION"
)
