package schedule

import "testing"

// Cases shared with web/tests/theaterDisplayName.test.ts.
func TestTheaterDisplayName(t *testing.T) {
	for _, tc := range []struct{ name, city, want string }{
		{"Megarama", "Annecy", "Megarama Annecy"},
		{"Megarama", "Boulogne sur Mer", "Megarama Boulogne sur Mer"},
		{"Grand Ecran", "Vichy", "Grand Ecran Vichy"},
		{"Grand Écran", "Vichy", "Grand Écran Vichy"},
		{"Noé Cinémas", "L'Aigle", "Noé Cinémas L'Aigle"},
		{"Noé Cinémas", "L'Aigle", "Noé Cinémas L'Aigle"},
		{"Véo", "Muret", "Véo Muret"},
		{"Veo Cinemas", "Muret", "Veo Cinemas Muret"},
		{"Pathé", "Paris", "Pathé Paris"},
		{"cinéville", "Laval", "cinéville Laval"},
		{" megarama ", " Annecy ", "megarama Annecy"},
		{"Megarama Annecy", "Annecy", "Megarama Annecy"},
		{"Megarama Le Palace Cambrai", "Cambrai", "Megarama Le Palace Cambrai"},
		{"MegaramaX", "Cambrai", "MegaramaX"},
		{"Le Palace", "Cambrai", "Le Palace"},
		{"Utopia", "Saint-Ouen-l'Aumône", "Utopia Saint-Ouen-l'Aumône"},
		{"Cinéparadis", "Nemours", "Cinéparadis Nemours"},
		{"Utopia Borderouge", "Toulouse", "Utopia Borderouge"},
		{"Grand Écran Vichy", "Vichy", "Grand Écran Vichy"},
		{"Megarama", "", "Megarama"},
		{"Megarama", "  ", "Megarama"},
	} {
		if got := TheaterDisplayName(tc.name, tc.city); got != tc.want {
			t.Errorf("TheaterDisplayName(%q, %q) = %q, want %q", tc.name, tc.city, got, tc.want)
		}
	}
}
