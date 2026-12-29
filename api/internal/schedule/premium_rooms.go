package schedule

import "slices"

// PremiumRooms sums up the premium rooms of a cinema, read from the sessions on
// its programme.
type PremiumRooms struct {
	Rooms int `json:"rooms"`
	// WholeCinema tells that most rooms are premium. The others are usually the
	// IMAX and 4DX rooms, which keep their own format.
	WholeCinema bool `json:"whole_cinema"`
}

func premiumRooms(showtimes []ShowtimeRecord, positions []int) *PremiumRooms {
	rooms := make(map[string]bool)
	premium := 0
	for _, position := range positions {
		room := showtimes[position].Room
		if rooms[room] {
			continue
		}
		rooms[room] = slices.Contains(showtimes[position].Labels, LabelPremiumRoom)
		if rooms[room] {
			premium++
		}
	}
	if premium == 0 {
		return nil
	}
	return &PremiumRooms{Rooms: premium, WholeCinema: premium*2 > len(rooms)}
}

func (p *PremiumRooms) clone() *PremiumRooms {
	if p == nil {
		return nil
	}
	copied := *p
	return &copied
}
