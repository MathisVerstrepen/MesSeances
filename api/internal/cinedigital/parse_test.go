package cinedigital

import (
	"encoding/json"
	"testing"
)

func TestAllocineIDNeverFailsACatalog(t *testing.T) {
	for raw, want := range map[string]allocineID{
		`{"allocineid":"1000014027"}`: "1000014027", `{"allocineid":1377}`: "1377", `{"allocineid":""}`: "", `{"allocineid":"0"}`: "",
		`{"allocineid":null}`: "", `{"allocineid":"tt12"}`: "", `{"allocineid":{"id":1}}`: "", `{"allocineid":-3}`: "", `{}`: "",
	} {
		var f film
		if err := json.Unmarshal([]byte(raw), &f); err != nil || f.Allocine != want {
			t.Fatalf("%s: id=%q err=%v", raw, f.Allocine, err)
		}
	}
}
