package enrichment

import (
	"context"
	"time"
)

const (
	// publicationBatchSize is the number of matches published at once: each
	// publication reconciles the public pages of the whole catalog, which costs
	// far more than matching a movie.
	publicationBatchSize = 50
	// publicationTimeout bounds one batch. It replaces the deadline of the run,
	// so the matches found before that deadline are kept.
	publicationTimeout = 2 * time.Minute
)

// Publication is a confirmed match with its TMDB metadata.
type Publication struct {
	Match    Match
	Metadata Metadata
}

// publicationBatch holds the matches of a run that are not published yet.
type publicationBatch struct {
	store Store
	items []Publication
}

// metadata reads the cached metadata of a TMDB movie, first among the matches
// waiting for publication.
func (b *publicationBatch) metadata(ctx context.Context, id int64) (Metadata, bool, error) {
	for _, item := range b.items {
		if item.Metadata.ProviderMovieID == id {
			return item.Metadata, true, nil
		}
	}
	return b.store.Metadata(ctx, ProviderTMDB, id, LocaleFrench)
}

func (b *publicationBatch) add(match Match, metadata Metadata) {
	b.items = append(b.items, Publication{Match: match, Metadata: metadata})
}

// flush publishes the waiting matches together and counts them. When the batch
// is refused, each match is published on its own so that one invalid or
// conflicting match does not discard the others; the first error is returned.
func (b *publicationBatch) flush(ctx context.Context, summary *Summary) error {
	items := b.items
	b.items = nil
	if len(items) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), publicationTimeout)
	defer cancel()
	err := b.store.Publish(ctx, items...)
	if err == nil {
		summary.Matched += len(items)
		return nil
	}
	if len(items) == 1 {
		summary.Failed++
		return err
	}
	var first error
	for _, item := range items {
		if err := b.store.Publish(ctx, item); err != nil {
			summary.Failed++
			if first == nil {
				first = err
			}
			continue
		}
		summary.Matched++
	}
	return first
}
