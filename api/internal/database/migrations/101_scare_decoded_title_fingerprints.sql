-- SCARE platforms published some titles with HTML entities ("d&rsquo;Abraham",
-- "&#8211;"). The connector now decodes them, which changes the normalized title
-- that fingerprints each TMDB decision: the matcher would evaluate these films
-- again and replace administrator matches and rejections. Automatic decisions
-- are left to that new evaluation, which searches TMDB with the decoded title.
-- Only &rsquo; and &#8211; were ever published; both decode to punctuation,
-- which normalization turns into a separator, so the decoded fingerprint is the
-- stored one without the entity's word.
UPDATE movie_matches decision
SET normalized_source_title = decoded.title
FROM (
    SELECT stored.source_provider, stored.source_movie_id, stored.metadata_provider,
        (SELECT string_agg(word, ' ' ORDER BY position)
         FROM regexp_split_to_table(stored.normalized_source_title, ' ') WITH ORDINALITY AS words(word, position)
         WHERE word NOT IN ('rsquo', '8211')) AS title
    FROM movie_matches stored
    JOIN public_movie_sources source
      ON source.source_provider = stored.source_provider AND source.source_movie_id = stored.source_movie_id
    WHERE stored.source_provider = 'scare' AND stored.decision_origin = 'admin'
      AND source.title ~ '&(rsquo|#8211);'
) decoded
WHERE decision.source_provider = decoded.source_provider
  AND decision.source_movie_id = decoded.source_movie_id
  AND decision.metadata_provider = decoded.metadata_provider
  AND decoded.title IS NOT NULL
  AND decoded.title <> decision.normalized_source_title;
