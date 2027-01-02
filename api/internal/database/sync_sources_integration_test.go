package database

import (
	"context"
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"messeances/api/internal/geocoding"
	"messeances/api/internal/schedule"
	"messeances/api/internal/syncsource"
)

func TestSyncSourcesStoreAndConstraintsIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	pool, _ := newMigrationTestPool(t, ctx, "sync_sources_")
	if err := RunMigrations(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var registered bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM providers WHERE key='ticketingcine')`).Scan(&registered); err != nil || !registered {
		t.Fatal("ticketingcine provider not registered", err)
	}
	var seeded, enabled int
	if err := pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE enabled) FROM sync_sources WHERE provider='ticketingcine' AND source_key ~ '^EMS[0-9]{4}$' AND cnc_id IS NOT NULL AND name <> ''`).Scan(&seeded, &enabled); err != nil || seeded != 134+481+1-1+27 || enabled != 0 {
		t.Fatal("seeded TicketingCiné sources", seeded, enabled, err)
	}
	var scare, scareEnabled int
	if err := pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE enabled) FROM sync_sources WHERE provider='scare' AND source_key ~ '^[1-9][0-9]*$' AND cnc_id IS NOT NULL AND name <> ''`).Scan(&scare, &scareEnabled); err != nil || scare != 94+2+1-1-1-1-1 || scareEnabled != 0 {
		t.Fatal("seeded SCARE sources", scare, scareEnabled, err)
	}
	var webedia, webediaEnabled int
	if err := pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE enabled) FROM sync_sources WHERE provider='webedia' AND source_key ~ '^[A-Z][A-Z0-9]{4}$' AND website ~ '^https://[a-z0-9.-]+/$' AND cnc_id IS NOT NULL`).Scan(&webedia, &webediaEnabled); err != nil || webedia != 67+4+12+97+6+3+1 || webediaEnabled != 0 {
		t.Fatal("seeded Webedia sources", webedia, webediaEnabled, err)
	}
	var cotecine, cotecineEnabled int
	if err := pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE enabled) FROM sync_sources WHERE provider='cotecine' AND source_key ~ '^[1-9][0-9]*$' AND website ~ '^https://[a-z0-9.-]+/([a-z0-9-]+/)*$' AND cnc_id IS NOT NULL AND params->>'address' <> '' AND params->>'postal_code' ~ '^[0-9]{5}$' AND params->>'city' <> ''`).Scan(&cotecine, &cotecineEnabled); err != nil || cotecine != 24-5+1+8+19+4+1 || cotecineEnabled != 0 {
		t.Fatal("seeded Cotecine sources", cotecine, cotecineEnabled, err)
	}
	var cinedigital, cinedigitalEnabled int
	if err := pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE enabled) FROM sync_sources WHERE provider='cinedigital' AND source_key ~ '^[a-z][a-z0-9]{2,62}$' AND website = 'https://' || source_key || '.cine.boutique/' AND params->>'name' <> '' AND params->>'address' <> '' AND params->>'postal_code' ~ '^[0-9]{5}$' AND params->>'city' <> ''`).Scan(&cinedigital, &cinedigitalEnabled); err != nil || cinedigital != 4+89+7+14 || cinedigitalEnabled != 0 {
		t.Fatal("seeded Ciné Digital sources", cinedigital, cinedigitalEnabled, err)
	}
	var notrebilletterie, notrebilletterieEnabled int
	if err := pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE enabled) FROM sync_sources WHERE provider='notrebilletterie' AND website = 'https://' || source_key || '.notre-billetterie.fr/' AND cnc_id IS NOT NULL AND params->>'name' <> '' AND params->>'address' <> '' AND params->>'postal_code' ~ '^[0-9]{5}$' AND params->>'city' <> '' AND params->>'calendar' LIKE 'CINE%'`).Scan(&notrebilletterie, &notrebilletterieEnabled); err != nil || notrebilletterie != 6 || notrebilletterieEnabled != 0 {
		t.Fatal("seeded Notre-Billetterie sources", notrebilletterie, notrebilletterieEnabled, err)
	}
	var cinemasites, cinemasitesEnabled int
	if err := pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE enabled) FROM sync_sources WHERE provider='cinemasites' AND website ~ '^https://[a-z0-9.-]+/$' AND cnc_id IS NOT NULL AND params->>'name' <> '' AND params->>'address' <> '' AND params->>'postal_code' ~ '^[0-9]{5}$' AND params->>'city' <> ''`).Scan(&cinemasites, &cinemasitesEnabled); err != nil || cinemasites != 2 || cinemasitesEnabled != 0 {
		t.Fatal("seeded cinema sites", cinemasites, cinemasitesEnabled, err)
	}
	var arinasoft, arinasoftEnabled int
	if err := pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE enabled) FROM sync_sources WHERE provider='arinasoft' AND website ~ '^https://[a-z0-9.-]+/$' AND cnc_id IS NOT NULL AND params->>'name' <> '' AND params->>'address' <> '' AND params->>'postal_code' ~ '^[0-9]{5}$' AND params->>'city' <> ''`).Scan(&arinasoft, &arinasoftEnabled); err != nil || arinasoft != 6 || arinasoftEnabled != 0 {
		t.Fatal("seeded ArinaSoft sources", arinasoft, arinasoftEnabled, err)
	}
	var total int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM sync_sources`).Scan(&total); err != nil || total != seeded+scare+webedia+cotecine+cinedigital+notrebilletterie+cinemasites+arinasoft {
		t.Fatal("unexpected seeded sources", total, err)
	}
	var shared int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM sync_sources a JOIN sync_sources b ON a.cnc_id = b.cnc_id AND a.provider < b.provider`).Scan(&shared); err != nil || shared != 0 {
		t.Fatal("a cinema is seeded for two providers", shared, err)
	}
	for _, statement := range []string{
		`INSERT INTO sync_sources (provider,source_key,enabled,name,website,cnc_id) VALUES ('ticketingcine','EMS1999',true,'Cinéma A','https://cinema-a.example/','123456')`,
		`INSERT INTO sync_sources (provider,source_key,enabled,params) VALUES ('ticketingcine','EMS0042',true,'{"note":"x"}')`,
		`INSERT INTO sync_sources (provider,source_key,enabled) VALUES ('ticketingcine','EMS9999',false)`,
		`INSERT INTO sync_sources (provider,source_key,enabled) VALUES ('ugc','42',true)`,
	} {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatal(statement, err)
		}
	}
	sources, err := syncsource.NewPostgresStore(pool).Enabled(ctx, schedule.ProviderTicketingcine)
	if err != nil {
		t.Fatal(err)
	}
	if len(sources) != 2 || sources[0].Key != "EMS0042" || sources[1].Key != "EMS1999" || sources[1].Name != "Cinéma A" || sources[1].Website != "https://cinema-a.example/" || sources[1].CNCID != "123456" || string(sources[0].Params) != `{"note": "x"}` || sources[0].Provider != schedule.ProviderTicketingcine {
		t.Fatalf("sources=%+v", sources)
	}
	for _, statement := range []string{
		`INSERT INTO sync_sources (provider,source_key) VALUES ('unregistered','EMS1')`,
		`INSERT INTO sync_sources (provider,source_key) VALUES ('ticketingcine','bad key')`,
		`INSERT INTO sync_sources (provider,source_key) VALUES ('ticketingcine','EMS1999')`,
		`INSERT INTO sync_sources (provider,source_key,website) VALUES ('ticketingcine','EMS1','http://cinema.example/')`,
		`INSERT INTO sync_sources (provider,source_key,name) VALUES ('ticketingcine','EMS2',' padded ')`,
		`INSERT INTO sync_sources (provider,source_key,params) VALUES ('ticketingcine','EMS3','[]')`,
		`INSERT INTO sync_sources (provider,source_key,cnc_id) VALUES ('ticketingcine','EMS4','12 34')`,
	} {
		if _, err := pool.Exec(ctx, statement); err == nil {
			t.Fatal("invalid source accepted", statement)
		}
	}
}

// Migration 102 moves five Cotecine cinemas to their new vendor, keeping the
// operator's enabled state and any row already configured for that vendor.
func TestCotecineMovedCinemasMigrationIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	pool, _ := newMigrationTestPool(t, ctx, "sync_sources_moved_")
	if err := RunMigrationsThrough(ctx, pool, 101); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`UPDATE sync_sources SET enabled = true WHERE provider = 'cotecine' AND source_key IN ('1731', '4173', '208')`,
		`INSERT INTO sync_sources (provider, source_key, enabled, name, website, cnc_id) VALUES ('webedia', 'W2000', true, 'Operator label', 'https://www.cinema-ajaccio.fr/', '13686')`,
	} {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatal(statement, err)
		}
	}
	if err := RunMigrations(ctx, pool); err != nil {
		t.Fatal(err)
	}
	rows, err := pool.Query(ctx, `SELECT provider || ':' || source_key || ':' || enabled || ':' || name || ':' || website || ':' || cnc_id FROM sync_sources
		WHERE (provider, source_key) IN (('webedia', 'C0134'), ('webedia', 'P6865'), ('webedia', 'W2000'), ('webedia', 'P0927'), ('ticketingcine', 'EMS1103'))
		   OR (provider = 'cotecine' AND source_key IN ('563', '1731', '4173', '4462', '4464', '208'))
		ORDER BY provider, source_key`)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for rows.Next() {
		var row string
		if err := rows.Scan(&row); err != nil {
			t.Fatal(err)
		}
		got = append(got, row)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"cotecine:208:true:Pierre Brasseur (Vitry-le-François):https://www.cine-vitry.fr/:463842",
		"ticketingcine:EMS1103:true:L'Étoile (Carantec):https://www.cinema-etoile-carantec.com/:85902",
		"webedia:C0134:true:L'Archipel (Paris):https://www.larchipel.net/:1392",
		"webedia:P0927:false:Laetitia (Ajaccio):https://www.cinema-ajaccio.fr/:13693",
		"webedia:P6865:false:La Bobine (Bréal-sous-Montfort):https://www.cinelabobine35.fr/:71942",
		"webedia:W2000:true:Operator label:https://www.cinema-ajaccio.fr/:13686",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("sources=\n%s", strings.Join(got, "\n"))
	}
}

// Migration 110 drops the TicketingCiné copy of a Cinéode cinema and takes its
// recorded sessions out of the statistics once, leaving other cinemas alone.
func TestMontmirailDuplicateSourceMigrationIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	pool, _ := newMigrationTestPool(t, ctx, "sync_sources_montmirail_")
	if err := RunMigrationsThrough(ctx, pool, 109); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`UPDATE sync_sources SET enabled = true WHERE provider = 'ticketingcine' AND source_key IN ('EMS0791', 'EMS0963')`,
		`INSERT INTO public_movies (identity_anchor_provider, identity_anchor_source_movie_id, title, runtime_minutes) VALUES ('ticketingcine', '1', 'Film', 100)`,
		`INSERT INTO public_movie_sources (source_provider, source_movie_id, public_movie_id, source_slug, title, runtime_minutes) SELECT 'ticketingcine', '1', id, 'film', 'Film', 100 FROM public_movies`,
		`INSERT INTO screening_history_theaters (provider, id, provider_id, slug, name, address, city, postal_code, city_slug, city_name, passes, last_observed_at)
			SELECT 'ticketingcine', id, split_part(id, '-', 2), id, id, '', 'Ville', '51210', 'ville', 'Ville', '{}', now() FROM unnest(ARRAY['ticketingcine-EMS0791', 'ticketingcine-EMS0963']) id`,
		`INSERT INTO screening_history_showtimes (id, provider, provider_showing_id, theater_id, movie_provider_id, service_date, start_time, end_time, first_part_duration_minutes, language, provider_version, format, room, booking_url, first_seen_at, last_seen_at, source_generated_at, last_generation)
			SELECT 'ticketingcine-showing-' || provider_id || '-1', 'ticketingcine', provider_id || '-1', id, '1', '2026-12-10', '2026-12-10T20:00:00+01:00', '2026-12-10T22:00:00+01:00', 0, 'VF', 'VF', '2D', '1', 'https://example.test/', now(), now(), now(), 1 FROM screening_history_theaters`,
		`DELETE FROM screening_statistics_pending`,
	} {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatal(statement, err)
		}
	}
	if err := RunMigrations(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var sources, sessions, delta int
	var kept, corrected string
	if err := pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM sync_sources WHERE source_key = 'EMS0791'),
		(SELECT count(*) FROM screening_history_showtimes),
		(SELECT min(theater_id) FROM screening_history_showtimes),
		(SELECT sum(delta) FROM screening_statistics_pending),
		(SELECT min(theater_id) FROM screening_statistics_pending)`).Scan(&sources, &sessions, &kept, &delta, &corrected); err != nil {
		t.Fatal(err)
	}
	if sources != 0 || sessions != 1 || kept != "ticketingcine-EMS0963" || delta != -1 || corrected != "ticketingcine-EMS0791" {
		t.Fatalf("sources=%d sessions=%d kept=%s delta=%d corrected=%s", sources, sessions, kept, delta, corrected)
	}
}

