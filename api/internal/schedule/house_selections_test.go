package schedule

import (
	"slices"
	"testing"
)

func TestHouseSelectionReadsTheNamesOfEachChain(t *testing.T) {
	for _, test := range []struct {
		provider Provider
		name     string
		want     []SessionLabel
	}{
		{ProviderUGC, "Sélection UGC Culte", []SessionLabel{SelectionUGCCulte}},
		{ProviderUGC, " UGC\n Découvre ", []SessionLabel{SelectionUGCDecouvre}},
		{ProviderUGC, "UGC Aime", nil},
		{ProviderUGC, "UGC Spectateurs", nil},
		{ProviderKinepolis, "Ciné d’Ailleurs", []SessionLabel{SelectionCineDailleurs}},
		{ProviderKinepolis, "Matinée Magique Prestige", []SessionLabel{SelectionMatineeMagique}},
		{ProviderPathe, "L'Autre Regard", []SessionLabel{SelectionAutreRegard}},
		{ProviderPathe, "Coup de Cœur", nil},
		{ProviderMK2, "MK2 RÉVÉLATION", []SessionLabel{SelectionMK2Revelation}},
		{ProviderMK2, "ON A VU, ON A AIMÉ", nil},
		{ProviderCineville, "Cult'Anim", []SessionLabel{SelectionCultAnim}},
		{ProviderCineville, "laser", nil},
		// A name belongs to the chain that uses it.
		{ProviderUGC, "Kultissime", nil},
		{ProviderCGR, "Cultissime", nil},
		{ProviderUGC, "", nil},
	} {
		if got := HouseSelection(test.provider, test.name); !slices.Equal(got, test.want) {
			t.Errorf("%s %q: %v", test.provider, test.name, got)
		}
	}
}

func TestEveryHouseSelectionIsKnownAndFollowsTheSpecialLabels(t *testing.T) {
	named := []SessionLabel{SelectionTelerama, SelectionMiniSeance, SelectionCineHits, SelectionHanabi, SelectionCineCulte}
	for _, names := range houseSelectionNames {
		for name, selection := range names {
			if name != compactName(name) || !slices.Contains(houseSelections, selection) {
				t.Errorf("%q gives %q", name, selection)
			}
			named = append(named, selection)
		}
	}
	for _, selection := range slices.Concat(classicSelections, youngAudienceSelections) {
		if !slices.Contains(houseSelections, selection) {
			t.Errorf("%q belongs to a filter but is no selection", selection)
		}
	}
	for _, selection := range houseSelections {
		if !slices.Contains(named, selection) {
			t.Errorf("no chain names %q", selection)
		}
	}
	if got := NewSessionLabels(SelectionTelerama, SelectionUGCCulte, LabelCineClub); !slices.Equal(got, []SessionLabel{LabelCineClub, SelectionUGCCulte, SelectionTelerama}) || !validSessionLabels(got) {
		t.Errorf("labels=%v", got)
	}
}

func TestPatheSelectionReadsTheShowTitle(t *testing.T) {
	for _, test := range []struct {
		flag, title string
		want        []SessionLabel
	}{
		{"", "Ma mini-séance : Peppa fête Noël", []SessionLabel{SelectionMiniSeance}},
		{"", "Ma mini-séance Le merveilleux hiver de Tom le chat", []SessionLabel{SelectionMiniSeance}},
		{"", "La Séance Ciné Hits : SKYFALL", []SessionLabel{SelectionCineHits}},
		{"Famille", "PINGU", []SessionLabel{SelectionYoungAudience}},
		{"L'Autre Regard", "Vingt Dieux", []SessionLabel{SelectionAutreRegard}},
		{"Coup de Cœur", "La séance de trop", nil},
	} {
		if got := PatheSelection(test.flag, test.title); !slices.Equal(got, test.want) {
			t.Errorf("%q: %v", test.title, got)
		}
	}
}

func TestSelectionsFromTextReadsFreeWording(t *testing.T) {
	for text, want := range map[string][]SessionLabel{
		"FESTIVAL TÉLÉRAMA":          {SelectionTelerama},
		"AVANTPREMIERE TELERAMA":     {SelectionTelerama},
		"LES SAISONS HANABI":         {SelectionHanabi},
		"Classique":                  nil,
		"CINÉ-CULTE 6,90€":           {SelectionCineCulte},
		"Ciné-goûter de Noël":        {SelectionYoungAudience},
		"dès 4 ans":                  {SelectionYoungAudience},
		"jeunepublic":                {SelectionYoungAudience},
		"Mon premier ciné":           {SelectionYoungAudience},
		"L Enfance De Lart":          {SelectionYoungAudience},
		"Concert classique":          nil,
		"Interdit dès 16 ans":        nil,
		"Ciné-poussette":             nil,
		"cultissime":                 nil,
		"Culture et patrimoine":      nil,
		"Avec équipe":                nil,
		"Ambassadeurs jeunes cinéma": nil,
		"":                           nil,
	} {
		if got := SelectionsFromText(text); !slices.Equal(got, want) {
			t.Errorf("%q: %v", text, got)
		}
	}
}
