package publicmoviepg

import (
	"fmt"
	"sort"
	"time"

	"messeances/api/internal/liveshow"
)

const (
	// eventListingSlack lets two sources of one broadcast join although their
	// listing windows do not quite meet: a chain may announce a rerun weeks
	// after another dropped the premiere. Broadcasts of a work in two seasons
	// stay apart.
	eventListingSlack = 45 * 24 * time.Hour
	// eventRuntimeTolerance bounds the runtime gap between a broadcast without
	// institution label and the event it joins (introductions, intermissions).
	eventRuntimeTolerance = 15
)

// buildComponents groups sources into public movies. An administrator's local
// group is one movie; so are the sources TMDB matches to one movie. A live
// show also joins the other sources broadcasting the same institution's work
// at the same time, so one Comédie-Française evening is one page whatever
// each chain calls it. Two administrator decisions never merge.
func buildComponents(sources map[sourceKey]*source) []*component {
	keys := make([]sourceKey, 0, len(sources))
	for key := range sources {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool { return lessSourceKey(keys[i], keys[j]) })

	// A TMDB match moves with its live show when every source matched to that
	// TMDB movie is the show: a live show, or a bare title with the work's words
	// and runtime (LE CID at a chain without genres). A film sharing the match
	// keeps it, and the show's sources leave unless an administrator matched them.
	tmdbMembers := make(map[int64][]*source)
	for _, key := range keys {
		if item := sources[key]; item.localGroupID == 0 && item.confirmedTMDB > 0 {
			tmdbMembers[item.confirmedTMDB] = append(tmdbMembers[item.confirmedTMDB], item)
		}
	}
	tmdbAllLive := make(map[int64]bool, len(tmdbMembers))
	for id, members := range tmdbMembers {
		tmdbAllLive[id] = allShow(members)
	}
	nodes := newNodeSet()
	base := make(map[sourceKey]string, len(keys))
	for _, key := range keys {
		item := sources[key]
		switch {
		case item.localGroupID > 0:
			base[key] = fmt.Sprintf("local:%020d", item.localGroupID)
			nodes.add(base[key], true)
		case item.confirmedTMDB > 0 && (item.tmdbByAdmin || !eventKeyed(item) || tmdbAllLive[item.confirmedTMDB]):
			base[key] = fmt.Sprintf("tmdb:%020d", item.confirmedTMDB)
			nodes.add(base[key], item.tmdbByAdmin)
		default:
			base[key] = "source:" + key.provider + ":" + key.id
			nodes.add(base[key], false)
		}
	}
	joining := eventJoiners(keys, sources)
	joinEvents(keys, sources, base, nodes, joining)
	attachUnlabeledShows(keys, sources, base, nodes, joining)
	return collectComponents(keys, sources, base, nodes)
}

// eventJoiners are the sources whose event may join others. In a local group
// only the members of its main event do: one stray member an administrator
// put there must not pull its own event into the group.
func eventJoiners(keys []sourceKey, sources map[sourceKey]*source) map[sourceKey]bool {
	type tally struct {
		counts  map[string]int
		primary string
	}
	groups := make(map[int64]*tally)
	for _, key := range keys {
		item := sources[key]
		if item.localGroupID == 0 || !eventKeyed(item) {
			continue
		}
		group := groups[item.localGroupID]
		if group == nil {
			group = &tally{counts: map[string]int{}}
			groups[item.localGroupID] = group
		}
		group.counts[eventKey(item)]++
		if item.localPrimary {
			group.primary = eventKey(item)
		}
	}
	main := make(map[int64]string, len(groups))
	for id, group := range groups {
		events := make([]string, 0, len(group.counts))
		for event := range group.counts {
			events = append(events, event)
		}
		sort.Slice(events, func(i, j int) bool {
			if group.counts[events[i]] != group.counts[events[j]] {
				return group.counts[events[i]] > group.counts[events[j]]
			}
			if (events[i] == group.primary) != (events[j] == group.primary) {
				return events[i] == group.primary
			}
			return events[i] < events[j]
		})
		main[id] = events[0]
	}
	result := make(map[sourceKey]bool, len(keys))
	for _, key := range keys {
		item := sources[key]
		result[key] = eventKeyed(item) && (item.localGroupID == 0 || main[item.localGroupID] == eventKey(item))
	}
	return result
}