// Migration 117 corrects two seeded addresses in place, keeping the operator's
// enabled state and every other parameter.
func TestOutdatedCinemaAddressesMigrationIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	pool, _ := newMigrationTestPool(t, ctx, "sync_sources_addresses_")
	if err := RunMigrationsThrough(ctx, pool, 116); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE sync_sources SET enabled = true WHERE provider = 'cinedigital' AND source_key = 'villedieucinema'`); err != nil {
		t.Fatal(err)
	}
	if err := RunMigrations(ctx, pool); err != nil {
		t.Fatal(err)
	}
	for _, want := range []struct {
		provider, key, name, params string
		enabled                     bool
	}{
		{"cinedigital", "villedieucinema", "Villedieu Cinéma (Villedieu-les-Poêles-Rouffigny)", `{"name": "Villedieu Cinéma", "address": "14 rue des Costils", "postal_code": "50800", "city": "Villedieu-les-Poêles-Rouffigny"}`, true},
		{"cotecine", "3999", "Marcel Pagnol (Cotignac)", `{"address": "8 rue Saint-Joseph", "postal_code": "83570", "city": "Cotignac", "mode": "ticketing"}`, false},
	} {
		var matches bool
		if err := pool.QueryRow(ctx, `SELECT name = $3 AND params = $4::jsonb AND enabled = $5 FROM sync_sources WHERE provider = $1 AND source_key = $2`, want.provider, want.key, want.name, want.params, want.enabled).Scan(&matches); err != nil || !matches {
			t.Fatalf("source %s:%s matches=%t err=%v", want.provider, want.key, matches, err)
		}
	}
}

// Migration 128 makes the connector read the programme page of Le Grand Rex,
// keeping its enabled state and every other parameter.
func TestGrandRexProgrammePageMigrationIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	pool, _ := newMigrationTestPool(t, ctx, "sync_sources_grand_rex_")
	if err := RunMigrationsThrough(ctx, pool, 127); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE sync_sources SET enabled = true WHERE provider = 'cotecine' AND source_key = '577'`); err != nil {
		t.Fatal(err)
	}
	if err := RunMigrations(ctx, pool); err != nil {
		t.Fatal(err)
	}
	const params = `{"address": "1 boulevard Poissonnière", "postal_code": "75002", "city": "Paris", "mode": "ticketing", "excluded_films": ["529536", "608494", "117574"], "programme_page": true}`
	var matches bool
	var pages int
	if err := pool.QueryRow(ctx, `SELECT bool_or(source_key = '577' AND params = $1::jsonb AND enabled), count(*) FILTER (WHERE params ? 'programme_page') FROM sync_sources WHERE provider = 'cotecine'`, params).Scan(&matches, &pages); err != nil || !matches || pages != 1 {
		t.Fatalf("matches=%t pages=%d err=%v", matches, pages, err)
	}
}

