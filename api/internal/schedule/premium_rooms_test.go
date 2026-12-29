package schedule

import (
	"reflect"
	"testing"
)

func TestPremiumRoomsOfACinema(t *testing.T) {
	session := func(room string, labels ...SessionLabel) ShowtimeRecord {
		return ShowtimeRecord{Room: room, Labels: labels}
	}
	for name, test := range map[string]struct {
		showtimes []ShowtimeRecord
		want      *PremiumRooms
	}{
		"no session":      {nil, nil},
		"no premium room": {[]ShowtimeRecord{session("1", LabelDebate), session("2")}, nil},
		"one room among others": {
			[]ShowtimeRecord{session("1"), session("5", LabelPremiumRoom), session("5", LabelDebate, LabelPremiumRoom), session("4DX")},
			&PremiumRooms{Rooms: 1},
		},
		"half of the rooms": {
			[]ShowtimeRecord{session("1"), session("2", LabelPremiumRoom)},
			&PremiumRooms{Rooms: 1},
		},
		// Pathé Quai d'Ivry forgets the tag on a few sessions of a room.
		"whole cinema but its IMAX": {
			[]ShowtimeRecord{session("1", LabelPremiumRoom), session("2"), session("2", LabelPremiumRoom), session("IMAX")},
			&PremiumRooms{Rooms: 2, WholeCinema: true},
		},
	} {
		positions := make([]int, len(test.showtimes))
		for index := range positions {
			positions[index] = index
		}
		if got := premiumRooms(test.showtimes, positions); !reflect.DeepEqual(got, test.want) {
			t.Errorf("%s: premium=%+v", name, got)
		}
	}
}

func TestPremiumRoomsReachTheDirectoryAndTheCinemaPage(t *testing.T) {
	data := nonFilmDataset()
	premium := data.Showtimes[0].TheaterID
	for index := range data.Showtimes {
		if data.Showtimes[index].TheaterID == premium {
			data.Showtimes[index].Labels = []SessionLabel{LabelPremiumRoom}
		}
	}
	service := advanceService(t, data)
	found := false
	for _, theater := range service.Theaters(TheaterCatalogQuery{}) {
		page, err := service.TheaterShowtimes(TheaterShowtimesQuery{Slug: theater.Slug})
		if err != nil || !reflect.DeepEqual(page.Premium, theater.Premium) {
			t.Errorf("%s: page=%+v directory=%+v err=%v", theater.ID, page.Premium, theater.Premium, err)
		}
		if (theater.Premium != nil) != (theater.ID == premium) {
			t.Errorf("%s: premium=%+v", theater.ID, theater.Premium)
		}
		if theater.Premium != nil {
			found = theater.Premium.WholeCinema
		}
	}
	if !found {
		t.Error("no premium cinema in the directory")
	}
}