// allShow reports whether every source is a live show or a bare title of one
// of their works with a compatible runtime.
func allShow(members []*source) bool {
	for _, item := range members {
		if item.live {
			continue
		}
		bare := false
		for _, show := range members {
			if show.live && show.show.Work != "" && liveshow.Normalize(item.title) == show.show.Work && compatibleRuntime(item.runtime, show.runtime) {
				bare = true
				break
			}
		}
		if !bare {
			return false
		}
	}
	return true
}

// eventKeyed reports whether a source names both the institution and the
// work of its live show.
func eventKeyed(item *source) bool {
	return item.live && item.show.Institution != liveshow.InstitutionUnknown && item.show.Work != ""
}

func eventKey(item *source) string {
	return string(item.show.Institution) + "\x00" + item.show.Work
}

// joinEvents joins sources of one institution's work whose listing windows
// overlap, allowing for eventListingSlack.
func joinEvents(keys []sourceKey, sources map[sourceKey]*source, base map[sourceKey]string, nodes *nodeSet, joining map[sourceKey]bool) {
	byEvent := make(map[string][]*source)
	for _, key := range keys {
		if item := sources[key]; joining[key] {
			byEvent[eventKey(item)] = append(byEvent[eventKey(item)], item)
		}
	}
	events := make([]string, 0, len(byEvent))
	for event := range byEvent {
		events = append(events, event)
	}
	sort.Strings(events)
	for _, event := range events {
		members := byEvent[event]
		sort.SliceStable(members, func(i, j int) bool {
			if !members[i].firstSeen.Equal(members[j].firstSeen) {
				return members[i].firstSeen.Before(members[j].firstSeen)
			}
			return lessSourceKey(members[i].key, members[j].key)
		})
		head, end := members[0], members[0].lastSeen
		for _, item := range members[1:] {
			if item.firstSeen.After(end.Add(eventListingSlack)) {
				head, end = item, item.lastSeen
				continue
			}
			nodes.union(base[head.key], base[item.key])
			if item.lastSeen.After(end) {
				end = item.lastSeen
			}
		}
	}
}

// attachUnlabeledShows joins a live show that names its work but not its
// institution (Kinepolis' Saison 26/27 : Macbeth, Cinéville's DON GIOVANNI
// with genre Opéra) to the only event of that work listed at the same time
// with a compatible runtime. Ambiguous ones keep their own page.
func attachUnlabeledShows(keys []sourceKey, sources map[sourceKey]*source, base map[sourceKey]string, nodes *nodeSet, joining map[sourceKey]bool) {
	byWork := make(map[string][]*source)
	for _, key := range keys {
		if item := sources[key]; joining[key] {
			byWork[item.show.Work] = append(byWork[item.show.Work], item)
		}
	}
	for _, key := range keys {
		item := sources[key]
		if item.localGroupID > 0 || item.tmdbByAdmin {
			continue
		}
		work := ""
		switch {
		case item.live && item.show.Institution == liveshow.InstitutionUnknown:
			work = item.show.Work
		case !item.live && item.confirmedTMDB == 0 && item.runtime > 0:
			// A bare title is exactly the work's words: LE CID, MANON.
			work = liveshow.Normalize(item.title)
		}
		if work == "" {
			continue
		}
		runtimes := make(map[string][]*source)
		for _, labeled := range byWork[work] {
			if overlapping(item, labeled) {
				root := nodes.find(base[labeled.key])
				runtimes[root] = append(runtimes[root], labeled)
			}
		}
		candidates := make([]string, 0, len(runtimes))
		for root, labeled := range runtimes {
			runtime := commonSourceRuntime(labeled)
			if compatibleRuntime(item.runtime, runtime) && (item.live || runtime > 0) {
				candidates = append(candidates, root)
			}
		}
		if len(candidates) == 1 {
			nodes.union(candidates[0], base[key])
		}
	}
}