// Migration 134 moves Café des Images from SCARE to Cotecine with its enabled
// state, the accounts that chose it and its coming sessions.
func TestCafeDesImagesMigrationIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	pool, _ := newMigrationTestPool(t, ctx, "sync_sources_cafe_")
	if err := RunMigrationsThrough(ctx, pool, 133); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`UPDATE sync_sources SET enabled = true WHERE provider = 'scare' AND source_key = '1854'`,
		`INSERT INTO accounts (email, created_at, pending_kind) SELECT 'fixture' || n || '@example.test', now(), 'email' FROM generate_series(1, 2) n`,
		`INSERT INTO account_theater_preferences (account_id, revision, theater_ids) VALUES (1, 4, ARRAY['scare-1854', 'ugc-1']), (2, 7, ARRAY['ugc-2', 'ugc-1'])`,
		`INSERT INTO account_activity_hidden_theaters (account_id, revision, theater_ids) VALUES (1, 2, ARRAY['scare-1854'])`,
		`INSERT INTO account_notification_rules (account_id, kind, theater_scope, theater_ids, include_returns, armed_after_event_id, created_at, updated_at) VALUES (1, 'cinema_activity', 'custom', ARRAY['scare-1854', 'ugc-1'], false, 5, now(), now())`,
		`INSERT INTO public_movies (identity_anchor_provider, identity_anchor_source_movie_id, title, runtime_minutes) VALUES ('scare', '1', 'Film', 100)`,
		`INSERT INTO public_movie_sources (source_provider, source_movie_id, public_movie_id, source_slug, title, runtime_minutes) SELECT 'scare', '1', id, 'film', 'Film', 100 FROM public_movies`,
		`INSERT INTO screening_history_theaters (provider, id, provider_id, slug, name, address, city, postal_code, city_slug, city_name, passes, last_observed_at)
			SELECT 'scare', 'scare-' || id, id, 'scare-' || id, id, '', 'Ville', '14200', 'ville', 'Ville', '{}', now() FROM unnest(ARRAY['1854', '1000035']) id`,
		`INSERT INTO screening_history_showtimes (id, provider, provider_showing_id, theater_id, movie_provider_id, service_date, start_time, end_time, first_part_duration_minutes, language, provider_version, format, room, booking_url, first_seen_at, last_seen_at, source_generated_at, last_generation)
			SELECT 'scare-showing-' || provider_id || '-' || days + 9, 'scare', provider_id || '-' || days + 9, id, '1', current_date + days, now() + days * interval '1 day', now() + days * interval '1 day', 0, 'VF', 'VF', '2D', '1', '', now(), now(), now(), 1
			FROM screening_history_theaters, unnest(ARRAY[-5, 5]) days`,
	} {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatal(statement, err)
		}
	}
	if err := RunMigrations(ctx, pool); err != nil {
		t.Fatal(err)
	}
	for name, query := range map[string]string{
		"source": `SELECT count(*) = 1 AND bool_and(provider = 'cotecine' AND source_key = '1904' AND enabled AND params->>'name' = 'Café des Images' AND params->>'mode' = 'ticketing')
			FROM sync_sources WHERE cnc_id = '195741' OR (provider, source_key) = ('scare', '1854')`,
		"selection": `SELECT bool_and(CASE account_id WHEN 1 THEN revision = 5 AND theater_ids = ARRAY['cotecine-1904', 'ugc-1']
			ELSE revision = 7 AND theater_ids = ARRAY['ugc-2', 'ugc-1'] END) FROM account_theater_preferences`,
		"hidden":  `SELECT revision = 3 AND theater_ids = ARRAY['cotecine-1904'] FROM account_activity_hidden_theaters`,
		"rule":    `SELECT theater_ids = ARRAY['cotecine-1904', 'ugc-1'] FROM account_notification_rules`,
		"history": `SELECT count(*) = 4 AND bool_and(withdrawn = (theater_id = 'scare-1854' AND start_time > now())) FROM screening_history_showtimes`,
	} {
		var ok bool
		if err := pool.QueryRow(ctx, query).Scan(&ok); err != nil || !ok {
			t.Errorf("%s ok=%t err=%v", name, ok, err)
		}
	}
}

