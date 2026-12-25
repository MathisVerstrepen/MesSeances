package cotecine

import (
	"regexp"
	"strconv"

	"golang.org/x/net/html"
)

var (
	// roomNumber is the pictogram of a numbered auditorium ("sal_02.png").
	roomNumber = regexp.MustCompile(`/sal_([0-9]{1,2})\.png$`)
	// roomVintage ends the name of a pictogram a cinema has redrawn
	// ("tag_grex_s2_2023.png").
	roomVintage = regexp.MustCompile(`_20[0-9]{2}$`)
)

// namedRooms are the auditoriums a cinema shows with pictograms of its own: Le
// Grand Rex, whose auditoriums 3 to 6 are only numbered.
var namedRooms = map[string]string{
	"grex_srex":      "Grand Rex",
	"grex_slarge":    "Grand Large",
	"grex_s2":        "Infinite",
	"grex_s3":        "Rex 3",
	"grex_s4":        "Rex 4",
	"grex_s5":        "Rex 5",
	"grex_s6":        "Rex 6",
	"salle_emeraude": "Émeraude",
}

// roomTag names the auditorium a session's pictograms show. It is empty when
// there is none, or when they contradict each other.
func roomTag(item *html.Node) string {
	room, conflict := "", false
	add := func(name string) {
		name = "Salle " + name
		conflict = conflict || room != "" && room != name
		room = name
	}
	for _, img := range nodes(item, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "img" }) {
		if m := roomNumber.FindStringSubmatch(attr(img, "src")); m != nil {
			if number, err := strconv.Atoi(m[1]); err == nil && number > 0 {
				add(strconv.Itoa(number))
			}
		}
	}
	for tag := range imageTags(item) {
		if name := namedRooms[roomVintage.ReplaceAllString(tag, "")]; name != "" {
			add(name)
		}
	}
	if conflict {
		return ""
	}
	return room
}

// roomNames names the auditorium ids whose sessions all show the same room.
func roomNames(sessions []session) map[string]string {
	names := map[string]string{}
	for _, x := range sessions {
		if x.hall == "" || x.room == "" {
			continue
		}
		if name, seen := names[x.hall]; !seen {
			names[x.hall] = x.room
		} else if name != x.room {
			names[x.hall] = ""
		}
	}
	return names
}

// nameRooms names the room of the sessions that only have an auditorium id.
func nameRooms(sessions []session, names map[string]string) {
	for i, x := range sessions {
		if x.room == "" {
			sessions[i].room = names[x.hall]
		}
	}
}