func overlapping(a, b *source) bool {
	return !a.firstSeen.After(b.lastSeen.Add(eventListingSlack)) && !b.firstSeen.After(a.lastSeen.Add(eventListingSlack))
}

func compatibleRuntime(a, b int) bool {
	return a == 0 || b == 0 || abs(a-b) <= eventRuntimeTolerance
}

func abs(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

// collectComponents turns joined nodes into components. A component keeps a
// local group's identity, else its only administrator TMDB match, else its
// only TMDB match; several TMDB movies leave it without one.
func collectComponents(keys []sourceKey, sources map[sourceKey]*source, base map[sourceKey]string, nodes *nodeSet) []*component {
	byRoot := make(map[string]*component)
	order := make(map[string]string)
	type tmdbVotes struct{ admin, automatic map[int64]bool }
	votes := make(map[string]*tmdbVotes)
	for _, key := range keys {
		item := sources[key]
		root := nodes.find(base[key])
		group := byRoot[root]
		if group == nil {
			group = &component{}
			byRoot[root] = group
			votes[root] = &tmdbVotes{admin: map[int64]bool{}, automatic: map[int64]bool{}}
			order[root] = base[key]
		}
		if base[key] < order[root] {
			order[root] = base[key]
		}
		if item.localGroupID > 0 {
			group.localGroupID = item.localGroupID
			if item.localPrimary {
				group.primary = item.key
			}
		} else if item.confirmedTMDB > 0 && base[key] == fmt.Sprintf("tmdb:%020d", item.confirmedTMDB) {
			if item.tmdbByAdmin {
				votes[root].admin[item.confirmedTMDB] = true
			} else {
				votes[root].automatic[item.confirmedTMDB] = true
			}
		}
		group.event = group.event || eventKeyed(item)
		group.members = append(group.members, item)
	}
	roots := make([]string, 0, len(byRoot))
	for root, group := range byRoot {
		roots = append(roots, root)
		if group.localGroupID > 0 {
			continue
		}
		if len(votes[root].admin) == 1 {
			group.tmdbID = onlyKey(votes[root].admin)
		} else if len(votes[root].admin) == 0 && len(votes[root].automatic) == 1 {
			group.tmdbID = onlyKey(votes[root].automatic)
		}
	}
	sort.Slice(roots, func(i, j int) bool { return order[roots[i]] < order[roots[j]] })
	result := make([]*component, 0, len(roots))
	for _, root := range roots {
		result = append(result, byRoot[root])
	}
	return result
}

func onlyKey(set map[int64]bool) int64 {
	for key := range set {
		return key
	}
	return 0
}

// nodeSet is a union-find over identity nodes; two hard nodes (administrator
// decisions) never join.
type nodeSet struct {
	parent map[string]string
	hard   map[string]bool
}

func newNodeSet() *nodeSet {
	return &nodeSet{parent: map[string]string{}, hard: map[string]bool{}}
}

func (s *nodeSet) add(node string, hard bool) {
	if _, found := s.parent[node]; !found {
		s.parent[node] = node
	}
	root := s.find(node)
	s.hard[root] = s.hard[root] || hard
}

func (s *nodeSet) find(node string) string {
	for s.parent[node] != node {
		s.parent[node] = s.parent[s.parent[node]]
		node = s.parent[node]
	}
	return node
}

func (s *nodeSet) union(a, b string) bool {
	a, b = s.find(a), s.find(b)
	if a == b {
		return true
	}
	if s.hard[a] && s.hard[b] {
		return false
	}
	if b < a {
		a, b = b, a
	}
	s.parent[b] = a
	s.hard[a] = s.hard[a] || s.hard[b]
	return true
}