// Migration 135 moves Le Star to Webedia with its enabled state, the accounts
// that chose it and its coming sessions; the two other cinemas stay disabled.
func TestStarCinesarMigrationIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	pool, _ := newMigrationTestPool(t, ctx, "sync_sources_star_")
	if err := RunMigrationsThrough(ctx, pool, 134); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`UPDATE sync_sources SET enabled = true WHERE provider = 'scare'`,
		`INSERT INTO accounts (email, created_at, pending_kind) VALUES ('fixture@example.test', now(), 'email')`,
		`INSERT INTO account_theater_preferences (account_id, revision, theater_ids) VALUES (1, 4, ARRAY['scare-8368801', 'ugc-1'])`,
		`INSERT INTO account_activity_hidden_theaters (account_id, revision, theater_ids) VALUES (1, 2, ARRAY['scare-8368801'])`,
		`INSERT INTO account_notification_rules (account_id, kind, theater_scope, theater_ids, include_returns, armed_after_event_id, created_at, updated_at) VALUES (1, 'cinema_activity', 'custom', ARRAY['scare-8368801'], false, 5, now(), now())`,
		`INSERT INTO public_movies (identity_anchor_provider, identity_anchor_source_movie_id, title, runtime_minutes) VALUES ('scare', '1', 'Film', 100)`,
		`INSERT INTO public_movie_sources (source_provider, source_movie_id, public_movie_id, source_slug, title, runtime_minutes) SELECT 'scare', '1', id, 'film', 'Film', 100 FROM public_movies`,
		`INSERT INTO screening_history_theaters (provider, id, provider_id, slug, name, address, city, postal_code, city_slug, city_name, passes, last_observed_at)
			VALUES ('scare', 'scare-8368801', '8368801', 'scare-8368801', 'Le Star', '', 'Strasbourg', '67000', 'strasbourg', 'Strasbourg', '{}', now())`,
		`INSERT INTO screening_history_showtimes (id, provider, provider_showing_id, theater_id, movie_provider_id, service_date, start_time, end_time, first_part_duration_minutes, language, provider_version, format, room, booking_url, first_seen_at, last_seen_at, source_generated_at, last_generation)
			SELECT 'scare-showing-' || days + 9, 'scare', days + 9, 'scare-8368801', '1', current_date + days, now() + days * interval '1 day', now() + days * interval '1 day', 0, 'VF', 'VF', '2D', '1', '', now(), now(), now(), 1 FROM unnest(ARRAY[-5, 5]) days`,
	} {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatal(statement, err)
		}
	}
	if err := RunMigrations(ctx, pool); err != nil {
		t.Fatal(err)
	}
	for name, query := range map[string]string{
		"sources": `SELECT string_agg(provider || ':' || source_key || ':' || enabled || ':' || coalesce(params->>'name', ''), ' ' ORDER BY source_key) = 'webedia:P0025:false:Le Star Saint-Exupéry webedia:P0027:true:Le Star webedia:W5740:false:'
			FROM sync_sources WHERE cnc_id IN ('353161', '368801', '369781')`,
		"selection": `SELECT revision = 5 AND theater_ids = ARRAY['ugc-1', 'webedia-P0027'] FROM account_theater_preferences`,
		"hidden":    `SELECT revision = 3 AND theater_ids = ARRAY['webedia-P0027'] FROM account_activity_hidden_theaters`,
		"rule":      `SELECT theater_ids = ARRAY['webedia-P0027'] FROM account_notification_rules`,
		"history":   `SELECT count(*) = 2 AND bool_and(withdrawn = (start_time > now())) FROM screening_history_showtimes`,
	} {
		var ok bool
		if err := pool.QueryRow(ctx, query).Scan(&ok); err != nil || !ok {
			t.Errorf("%s ok=%t err=%v", name, ok, err)
		}
	}
}

