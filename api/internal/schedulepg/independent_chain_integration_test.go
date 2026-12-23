package schedulepg

import (
	"slices"
	"testing"

	"messeances/api/internal/schedule"
)

// TicketingCiné, SCARE, Webedia, Cotecine, Ciné Digital, Notre-Billetterie,
// own-site and ArinaSoft cinemas rank and filter as one public "independants" chain, except a cinema of
// a known brand: the Cotecine fixture is a Confluences cinema. Other providers keep their own chain.
func TestIndependentAndBrandChainsGroupStatisticsIntegration(t *testing.T) {
	pool := newHistoryPool(t)
	s := NewStore(pool)
	historyPublish(t, s, testDataset(), ticketingcineTestDataset(t), scareTestDataset(t), webediaTestDataset(t), cotecineTestDataset(t), cinedigitalTestDataset(t), notrebilletterieTestDataset(t), cinemasitesTestDataset(t), arinasoftTestDataset(t))
	all := historyGet(t, s, schedule.StatisticsQuery{})
	want := map[schedule.Provider][2]int{schedule.ChainIndependent: {7, 15}, schedule.ProviderUGC: {3, 5}, schedule.ChainConfluences: {1, 2}}
	if len(all.Chains) != len(want) {
		t.Fatalf("chains=%+v", all.Chains)
	}
	for _, row := range all.Chains {
		if want[row.Chain] != [2]int{row.TheaterCount, row.ShowtimeCount} {
			t.Fatalf("chains=%+v", all.Chains)
		}
	}
	// The filter offers the same chains as the ranking.
	if options := []schedule.Provider{schedule.ChainConfluences, schedule.ChainIndependent, schedule.ProviderUGC}; !slices.Equal(all.Options.Chains, options) {
		t.Fatalf("options=%v", all.Options.Chains)
	}
	for _, tc := range []struct {
		filter, chain       schedule.Provider
		theaters, showtimes int
	}{
		{schedule.ChainIndependent, schedule.ChainIndependent, 7, 15},
		{schedule.ChainConfluences, schedule.ChainConfluences, 1, 2},
		{schedule.ProviderScare, schedule.ChainIndependent, 1, 3},
		// The ticketing platform still finds its branded cinema.
		{schedule.ProviderCotecine, schedule.ChainConfluences, 1, 2},
	} {
		got := historyGet(t, s, schedule.StatisticsQuery{Chain: string(tc.filter)})
		if got.Totals.Theaters != tc.theaters || got.Totals.Showtimes != tc.showtimes || len(got.Chains) != 1 || got.Chains[0].Chain != tc.chain {
			t.Fatalf("%s filter=%+v chains=%+v", tc.filter, got.Totals, got.Chains)
		}
	}
}
