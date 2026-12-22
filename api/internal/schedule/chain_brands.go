package schedule

import "slices"

// Public chains of cinemas read through a generic ticketing platform.
const (
	ChainUtopia      Provider = "utopia"
	ChainConfluences Provider = "confluences"
	ChainCineplanet  Provider = "cineplanet"
	ChainCineparadis Provider = "cineparadis"
	ChainDulac       Provider = "dulac"
	ChainGrandClub   Provider = "grandclub"
)

// BrandChain is a brand and the IDs of its cinemas.
type BrandChain struct {
	Chain      Provider
	TheaterIDs []string
}

// brandTheaters names the brand of cinemas whose provider is only a ticketing
// platform. Brands are known by cinema, never guessed from a name. Mirrored by
// web/app/utils/cinemaBrands.ts; a test keeps both identical.
var brandTheaters = []BrandChain{
	{ChainUtopia, []string{
		"scare-2408323", // Saint-Ouen-l'Aumône
		"scare-3724360", // Pont-Sainte-Marie
		"scare-4063411", // Bordeaux
		"scare-4430455", // Toulouse Borderouge
		"scare-4431352", // Tournefeuille
		"scare-7033772", // Avignon
		"scare-7033791", // Avignon
		"scare-7275205", // Montpellier
	}},
	{ChainConfluences, []string{
		"cotecine-1824", // Varennes-sur-Seine
		"cotecine-1834", // Champagne-sur-Seine
		"cotecine-1844", // Sens
		"cotecine-3034", // Bar-le-Duc
		"cotecine-3939", // Apt
		"cotecine-4257", // Sablé-sur-Sarthe
		"cotecine-4458", // Mennecy
	}},
	{ChainCineplanet, []string{
		"webedia-P3010", // Alès
		"webedia-W0660", // Antibes
		"webedia-W1332", // Salon-de-Provence
	}},
	{ChainCineparadis, []string{
		"ticketingcine-EMS1060", // Chartres
		"ticketingcine-EMS1128", // Fontainebleau, Ermitage
		"ticketingcine-EMS1129", // Fontainebleau
		"ticketingcine-EMS1130", // Nemours
		"ticketingcine-EMS1375", // Rambouillet
	}},
	{ChainDulac, []string{
		"ticketingcine-EMS0820", // L'Arlequin
		"ticketingcine-EMS0821", // Majestic Bastille
		"ticketingcine-EMS0822", // Escurial
		"ticketingcine-EMS0823", // Majestic Passy
		"ticketingcine-EMS0824", // Reflet Médicis
	}},
	{ChainGrandClub, []string{
		"webedia-G0FTD", // Aire-sur-l'Adour
		"webedia-P0346", // Capbreton
		"webedia-P0347", // Hossegor
		"webedia-P0353", // Soustons
		"webedia-P3949", // Dax
		"webedia-W4000", // Mont-de-Marsan
	}},
}

var brandByTheater = func() map[string]Provider {
	result := map[string]Provider{}
	for _, brand := range brandTheaters {
		for _, id := range brand.TheaterIDs {
			result[id] = brand.Chain
		}
	}
	return result
}()

// BrandChains returns the brands with the IDs of their cinemas.
func BrandChains() []BrandChain {
	result := make([]BrandChain, len(brandTheaters))
	for i, brand := range brandTheaters {
		result[i] = BrandChain{Chain: brand.Chain, TheaterIDs: slices.Clone(brand.TheaterIDs)}
	}
	return result
}

func isBrandChain(value Provider) bool {
	return slices.ContainsFunc(brandTheaters, func(brand BrandChain) bool { return brand.Chain == value })
}
