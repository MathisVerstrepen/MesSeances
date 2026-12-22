package schedule

import (
	"regexp"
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
	SelectionMiniSeance         SessionLabel = "pathe_mini_seance"
	SelectionCineHits           SessionLabel = "pathe_cine_hits"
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
	// The programmes below have no chain: independent cinemas word them freely.
	SelectionHanabi        SessionLabel = "hanabi"
	SelectionCineCulte     SessionLabel = "cine_culte"
	SelectionYoungAudience SessionLabel = "young_audience"
)

// houseSelections lists every selection in the order sessions carry them,
// after the special labels.
var houseSelections = []SessionLabel{
	SelectionUGCCulte, SelectionUGCFamily, SelectionUGCDecouvre, SelectionUGCFrissonne, SelectionUGCDocs,
	SelectionKultissime, SelectionClassiques, SelectionToutPetits, SelectionMatineeMagique, SelectionCineDailleurs,
	SelectionAutreRegard, SelectionMiniSeance, SelectionCineHits,
	SelectionMK2Jeunesse, SelectionMK2Revelation,
	SelectionCultissime, SelectionCultAnim, SelectionJapanimation, SelectionJeDecouvreLeCinema, SelectionBambino, SelectionVendrediFrissons,
	SelectionTelerama, SelectionHanabi, SelectionCineCulte, SelectionYoungAudience,
}

// classicSelections file a film as a classic whatever its age.
var classicSelections = []SessionLabel{
	SelectionUGCCulte, SelectionKultissime, SelectionClassiques, SelectionCultissime, SelectionCineCulte,
}

// youngAudienceSelections are the programmes meant for children.
var youngAudienceSelections = []SessionLabel{
	SelectionUGCFamily, SelectionToutPetits, SelectionMatineeMagique, SelectionMiniSeance, SelectionMK2Jeunesse,
	SelectionJeDecouvreLeCinema, SelectionBambino, SelectionYoungAudience,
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
		"famille":      SelectionYoungAudience,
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
		"cinedecouverte":     SelectionYoungAudience,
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

// PatheSelection also needs the show title: two programmes are only written
// there, « Ma mini-séance : Peppa fête Noël ».
func PatheSelection(flag, title string) []SessionLabel {
	title = compactName(title)
	switch {
	case strings.HasPrefix(title, "maminiseance"):
		return []SessionLabel{SelectionMiniSeance}
	case strings.HasPrefix(title, "laseancecinehits"):
		return []SessionLabel{SelectionCineHits}
	}
	return HouseSelection(ProviderPathe, flag)
}

// The patterns read text normalized by liveshow.Normalize.
var (
	teleramaText = regexp.MustCompile(`\btelerama\b`)
	hanabiText   = regexp.MustCompile(`\bhanabi\b`)
	// « Classique » is not read: on Webedia sites it names the standard seats,
	// next to « Premium » and « Lodge ».
	cineCulteText = regexp.MustCompile(`\b(?:cine|films?|seances?|soirees?) ?cultes?\b`)
	// Ciné-poussette is left out: parents watch the films of the week there.
	youngAudienceText = regexp.MustCompile(`\b(?:jeune ?public|tout ?petits|mon premier cine(?:ma)?|cinema des enfants|l ?enfance de l ?art|kids club|cine ?(?:gouter|famille|recre|bambin|mome|minot)s?|des [2-9] ans)\b`)
)

// SelectionsFromText reads the programme an independent cinema writes next to
// one session, « Festival Télérama » or « Ciné-goûter ». Film titles must not
// be passed.
func SelectionsFromText(headline string) []SessionLabel {
	text := liveshow.Normalize(headline)
	if text == "" {
		return nil
	}
	var labels []SessionLabel
	for _, programme := range []struct {
		pattern *regexp.Regexp
		label   SessionLabel
	}{
		{teleramaText, SelectionTelerama},
		{hanabiText, SelectionHanabi},
		{cineCulteText, SelectionCineCulte},
		{youngAudienceText, SelectionYoungAudience},
	} {
		if programme.pattern.MatchString(text) {
			labels = append(labels, programme.label)
		}
	}
	return labels
}

func compactName(name string) string {
	return strings.ReplaceAll(liveshow.Normalize(name), " ", "")
}