// Migration 136 moves Le Luxor to Webedia with its enabled state, the accounts
// that chose it and its sessions from the current day on. It also withdraws the
// sessions of Le Star that Webedia published again.
func TestLuxorMigrationIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	pool, _ := newMigrationTestPool(t, ctx, "sync_sources_luxor_")
	if err := RunMigrationsThrough(ctx, pool, 135); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`UPDATE sync_sources SET enabled = true WHERE provider = 'scare' AND source_key = '4297122'`,
		`INSERT INTO accounts (email, created_at, pending_kind) VALUES ('fixture@example.test', now(), 'email')`,
		`INSERT INTO account_theater_preferences (account_id, revision, theater_ids) VALUES (1, 4, ARRAY['scare-4297122', 'ugc-1'])`,
		`INSERT INTO account_activity_hidden_theaters (account_id, revision, theater_ids) VALUES (1, 2, ARRAY['scare-4297122'])`,
		`INSERT INTO account_notification_rules (account_id, kind, theater_scope, theater_ids, include_returns, armed_after_event_id, created_at, updated_at) VALUES (1, 'cinema_activity', 'custom', ARRAY['scare-4297122'], false, 5, now(), now())`,
		`INSERT INTO public_movies (identity_anchor_provider, identity_anchor_source_movie_id, title, runtime_minutes) VALUES ('scare', '1', 'Film', 100)`,
		`INSERT INTO public_movie_sources (source_provider, source_movie_id, public_movie_id, source_slug, title, runtime_minutes) SELECT provider, '1', id, 'film', 'Film', 100 FROM public_movies, unnest(ARRAY['scare', 'webedia']) provider`,
		`INSERT INTO screening_history_theaters (provider, id, provider_id, slug, name, address, city, postal_code, city_slug, city_name, passes, last_observed_at)
			SELECT provider, provider || '-' || key, key, provider || '-' || key, key, '', 'Ville', '67000', 'ville', 'Ville', '{}', now()
			FROM (VALUES ('scare', '4297122'), ('scare', '8368801'), ('webedia', 'P0027')) v(provider, key)`,
		// Le Luxor: one session yesterday, one just after midnight today, one tomorrow.
		// Le Star: Webedia published again the first of its two sessions of today.
		`INSERT INTO screening_history_showtimes (id, provider, provider_showing_id, theater_id, movie_provider_id, service_date, start_time, end_time, first_part_duration_minutes, language, provider_version, format, room, booking_url, first_seen_at, last_seen_at, source_generated_at, last_generation)
			SELECT provider || '-showing-' || showing, provider, showing, theater, '1', day, start, start, 0, 'VF', 'VF', '2D', '1', '', now(), now(), now(), 1
			FROM (VALUES ('scare', 'luxor-yesterday', 'scare-4297122', -1, 20), ('scare', 'luxor-today', 'scare-4297122', 0, 0), ('scare', 'luxor-tomorrow', 'scare-4297122', 1, 20),
				('scare', 'star-twice', 'scare-8368801', 0, 10), ('scare', 'star-once', 'scare-8368801', 0, 11), ('webedia', 'star', 'webedia-P0027', 0, 10)) v(provider, showing, theater, days, hour),
			LATERAL (SELECT (now() AT TIME ZONE 'Europe/Paris')::date + days AS day) d,
			LATERAL (SELECT (day + make_interval(hours => hour)) AT TIME ZONE 'Europe/Paris' AS start) s`,
	} {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatal(statement, err)
		}
	}
	if err := RunMigrations(ctx, pool); err != nil {
		t.Fatal(err)
	}
	for name, query := range map[string]string{
		"source": `SELECT count(*) = 1 AND bool_and(provider = 'webedia' AND source_key = 'P1009' AND enabled AND params = '{"name": "Le Luxor"}')
			FROM sync_sources WHERE cnc_id = '297122' OR (provider, source_key) = ('scare', '4297122')`,
		"selection": `SELECT revision = 5 AND theater_ids = ARRAY['ugc-1', 'webedia-P1009'] FROM account_theater_preferences`,
		"hidden":    `SELECT revision = 3 AND theater_ids = ARRAY['webedia-P1009'] FROM account_activity_hidden_theaters`,
		"rule":      `SELECT theater_ids = ARRAY['webedia-P1009'] FROM account_notification_rules`,
		"history":   `SELECT string_agg(provider_showing_id, ' ' ORDER BY provider_showing_id) = 'luxor-today luxor-tomorrow star-twice' FROM screening_history_showtimes WHERE withdrawn`,
	} {
		var ok bool
		if err := pool.QueryRow(ctx, query).Scan(&ok); err != nil || !ok {
			t.Errorf("%s ok=%t err=%v", name, ok, err)
		}
	}
}

