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
	named := []SessionLabel{SelectionTelerama}
	for _, names := range houseSelectionNames {
		for name, selection := range names {
			if name != compactName(name) || !slices.Contains(houseSelections, selection) {
				t.Errorf("%q gives %q", name, selection)
			}
			named = append(named, selection)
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
