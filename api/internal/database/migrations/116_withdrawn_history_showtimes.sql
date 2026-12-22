-- History keeps every session ever published. Providers also cancel sessions and
-- re-issue them under new IDs before they start: those rows stay retained, but
-- are marked withdrawn and leave the statistics.
--
-- Existing rows are not scanned here: the API's history worker marks them once,
-- then sets withdrawn_marked.
ALTER TABLE screening_history_showtimes ADD COLUMN withdrawn boolean NOT NULL DEFAULT false;
ALTER TABLE screening_statistics_state ADD COLUMN withdrawn_marked boolean NOT NULL DEFAULT false;

-- Same capture as migration 071, counting only sessions that are not withdrawn.
-- Marking a session subtracts it; publishing it again adds it back.
CREATE OR REPLACE FUNCTION screening_statistics_capture() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE changed bigint;
BEGIN
    PERFORM 1 FROM screening_statistics_state WHERE singleton FOR UPDATE;
    IF TG_OP = 'INSERT' THEN
        INSERT INTO screening_statistics_pending(provider,movie_provider_id,theater_id,language,format,service_date,hour,delta)
        SELECT provider,movie_provider_id,theater_id,language,format,service_date,hour,sum(delta) FROM (SELECT provider,movie_provider_id,theater_id,language,format,service_date,extract(hour FROM start_time AT TIME ZONE 'Europe/Paris')::smallint AS hour,1::bigint delta FROM new_rows WHERE NOT withdrawn) changes
        GROUP BY provider,movie_provider_id,theater_id,language,format,service_date,hour HAVING sum(delta)<>0
        ON CONFLICT (provider,movie_provider_id,theater_id,language,format,service_date,hour) DO UPDATE SET delta=screening_statistics_pending.delta+excluded.delta;
    ELSIF TG_OP = 'UPDATE' THEN
        INSERT INTO screening_statistics_pending(provider,movie_provider_id,theater_id,language,format,service_date,hour,delta)
        SELECT provider,movie_provider_id,theater_id,language,format,service_date,hour,sum(delta) FROM (SELECT provider,movie_provider_id,theater_id,language,format,service_date,extract(hour FROM start_time AT TIME ZONE 'Europe/Paris')::smallint AS hour,-1::bigint delta FROM old_rows WHERE NOT withdrawn UNION ALL SELECT provider,movie_provider_id,theater_id,language,format,service_date,extract(hour FROM start_time AT TIME ZONE 'Europe/Paris')::smallint AS hour,1::bigint delta FROM new_rows WHERE NOT withdrawn) changes
        GROUP BY provider,movie_provider_id,theater_id,language,format,service_date,hour HAVING sum(delta)<>0
        ON CONFLICT (provider,movie_provider_id,theater_id,language,format,service_date,hour) DO UPDATE SET delta=screening_statistics_pending.delta+excluded.delta;
    ELSIF TG_OP = 'DELETE' THEN
        INSERT INTO screening_statistics_pending(provider,movie_provider_id,theater_id,language,format,service_date,hour,delta)
        SELECT provider,movie_provider_id,theater_id,language,format,service_date,hour,sum(delta) FROM (SELECT provider,movie_provider_id,theater_id,language,format,service_date,extract(hour FROM start_time AT TIME ZONE 'Europe/Paris')::smallint AS hour,-1::bigint delta FROM old_rows WHERE NOT withdrawn) changes
        GROUP BY provider,movie_provider_id,theater_id,language,format,service_date,hour HAVING sum(delta)<>0
        ON CONFLICT (provider,movie_provider_id,theater_id,language,format,service_date,hour) DO UPDATE SET delta=screening_statistics_pending.delta+excluded.delta;
    END IF;
    GET DIAGNOSTICS changed = ROW_COUNT;
    IF changed > 0 THEN
        UPDATE screening_statistics_state SET revision=revision+1 WHERE singleton;
    END IF;
    RETURN NULL;
END;
$$;
