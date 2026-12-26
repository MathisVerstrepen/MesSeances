package schedule

// MoviesByTMDBID describes the film pages of confirmed TMDB films. Films
// without a page are absent.
func (s *Service) MoviesByTMDBID(ids []int64) (map[int64]MovieCatalogItem, error) {
	view := s.source.Snapshot()
	if view == nil {
		return nil, ErrNoCompleteSnapshot
	}
	wanted := make(map[int64]bool, len(ids))
	for _, id := range ids {
		wanted[id] = true
	}
	movies := make(map[int64]MovieCatalogItem, len(ids))
	for _, page := range view.movieBySlug {
		if page.publicMovie < 0 {
			continue
		}
		if record := view.data.PublicMovies[page.publicMovie]; wanted[record.TMDBID] {
			movies[record.TMDBID] = materializePublicMovie(record)
		}
	}
	return movies, nil
}

// MovieTMDBIDs gives the confirmed TMDB film of each page. The pages without
// one are absent.
func (s *Service) MovieTMDBIDs(slugs []string) (map[string]int64, error) {
	view := s.source.Snapshot()
	if view == nil {
		return nil, ErrNoCompleteSnapshot
	}
	ids := make(map[string]int64, len(slugs))
	for _, slug := range slugs {
		page, found := view.movieBySlug[slug]
		if !found || page.publicMovie < 0 {
			continue
		}
		if id := view.data.PublicMovies[page.publicMovie].TMDBID; id > 0 {
			ids[slug] = id
		}
	}
	return ids, nil
}