// The "Art et Essai" badge is keyed by provider and source key in the frontend:
// a cinema that changes provider without changing its entry loses the badge.
func TestArtEtEssaiSourcesIntegration(t *testing.T) {
	source, err := os.ReadFile("../../../web/app/utils/artEtEssai.ts")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	pool, _ := newMigrationTestPool(t, ctx, "sync_sources_badge_")
	if err := RunMigrations(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var classified []string
	for _, list := range regexp.MustCompile("(?m)^  ([a-z]+): `([^`]*)`").FindAllStringSubmatch(string(source), -1) {
		for _, key := range strings.Fields(list[2]) {
			classified = append(classified, list[1]+"-"+key)
		}
	}
	if len(classified) < 800 {
		t.Fatalf("classified cinemas=%d", len(classified))
	}
	var unknown []string
	if err := pool.QueryRow(ctx, `SELECT coalesce(array_agg(id), '{}') FROM unnest($1::text[]) id WHERE id NOT IN (SELECT provider || '-' || source_key FROM sync_sources)`, classified).Scan(&unknown); err != nil || len(unknown) > 0 {
		t.Fatalf("classified cinemas without a source=%v err=%v", unknown, err)
	}
}

// Migration 121 moves Cineville Lorient out of Vannes and leaves any other
// position, such as a later manual correction, untouched.
func TestCinevilleLorientLocationMigrationIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	for _, test := range []struct {
		name                        string
		latitude, longitude         float64
		wantLatitude, wantLongitude float64
		wantAdvance                 int64
	}{
		{"wrong position", 47.654268, -2.757404, 47.751655, -3.364763, 1},
		{"other position", 47.75, -3.37, 47.75, -3.37, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			pool, _ := newMigrationTestPool(t, ctx, "cineville_lorient_")
			if err := RunMigrationsThrough(ctx, pool, 120); err != nil {
				t.Fatal(err)
			}
			if _, err := pool.Exec(ctx, `INSERT INTO theater_locations (provider, provider_theater_id, latitude, longitude, source, status, updated_at)
				VALUES ('cineville', '693', $1, $2, 'manual', 'manual', now())`, test.latitude, test.longitude); err != nil {
				t.Fatal(err)
			}
			var before, after int64
			if err := pool.QueryRow(ctx, `SELECT version FROM theater_location_state`).Scan(&before); err != nil {
				t.Fatal(err)
			}
			if err := RunMigrations(ctx, pool); err != nil {
				t.Fatal(err)
			}
			var latitude, longitude float64
			if err := pool.QueryRow(ctx, `SELECT l.latitude, l.longitude, s.version FROM theater_locations l CROSS JOIN theater_location_state s WHERE l.provider = 'cineville' AND l.provider_theater_id = '693'`).Scan(&latitude, &longitude, &after); err != nil {
				t.Fatal(err)
			}
			if latitude != test.wantLatitude || longitude != test.wantLongitude || after-before != test.wantAdvance {
				t.Fatalf("location=%v,%v advance=%d", latitude, longitude, after-before)
			}
		})
	}
}

