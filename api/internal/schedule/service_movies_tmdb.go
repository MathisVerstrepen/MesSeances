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
