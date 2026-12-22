package schedule

import (
	"strings"

	"messeances/api/internal/liveshow"
)

// House selections: the programme a chain files a film or a session under,
// « UGC Culte » or « Kultissime ». They travel with the session labels but say
// nothing about what happens on site, so the special session filter ignores
// them.
const (
	SelectionUGCCulte           SessionLabel = "ugc_culte"
	SelectionUGCFamily          SessionLabel = "ugc_family"
	SelectionUGCDecouvre        SessionLabel = "ugc_decouvre"
	SelectionUGCFrissonne       SessionLabel = "ugc_frissonne"
	SelectionUGCDocs            SessionLabel = "ugc_docs"
	SelectionKultissime         SessionLabel = "kinepolis_kultissime"
	SelectionClassiques         SessionLabel = "kinepolis_classiques"
	SelectionToutPetits         SessionLabel = "kinepolis_tout_petits"
	SelectionMatineeMagique     SessionLabel = "kinepolis_matinee_magique"
	SelectionCineDailleurs      SessionLabel = "kinepolis_cine_dailleurs"
	SelectionAutreRegard        SessionLabel = "pathe_autre_regard"
	SelectionMK2Jeunesse        SessionLabel = "mk2_jeunesse"
	SelectionMK2Revelation      SessionLabel = "mk2_revelation"
	SelectionCultissime         SessionLabel = "cineville_cultissime"
	SelectionCultAnim           SessionLabel = "cineville_cultanim"
	SelectionJapanimation       SessionLabel = "cineville_japanimation"
	SelectionJeDecouvreLeCinema SessionLabel = "cineville_je_decouvre_le_cinema"
	SelectionBambino            SessionLabel = "cineville_bambino"
	SelectionVendrediFrissons   SessionLabel = "cineville_vendredi_frissons"
	SelectionTelerama           SessionLabel = "telerama"
)

// houseSelections lists every selection in the order sessions carry them,
// after the special labels.
var houseSelections = []SessionLabel{
	SelectionUGCCulte, SelectionUGCFamily, SelectionUGCDecouvre, SelectionUGCFrissonne, SelectionUGCDocs,
	SelectionKultissime, SelectionClassiques, SelectionToutPetits, SelectionMatineeMagique, SelectionCineDailleurs,
	SelectionAutreRegard,
	SelectionMK2Jeunesse, SelectionMK2Revelation,
	SelectionCultissime, SelectionCultAnim, SelectionJapanimation, SelectionJeDecouvreLeCinema, SelectionBambino, SelectionVendrediFrissons,
	SelectionTelerama,
}

// houseSelectionNames gives the names each chain publishes, without accents,
// punctuation or spaces. Promotional tags put on current hits are left out on
// purpose: « UGC Aime », « UGC Spectateurs », « Coup de Cœur », « On a vu, on a
// aimé ».
var houseSelectionNames = map[Provider]map[string]SessionLabel{
	ProviderUGC: {
		"selectionugcculte":  SelectionUGCCulte,
		"selectionugcfamily": SelectionUGCFamily,
		"ugcdecouvre":        SelectionUGCDecouvre,
		"ugcfrissonne":       SelectionUGCFrissonne,
		"selectionugcdocs":   SelectionUGCDocs,
	},
	ProviderKinepolis: {
		"kultissime":             SelectionKultissime,
		"lesclassiques":          SelectionClassiques,
		"seancetoutpetits":       SelectionToutPetits,
		"matineemagique":         SelectionMatineeMagique,
		"matineemagiqueprestige": SelectionMatineeMagique,
		"cinedailleurs":          SelectionCineDailleurs,
	},
	ProviderPathe: {
		"lautreregard": SelectionAutreRegard,
	},
	ProviderMK2: {
		"jeunesse":      SelectionMK2Jeunesse,
		"mk2revelation": SelectionMK2Revelation,
	},
	ProviderCineville: {
		"cultissime":         SelectionCultissime,
		"cultanim":           SelectionCultAnim,
		"japanimation":       SelectionJapanimation,
		"jedecouvrelecinema": SelectionJeDecouvreLeCinema,
		"bambino":            SelectionBambino,
		"vendredifrissons":   SelectionVendrediFrissons,
		"telerama":           SelectionTelerama,
	},
}

// HouseSelection reads the name a chain gives to one of its programmes. An
// unknown name gives none.
func HouseSelection(provider Provider, name string) []SessionLabel {
	if selection, ok := houseSelectionNames[provider][compactName(name)]; ok {
		return []SessionLabel{selection}
	}
	return nil
}

// KinepolisSelection also needs the film title: « Festival » covers any
// festival, and only the title says « Telerama : ».
func KinepolisSelection(event, title string) []SessionLabel {
	if compactName(event) == "festival" && strings.HasPrefix(compactName(title), "telerama") {
		return []SessionLabel{SelectionTelerama}
	}
	return HouseSelection(ProviderKinepolis, event)
}

func compactName(name string) string {
	return strings.ReplaceAll(liveshow.Normalize(name), " ", "")
}