// Migration 125 removes the space from two Véo postal codes and rehashes their
// IGN locations, so the map positions stay valid for the corrected addresses.
func TestVeoPostalCodesMigrationIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	pool, _ := newMigrationTestPool(t, ctx, "veo_postal_codes_")
	if err := RunMigrationsThrough(ctx, pool, 124); err != nil {
		t.Fatal(err)
	}
	cinemas := []struct{ id, address, city, before, after string }{
		{"P6864", "10 Allée du Rouergue", "Colomiers", "31 770", "31770"},
		{"G0699", "6 Place de la Charte des Libertés Communales", "Toulouse", "31 300", "31300"},
		{"P1028", "1 rue Test", "Castelnaudary", "11400", "11400"},
	}
	for _, cinema := range cinemas {
		if _, err := pool.Exec(ctx, `INSERT INTO theaters (generation_id, id, provider, provider_id, slug, name, address, city, postal_code)
			VALUES (1, 'veo-' || $1::text, 'veo', $1, 'veo-' || $1::text, 'Véo', $2, $3, $4)`, cinema.id, cinema.address, cinema.city, cinema.before); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO theater_locations (provider, provider_theater_id, latitude, longitude, source, matched_label, match_score, address_hash, status, updated_at)
			VALUES ('veo', $1, 43.6, 1.33, 'ign', 'Label', 0.9, $2, 'matched', now())`, cinema.id, geocoding.AddressHash(cinema.address, cinema.before, cinema.city)); err != nil {
			t.Fatal(err)
		}
	}
	var before, after int64
	if err := pool.QueryRow(ctx, `SELECT version FROM theater_location_state`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if err := RunMigrations(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT version FROM theater_location_state`).Scan(&after); err != nil || after-before != 1 {
		t.Fatalf("advance=%d err=%v", after-before, err)
	}
	for _, cinema := range cinemas {
		var postalCode, hash string
		if err := pool.QueryRow(ctx, `SELECT t.postal_code, l.address_hash FROM theaters t
			JOIN theater_locations l ON l.provider = t.provider AND l.provider_theater_id = t.provider_id
			WHERE t.provider = 'veo' AND t.provider_id = $1`, cinema.id).Scan(&postalCode, &hash); err != nil {
			t.Fatal(err)
		}
		if postalCode != cinema.after || hash != geocoding.AddressHash(cinema.address, cinema.after, cinema.city) {
			t.Fatalf("%s postal code=%q hash=%s", cinema.id, postalCode, hash)
		}
	}
}

func TestSyncSourcesAdminTogglesIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	pool, _ := newMigrationTestPool(t, ctx, "sync_sources_admin_")
	if err := RunMigrations(ctx, pool); err != nil {
		t.Fatal(err)
	}
	store := syncsource.NewPostgresStore(pool)
	all, err := store.List(ctx)
	if err != nil || len(all) != 134+481+1-1+94+2+67+4+12+24-5+1+8+4+89+151+6+24+2+6+1 || all[0].Provider != schedule.ProviderArinasoft || all[0].Enabled {
		t.Fatalf("list=%d first=%+v err=%v", len(all), all[0], err)
	}
	updated, err := store.SetEnabled(ctx, schedule.ProviderTicketingcine, "EMS0963", true)
	if err != nil || !updated.Enabled || updated.Name == "" || updated.UpdatedAt.Before(all[0].UpdatedAt) {
		t.Fatalf("toggle=%+v err=%v", updated, err)
	}
	if _, err := store.SetEnabled(ctx, schedule.ProviderTicketingcine, "EMS0000", true); !errors.Is(err, syncsource.ErrNotFound) {
		t.Fatalf("missing source err=%v", err)
	}
	if n, err := store.SetAllEnabled(ctx, schedule.ProviderScare, true); err != nil || n != 94+2+1-1-1-1-1 {
		t.Fatalf("provider bulk=%d err=%v", n, err)
	}
	enabled, err := store.Enabled(ctx, schedule.ProviderScare)
	if err != nil || len(enabled) != 94+2+1-1-1-1-1 {
		t.Fatalf("enabled=%d err=%v", len(enabled), err)
	}
	if n, err := store.SetAllEnabled(ctx, "", true); err != nil || n != 134+481+1-1+67+4+12+24-5+1+8+4+89+150+6-1+24+2+6+1+3+1 {
		t.Fatalf("all bulk=%d err=%v", n, err)
	}
	if n, err := store.SetAllEnabled(ctx, "", false); err != nil || n != 134+481+1-1+94+2+67+4+12+24-5+1+8+4+89+151+6+24+2+6+1 {
		t.Fatalf("disable all=%d err=%v", n, err)
	}
}
