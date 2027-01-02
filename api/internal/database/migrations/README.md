# Database schema

This document describes the PostgreSQL schema after applying migrations `001_initial.sql` through [137_data_quality_alerts.sql](137_data_quality_alerts.sql). The SQL files are the source of truth. Update this document when adding a migration; this is the resulting schema, not a migration-by-migration changelog or a report of a deployed database.

## Migration execution

[RunMigrations](../postgres.go) embeds only `migrations/*.sql`, orders files by their numeric prefix, and applies pending migrations in one transaction protected by a transaction-scoped advisory lock. Recorded versions and filenames must match a prefix of the embedded history. History validation does not compare SQL checksums. This README is not embedded or executed. The application connection pool uses the `public` search path.

`movieflow_schema_migrations` stores the version, filename, and application timestamp of each applied migration.

Published [062_account_watched.sql](062_account_watched.sql) precedes Véo 063. Databases with that watched history apply only pending migrations; do not renumber published history or edit the existing ledger. A checkout that recorded the incompatible Véo062/watched063 ordering requires separate operator assessment, not an automatic ledger rewrite.

It is created by the Go runner, not by a numbered migration:

| Column | Type | Definition |
| --- | --- | --- |
| `version` | `bigint` | Primary key |
| `name` | `text` | Not null; migration filename |
| `applied_at` | `timestamptz` | Not null; default `now()` |

## Conventions and relationships

- In the column tables below, columns are **not null with no default** unless marked nullable or given a default. Primary keys also imply not null. `identity` means `GENERATED ALWAYS AS IDENTITY`.
- Cinema providers are rows of `providers` (`key text` primary key matching `^[a-z][a-z0-9]{1,31}$`), seeded with `ugc`, `kinepolis`, `pathe`, `cgr`, `megarama`, `cineville`, `mk2`, `cinewest`, `grandecran`, `noecinemas`, `veo`, `majestic`, `cineode`, `cinemovida`, `ocine`, (migration 084) `ticketingcine`, (migration 086) `scare`, (migration 087) `webedia`, (migration 088) `cotecine` and (migration 113) `cinedigital`. Columns documented as "Provider" reference `providers(key)` through a noncascading foreign key, unless a table explicitly allows another value. Adding a provider only requires inserting its key. Provider-specific identity, booking, poster, address, timing and version rules are enforced by the application (`schedule.ValidateDataset`, see `api/internal/schedule/provider_rules.go`), not by SQL. TMDB upcoming ingestion is a scheduler target, not a cinema provider.
- Runtime fields are `integer >= 0`; `0` represents an unknown runtime. The old `smallint`, 600-minute limit, and positive-only checks no longer apply.
- `timestamptz` stores instants; `date` stores calendar/service dates. Schedule metadata fixes the timezone to `Europe/Paris`.
- Primary keys and unique constraints create implicit indexes. Additional indexes are listed separately below. Foreign keys use default `NO ACTION` deletion behavior unless `CASCADE` is specified.
- PostgreSQL `CHECK` accepts both true and SQL null. A check on a nullable column does not itself make that column required. Important cases are noted below.

The generation-scoped schedule consists of `provider_snapshots`, `theaters`, `theater_dates`, `theater_passes`, `movies`, and `showtimes`. Their `generation_id` is a required positive `bigint`. `schedule_snapshot.version` selects the active generation by application convention; there is no generation parent table or foreign key to the snapshot. Multiple generations can coexist, so schedule joins must include `generation_id`.

```text
schedule_snapshot.version .. active generation (logical link)
theaters (generation_id, id)
  <- theater_dates (generation_id, theater_id)
       <- showtimes (generation_id, theater_id, service_date)
  <- theater_passes (generation_id, theater_id) -> passes
movies (generation_id, provider, provider_id)
  <- showtimes (generation_id, provider, movie_provider_id)

public_movies
  <- public_movie_sources
  <- movie_slug_aliases
   <- public_movie_metadata_overrides
    <- tmdb_upcoming_movies
    <- tmdb_catalog_imports
     <- account_watchlist_items -> accounts
     <- account_watched_items -> accounts
  <- public_movies.redirect_to_id
local_movie_groups <-> local_movie_group_members
sync_schedules <- sync_schedule_occurrence_claims
```

Movie matches, metadata cache entries, local group source identities, public catalog source identities, and theater locations persist independently of schedule generations. There are no foreign keys from these source identities to generation-scoped `movies` or `theaters`. `sync_runs.schedule_id` is also not a foreign key.

### Provider identities

Migration 083 replaced the provider-specific identity, booking, poster, slug and showing-shape checks, and their SQL helper functions, with the `providers` registry and generic constraints. The database guarantees:

- provider foreign keys on `theaters`, `movies`, `showtimes`, `provider_snapshots`, `screening_history_providers`, `screening_history_theaters`, `screening_history_showtimes`, `movie_matches`, `local_movie_groups`, `local_movie_group_members`, `public_movies` (identity anchor), `public_movie_sources`, `movie_slug_aliases`, `theater_locations`, `theater_images` and `cinema_activity_coverage`;
- provider source identities (theater IDs, movie and source movie IDs, identity anchors and showing IDs) match `^[A-Za-z0-9_-]+$`, a character set every provider format satisfies; `theater_locations` and `theater_images` keep only their nonblank, bounded ID checks;
- derived identities keep their existing generic checks (`id = provider || '-' || provider_id`, `slug = provider || '-film-' || provider_id`, `id = provider || '-showing-' || provider_showing_id`).

Exact per-provider formats (for example UGC positive decimals, Majestic's seven-site EMS manifest, Véo relay booking links, Cinéode cinema/film/epoch showing bindings or Ociné Boxoffice reservations) are application rules. Snapshots read back from the database are revalidated, so a row edited outside the application is rejected when loaded. `cineville_decimal_valid(text, boolean)` is the only remaining provider helper; trailer candidate checks still use it. The dropped helpers are the `*_identity_valid`, `*_booking_valid`, `*_poster_valid` and `ocine_showing_valid` functions of Cinéode, Ciné-Movida, Cinewest, Grand Ecran, Majestic, MK2, Noé Cinémas, Ociné and Véo, plus `cineode_slug`, `ocine_slug`, `majestic_website`, `veo_relay_decode`, `veo_gueret_relay_valid` and `veo_saint_affrique_relay_valid`.

### `sync_sources`

Cinemas served by a generic platform connector are configured as rows instead of code. Migration 084 creates the table and registers the generic `ticketingcine` provider. Migration 085 seeds 134 TicketingCiné cinemas (`EMSdddd` sites verified against their live programme, with name, website when HTTPS and CNC establishment number), all disabled; existing rows are left untouched. A provider without enabled rows is skipped by sync runs, so seeded cinemas are synchronized only once an operator enables them. Migration 086 registers the `scare` provider (SCARE open programme on datacinesindes.fr) and seeds 94 member cinemas, keyed by the dataset's numeric cinema id, all disabled; cinemas whose programme is served by TicketingCiné are seeded only for `ticketingcine`, so no CNC establishment is seeded for two providers. Migration 087 registers the `webedia` provider (Webedia Movies Pro sites backed by the Boxoffice API) and seeds 67 disabled cinemas, keyed by Boxoffice theater id, with `website` holding the site origin the connector queries; cinemas already seeded by 085 or 086 are left out. Migration 088 registers the `cotecine` provider (Cinegroup sites sold through Cotecine, whose `seances/` page lists the whole programme) and seeds 24 disabled cinemas, keyed by Cinegroup theater id, with `website` holding the site base URL (a sub-path when one site hosts several cinemas) and `params` holding the cinema address as `address`, `postal_code` and `city`; cinemas already seeded by 085 to 087 are left out. Migration 097 seeds 481 more disabled TicketingCiné cinemas, found by enumerating every `EMSdddd` site: each serves a live programme with sessions and is neither published by another provider nor seeded by 085 to 088 (overseas cinemas are left out because the connector reads session times in `Europe/Paris`). Its `cnc_id` comes from the CNC list of active establishments or, for a cinema missing from that list, from the site's schedule id; existing rows are left untouched. Migration 102 moves five cinemas that left Cotecine (their `seances/` page redirects or returns 404): L'Archipel, La Bobine, L'Ellipse and Laetitia to `webedia` and L'Étoile (Carantec) to `ticketingcine` `EMS1103`. Each new row keeps the name, CNC establishment number and `enabled` state of the Cotecine row, which is deleted; a cinema without a Cotecine row is inserted disabled, and an existing row for the new provider is left untouched. Migration 110 deletes `ticketingcine` `EMS0791` (Le Don Camillo, Montmirail), which duplicated the Cinéode cinema `cineode-991`, together with its rows in `screening_history_showtimes`; the statistics counters follow through the delete trigger. Migration 111 seeds 15 more disabled cinemas of Paris and its inner suburbs that the existing connectors serve: 12 for `webedia` (three of them share the `multicine.fr` origin), 2 for `scare` and 1 for `cotecine`; existing rows are left untouched. Migration 112 seeds 8 more disabled `cotecine` cinemas of Paris that publish no `seances/` page: `website` is the base URL of their Cotecine ticketing funnel, `params` adds `mode` (`ticketing`, which makes the connector read the funnel) and, for a funnel that also sells attractions, `excluded_films` (the film ids never requested nor published); existing rows are left untouched. Migration 128 adds `programme_page` (`true`) to the `params` of Le Grand Rex (`577`), whose site also has a `seances/` page: the connector reads it to add rooms and formats to the funnel's sessions. Migration 113 registers the `cinedigital` provider (Ciné Digital / Cine Office ticketing sites) and seeds 4 disabled cinemas of Paris and its inner suburbs, keyed by the host name of their `<key>.cine.boutique` site, with `params` holding the cinema `name`, `address`, `postal_code` and `city`; `cnc_id` is null for Le CiNey, which the CNC list does not have yet. Migration 114 seeds 89 more disabled Ciné Digital cinemas across France, with the same `params`; `cnc_id` is null for L'Escoure (Lacanau). Migration 115 seeds 151 more disabled cinemas that the existing connectors already serve: 97 for `webedia` (several share the origin of their circuit), 27 for `ticketingcine`, 19 for `cotecine` (18 of them in `ticketing` mode), 7 for `cinedigital` and 1 for `scare`; touring stops and cinemas without sessions are left out, and existing rows are left untouched. Migration 117 corrects in place the address of two seeded cinemas, `cinedigital` `villedieucinema` (also renamed Villedieu Cinéma) and `cotecine` `3999` (Cotignac), keeping their key, `enabled` state and other `params`. Migration 120 registers the `notrebilletterie` provider (Forum Sirius ticketing sites of municipal venues) and seeds 6 disabled cinemas, keyed by the host name of their `<key>.notre-billetterie.fr` site, with `params` holding the cinema `name`, `address`, `postal_code`, `city` and the `calendar` code of its film programme (`{season}` stands for the season, such as `2627`), and optionally `hall` (only the sessions of that hall are published, for a venue whose calendar also lists other events) and `film_pages` (`larose` reads versions, runtimes and directors on larose.fr). Migration 122 seeds 24 more disabled cinemas: 6 for `webedia`, 4 for `cotecine` (one of them in `ticketing` mode) and 14 for `cinedigital`, 11 of which share the API host of their operator (the connector reads that host on their site, so `source_key` stays the host name of `<key>.cine.boutique`); `cnc_id` is null for Le Rex (Dieppe), and existing rows are left untouched. Migration 123 registers the `cinemasites` provider (cinemas read on their own website, outside any shared platform) and seeds two disabled cinemas: American Cosmograph (Toulouse) and Le Palace (Martigues). Their `source_key` names the reader of the site in the application, so a new cinema needs code as well as a row, and `params` holds `name`, `address`, `postal_code` and `city`. Migration 124 registers the `arinasoft` provider (ticketing sites made by ArinaSoft) and seeds six disabled cinemas: `website` is the root of the ticketing site, `source_key` a short name for the cinema, and `params` holds the same four fields. Migration 134 moves Café des Images (Hérouville-Saint-Clair) from `scare` `1854`, whose open data is frozen, to `cotecine` `1904` in `ticketing` mode, with its CNC establishment number and `enabled` state; the `scare` row is deleted. Its `params` also hold `name`, which replaces the name given by the funnel. Accounts that chose `scare-1854` (selection, hidden activity, alert rules) now hold `cotecine-1904`, and the coming sessions of `scare-1854` are marked `withdrawn`. Migration 135 seeds CinéSar (Sarrebourg, `webedia` `W5740`, disabled) and moves the two Star cinemas of Strasbourg from `scare` to `webedia`: Le Star (`8368801` to `P0027`) keeps its enabled state, its accounts and has its coming `scare` sessions marked `withdrawn`, as in migration 134; Le Star Saint-Exupéry (`8369781` to `P0025`), closed for renovation until 2027-09-30, is inserted disabled. `webedia` `params` may hold `name`, which replaces the name given by the site. Migration 136 moves Le Luxor (Oloron-Sainte-Marie), whose SCARE times are one hour early, from `scare` `4297122` to `webedia` `P1009` in the same way, except that all its `scare` sessions from the migration day on are marked `withdrawn`: Webedia lists the whole current day again, sessions already started included. It also marks the started sessions of Le Star that migration 135 left counted under both identities. A migration that changes the provider or key of a cinema must also change its entry in `web/app/utils/artEtEssai.ts`; an integration test rejects entries without a seeded source.

Primary key: `(provider, source_key)`. Partial index `sync_sources_enabled_idx` on `(provider, source_key)` where `enabled`.

| Column | Type | Definition |
| --- | --- | --- |
| `provider` | `varchar(32)` | Provider; references `providers` |
| `source_key` | `varchar(128)` | Native cinema identifier, `^[A-Za-z0-9_-]+$` (TicketingCiné: `EMSdddd` site; SCARE: numeric `cineid`; Webedia: Boxoffice theater id; cinema sites: name of the reader; ArinaSoft: short name; validated by the application) |
| `enabled` | `boolean` | Default `false`; only enabled rows are synchronized |
| `name` | `varchar(1024)` | Default empty; operator label without surrounding whitespace |
| `website` | `varchar(2048)` | Nullable; HTTPS URL without credentials, query-only form, whitespace or backslash |
| `cnc_id` | `varchar(32)` | Nullable; CNC establishment identifier, `^[A-Za-z0-9_-]{1,32}$` |
| `params` | `jsonb` | Default `{}`; must be an object; connector-specific settings |
| `created_at`, `updated_at` | `timestamptz` | Default `now()`; `updated_at >= created_at` |

Capitole's current identity is `cinewest-ticketingcine-EMS1378`; migration 060 re-keyed its retired `webediamovies-W8400` references across generation, history, activity, location and image rows without merging relational rows.

Identity columns use `varchar(128)` unless documented otherwise. Derived IDs and slugs must also fit their own 128-character columns.

## Account tables

Accounts are independent of schedule generations, administrator authentication and internal-service identity. The following schema comes from [043_accounts.sql](043_accounts.sql), [044_account_oauth_continuation.sql](044_account_oauth_continuation.sql), [045_account_registration_binding.sql](045_account_registration_binding.sql), [046_account_avatars.sql](046_account_avatars.sql), [047_account_avatar_webp.sql](047_account_avatar_webp.sql), [049_account_theater_preferences.sql](049_account_theater_preferences.sql), [050_account_watchlist.sql](050_account_watchlist.sql), [062_account_watched.sql](062_account_watched.sql), [089_account_notifications.sql](089_account_notifications.sql), [090_account_web_push.sql](090_account_web_push.sql), [091_account_notification_digest.sql](091_account_notification_digest.sql), [092_notification_test_send.sql](092_notification_test_send.sql), [093_movie_directors.sql](093_movie_directors.sql), [094_account_planning.sql](094_account_planning.sql), [095_account_planning_preferences.sql](095_account_planning_preferences.sql), [096_account_planning_alerts.sql](096_account_planning_alerts.sql), [098_account_planning_three_day_view.sql](098_account_planning_three_day_view.sql), [103_account_activity_hidden_theaters.sql](103_account_activity_hidden_theaters.sql), [104_non_film_sessions.sql](104_non_film_sessions.sql), [106_special_page_types.sql](106_special_page_types.sql) and [107_reduced_session_types.sql](107_reduced_session_types.sql), with subsequent preference/tag/follow additions described below. Feature disablement does not prevent migrations. A binary embedding an earlier migration history rejects the newer migration ledger; use a compatible corrective build, not a down migration or ledger edit. Operational requirements are in [accounts documentation](../../../../docs/accounts.md).

| Table | Columns and constraints |
| --- | --- |
| `accounts` | `id bigint identity` PK; normalized ASCII `email text` UNIQUE, 3-254 bytes; nullable `email_verified_at` and `verification_source` (`email`, `google`) present together; `created_at`; nullable `pending_kind` (`email`, `google`); positive `auth_revision bigint` default 1; `authority_event bigint` from sequence. Verification cannot predate creation; absent pending kind requires verified email. Nullable `avatar_path text`; `avatar_source text` default `none`, restricted to `none`, `removed`, `google`, `upload`; nonnegative `avatar_revision bigint` default 0. Sources none/removed require NULL path; google/upload require a path and positive revision. Paths match `^[a-f0-9]{32}\.webp$` and are unique when present; see conversion constraint state below. |
| `account_passwords` | `account_id bigint` PK/FK; bounded `encoded_hash text` with Argon2id v19 prefix; `tentative boolean`; nullable `registration_digest bytea`, exactly 32 bytes when present and permitted only for tentative credentials. Digest binds the original registration browser independently of login sessions; pre-binding pending accounts require a fresh registration attempt. |
| `account_google_identities` | `account_id bigint` PK/FK; fixed Google `issuer text`; case-sensitive `subject text`, 1-255 bytes; nullable `observed_email text`; `observed_email_verified boolean`; UNIQUE issuer/subject. Account contact email remains separate. |
| `account_username_claims` | Exactly `username text COLLATE "C"` PK and nullable UNIQUE `account_id bigint` FK. Username matches `^[a-z][a-z0-9_]{2,29}$`. Account deletion uses SET NULL, leaving username alone permanently reserved. No identity digest or deletion timestamp. |
| `account_sessions` | 32-byte `token_digest bytea` PK; account FK; positive auth revision; `created_at`, `expires_at`, `last_seen_at`; `scope` (`pending_email`, `pending_username`, `complete`). UNIQUE digest/account ownership key. Absolute lifetime at most 720 hours; last-seen within lifetime. Service also enforces 168-hour idle deadline and pending lifetime. |
| `account_tokens` | 32-byte digest PK; account FK/revision; checked purpose (`verification`, `password_reset`, `email_change`, `email_step_up`, `reauth_grant`, `google_reauth`); nullable normalized `target_email`, checked `action`, 32-byte `action_digest`, `session_digest`; created/expiry/nullable consumed times. Expiry at most 24 hours; shorter service-specific limits apply. Action and action digest present together; proof/grant purposes require action/session binding. Email change requires target and email-change action. |
| `account_oauth_flows` | State digest PK; browser digest; nonce; encrypted verifier key ID/12-byte nonce/ciphertext; mode (`login`, `link`, `reauth`); nullable account/session/revision/grant/action bindings; created/expiry times with maximum 10 minutes; nullable `claimed_at` inside lifetime; nullable normalized `target_email` iff email-change action; monotonic `authority_event`. Anonymous login has no account bindings; link/reauth require them; linking also requires Google-link grant. |
| `account_mail_outbox` | Identity ID PK; UNIQUE 32-byte `event_digest`; nullable account/token/revision; checked purpose (migration 091 adds `notification_digest` and migration 092 `notification_test`, both token-less like `security_notification`); encrypted payload key/nonce/ciphertext; state (`pending`, `sent`, `failed`); attempts 0-6; created/expiry/next-attempt; nullable lease expiry/digest and terminal time. Lifetime at most 24 hours. Pending state requires encrypted payload; terminal state requires payload/lease erasure and finish time. |
| `account_mail_suppressions` | 32-byte address-HMAC PK; reason (`permanent_bounce`, `complaint`); created/updated/expiry times. Expiry at most 4320 hours after update. No account FK; remains personal/security data. |
| `account_rate_limits` | Purpose, HMAC key, window start and window seconds form PK; positive count; expiry. Windows 60/900/3600/86400 seconds; retention at most 48 hours from window start. Checked purposes cover login, verification/reset sending, step-up, Google start, token confirmation, username, email change, `avatar_write`, `avatar_import`, `watchlist_write`, `watchlist_search`, `watchlist_import`, `watchlist_release_fetch`, (migration 092) `notification_test` and (migration 093) `director_search`. `notification_test` uses one global HMAC key and a 60-attempt/60-second fixed window across accounts and replicas. |
| `account_theater_preferences` | `account_id bigint` PK/FK to accounts with `ON DELETE CASCADE`; `revision bigint` between 1 and 9,007,199,254,740,991; `theater_ids text[]` validated by `account_theater_ids_valid`. Missing row means never initialized, distinct from an existing row with empty array. No FK to generation-scoped theaters. |
| `account_activity_hidden_theaters` | `account_id bigint` PK/FK to accounts with `ON DELETE CASCADE`; `revision bigint` between 1 and 9,007,199,254,740,991; `theater_ids text[]` validated by `account_theater_ids_valid`. Selected cinemas (`account_theater_preferences`) whose activity the account hides; followed cinemas are the selected ones not listed here. The application keeps it a subset of the selection: deselecting a cinema removes it. No FK to generation-scoped theaters. Missing row reads as revision 0 and an empty list without insertion. Migration 103 replaced `account_theater_follows` (migration 059, a separate list of followed cinemas) with this table: for each follow row, the selected cinemas outside a nonempty follow list became hidden, with the follow revision carried over, and the follow table was dropped. |
| `account_activity_visits` | Composite PK `(account_id, scope)`; `account_id bigint` FK to accounts with `ON DELETE CASCADE`; `scope varchar(136)` is `followed` or `theater:` followed by a canonical cinema ID (1–128 ASCII alphanumeric, underscore or hyphen characters, starting alphanumeric); nonnegative `last_event_id bigint`, with zero representing no previously viewed events. No episode FK, so retention preserves visit history. Authorized visits atomically return the previous marker and advance it monotonically, independently of authentication, follow and preference revisions. Migration 073 seeds no rows. |
| `account_activity_preferences` | `account_id bigint` PK/FK to accounts with `ON DELETE CASCADE`; `manual_reading boolean` default false. An absent row means automatic mode. Migration 080 seeds no rows and preserves existing visit markers. |
| `account_activity_reads` | Composite PK `(account_id,event_id)`; cascading FKs to accounts and `cinema_activity_episodes(id)`; `consulted boolean` overrides the followed-feed visit marker for one activity, allowing both individual consultation and marking an older item as new again. Index on `event_id` supports episode retention deletion. |
| `account_notification_rules` | Composite PK `(account_id, id)`; account FK with `ON DELETE CASCADE`; globally UNIQUE positive `id bigint` identity; `kind` (`cinema_activity`, `watchlist_screening`, `director_screening` since migration 093, `planning_reminder`, `planning_change`, `planning_summary` since migration 096); `theater_scope` (`preferred`, `custom`, and `none` exactly for planning kinds; migration 103 converted `followed` rules to `custom` with the account's follow list, or `preferred` when that list was empty or longer than 64, and removed the value); `theater_ids text[]` default empty, validated by `account_theater_ids_valid` and at most 64 entries, nonempty iff scope is `custom`; `include_returns boolean` default false and only permitted for `cinema_activity`; `enabled boolean` default true; `push boolean` default false (migration 090); `email boolean` default false (migration 091); nonnegative `armed_after_event_id bigint`; `created_at`, `updated_at` (not before creation); nullable positive `director_id bigint` (TMDB person ID) and nonblank `director_name text` of at most 256 characters, both present iff kind is `director_screening` (migration 093); nullable `lead_minutes integer` 5-10080, present iff kind is `planning_reminder` (migration 096). Partial index on `account_id` for enabled rules; partial index on `director_id` where present. The application caps 20 non-director rules (planning rules included) and 50 director rules per account, one director rule per director, one planning change and one planning summary rule, one planning reminder per delay, and never changes a rule's director. No FK to journal events or generation-scoped theaters. |
| `account_notifications` | Composite PK `(account_id, id)`; account FK with `ON DELETE CASCADE`; globally UNIQUE positive identity `id`; nullable `rule_id` with composite FK to `account_notification_rules(account_id, id)` `ON DELETE SET NULL (rule_id)`; `kind` as rules; nullable `public_movie_id` FK to `public_movies` (default no-action), present iff kind is `watchlist_screening` or `director_screening`, where `movie_ids` must equal `ARRAY[public_movie_id]`; nullable `director_id` and `director_name`, constrained as on rules and copied from the rule at delivery so an entry stays labelled after its rule is deleted; one-dimensional non-null `movie_ids bigint[]` with 1-1000 entries; nonempty `theater_ids text[]` validated by `account_theater_ids_valid`; `event_count integer` at least the film count; positive `last_event_id`; `created_at`; nullable `read_at` not before creation. Indexes: `(account_id, id DESC)`; unread `(account_id, rule_id) WHERE read_at IS NULL`; `created_at`; UNIQUE `(account_id, rule_id, public_movie_id) WHERE kind='watchlist_screening'` and the same `WHERE kind='director_screening'`. Event IDs carry no FK, so journal retention never touches the inbox. Since migration 096, kinds also include `planning_reminder`, `planning_change` and `planning_summary`: those entries have empty film and cinema arrays, `last_event_id` 0, a `planning jsonb` object copying the announced showtimes and a `dedupe_key`; journal kinds keep at least one film and one cinema and a positive event ID. Unique partial index `(account_id, rule_id, dedupe_key)` where `dedupe_key` is set. |
| `account_notification_cursor` | Singleton boolean PK (always true); nonnegative `last_event_id bigint`; `updated_at`. Migration 089 inserts the single row at the maximum existing `cinema_activity_episodes.id` (zero when empty). |
| `account_push_subscriptions` | Composite PK `(account_id, id)`; account FK with `ON DELETE CASCADE`; globally UNIQUE positive identity `id`; positive `auth_revision bigint`; globally UNIQUE 32-byte `endpoint_digest bytea` (HMAC of the push endpoint with the address HMAC key); AEAD envelope `payload_key_id`, 12-byte `payload_nonce`, `payload_ciphertext` (17-4096 bytes) sealing endpoint and browser keys; `label text` of 1-64 characters; `created_at`, `updated_at` (not before creation); nullable `last_success_at`; `failure_count integer` 0-100 default 0. The application caps 10 devices per account. |
| `account_push_outbox` | Identity `id` PK; account FK with `ON DELETE CASCADE`; positive `subscription_id bigint` **without** FK; `notification_id` with composite FK to `account_notifications(account_id, id)` `ON DELETE CASCADE`; `attempts` 0-5 default 0; `created_at`; `expires_at` after creation and at most 24 hours later; `next_attempt_at` not before creation; nullable `lease_until`. UNIQUE `(subscription_id, notification_id)`. Indexes: `(next_attempt_at, id)`, `(account_id, notification_id)`, `expires_at`. |
| `account_notification_digests` | `account_id bigint` PK/FK to accounts with `ON DELETE CASCADE`; `frequency` (`off`, `daily`, `weekly`); nonnegative `last_notification_id bigint` default 0; nullable `next_due_at`, null iff frequency is `off`; nullable `last_sent_at`; `updated_at`. Partial index on `next_due_at` where present. Missing row reads as `off`. |
| `account_watchlist_state` | `account_id bigint` PK/FK to accounts with `ON DELETE CASCADE`; `revision bigint` between 1 and 9,007,199,254,740,991; `sort_order text NOT NULL DEFAULT 'added_desc'`, checked against `added_desc`, `added_asc`, `title_asc`, `title_desc`, `release_desc`, `release_asc`, (migration 099) `custom` and (migration 133) `rating_desc`; `custom_order_shared boolean NOT NULL DEFAULT true` (migration 099); `view_mode text NOT NULL DEFAULT 'list'`, checked against `list`, `tags`; nullable `filter_tag_id bigint`, default NULL. Composite `(account_id, filter_tag_id)` FK to `account_watchlist_tags(account_id, id)` with `ON DELETE SET NULL (filter_tag_id)` preserves the account key/state. Missing row reads as revision 0, default sort and list/all films; reads and unchanged mutations never initialize it. |
| `account_watchlist_items` | Composite PK `(account_id, public_movie_id)`; account FK with `ON DELETE CASCADE`; durable `public_movies(id)` FK with default no-action deletion; `added_at timestamptz` default `now()`. No generation-scoped movie FK, slug, title or metadata copy. |
| `account_watchlist_tags` | Composite PK `(account_id, id)`; account FK with `ON DELETE CASCADE`; positive `id bigint GENERATED ALWAYS AS IDENTITY`; nonblank `name text` of 1-40 characters; nonblank `name_key text COLLATE "C"` of 1-120 characters; UNIQUE `(account_id, name_key)`; `color text NOT NULL DEFAULT 'neutral'`, checked against `neutral`, `red`, `amber`, `green`, `teal`, `blue`, `violet`, `rose`. Names, keys and colors are private account data. |
| `account_watchlist_item_positions` | Composite PK `(account_id, public_movie_id, view_mode)`; composite ownership FK to `account_watchlist_items(account_id, public_movie_id)` with `ON DELETE CASCADE`; `view_mode text` checked `list`/`tags`; `position integer` at least 0. One custom-order position per saved durable row and view (migration 099). No generation-scoped FK or copied metadata. |
| `account_watchlist_item_tags` | Composite PK `(account_id, public_movie_id, tag_id)`; composite ownership FKs to `account_watchlist_items(account_id, public_movie_id)` and `account_watchlist_tags(account_id, id)`, both `ON DELETE CASCADE`; lookup index `(account_id, tag_id)`. No generation-scoped FK or copied metadata. |
| `account_watched_state` | `account_id bigint` PK/FK to accounts with `ON DELETE CASCADE`; `revision bigint` between 1 and 9,007,199,254,740,991; `default_visibility text` default `hide`, checked `hide`/`show`; `search_visibility`, `planning_visibility`, `films_visibility`, `upcoming_visibility`, `home_visibility`, `cinema_city_visibility` text default `inherit`, each checked `inherit`/`hide`/`show`; `auto_remove_watchlist boolean` default false. All columns not null. Missing state reads revision 0 and these defaults without insertion. |
| `account_watched_items` | Composite PK `(account_id, public_movie_id)`; account FK with `ON DELETE CASCADE`; durable `public_movies(id)` FK with default no-action deletion; `watched_at timestamptz` default `now()`. Movie lookup index `(public_movie_id)`. No schedule-generation FK, copied metadata or claimed viewing date. |
| `account_planning_items` | Composite PK `(account_id, id)`; account FK with `ON DELETE CASCADE`; globally UNIQUE positive identity `id`; UNIQUE `(account_id, theater_id, showtime_id)`; `theater_id` and `showtime_id` match `^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$`; `provider` and `theater_provider` match the provider key pattern (no FK); copied `theater_slug` (1-256 characters), `theater_name` (1-1024), `city` and `city_slug` (at most 256); nullable positive `public_movie_id` **without** FK; `movie_slug` (1-256), `movie_title` (1-1024), nullable `movie_original_language` (1-16), nonnegative `movie_runtime_minutes integer`; `service_date date`; `start_time`, `end_time` not before start; nullable `estimated_end_time` not before start and nullable nonnegative `estimated_end_ads_minutes`, present together; `language` (at most 16 characters, may be empty), `format` (1-16), `room` (at most 256); nullable `booking_url`, `poster_url`, `backdrop_url` (1-4096 characters); `created_at`. Index `(account_id, start_time)`. The application caps 1,000 rows whose `start_time` is in the future per account; past rows are kept without limit or expiry. |
| `account_planning_preferences` | `account_id bigint` PK/FK to accounts with `ON DELETE CASCADE`; `default_view text` default `semaine`, checked `jour`/`3-jours`/`semaine`/`mois` (`3-jours` since migration 098); `updated_at`. Missing row reads as `semaine` without insertion. |
| `account_display_preferences` | `account_id bigint` PK/FK to accounts with `ON DELETE CASCADE`; `hidden_non_film_categories text[]`, a one-dimensional array without NULLs among `activity`, `talk`, `stage`, `film_lecture` and `surprise` (the page types the account hides everywhere; only `activity` before migration 106); `reduced_non_film_categories text[]`, same rules and no type in common with the hidden ones (kept on each cinema’s own page only, migration 107); `updated_at`. Missing row reads as activities reduced and every other type shown, without insertion; a row is taken as is, so two empty arrays show everything. |
| `account_rating_weights` | Composite PK `(account_id, rating)`; account FK with `ON DELETE CASCADE`; `rating text`, a rating key such as `allocine_press` or `imdb` (`^[a-z][a-z0-9_]{1,63}$`; the application holds the list); `weight text` checked `ignored`/`half`/`double`; `updated_at` (migration 131). A rating without a row counts once. |
| `account_planning_blocks` | Composite PK `(account_id, id)`; account FK with `ON DELETE CASCADE`; globally UNIQUE positive identity `id`; trimmed `label text` of at most 60 characters (empty allowed); `start_minute smallint` 0-1439 and `end_minute smallint` 1-1440, end after start, in Europe/Paris wall-clock minutes; nullable `block_date date`; `weekdays smallint` 0-127 default 0, an ISO weekday bit mask (bit 0 Monday … bit 6 Sunday); exactly one of `block_date` and a nonzero `weekdays` is set; `created_at`, `updated_at` (not before creation). The application caps 50 rows per account. |

Migration 094 creates empty personal planning tables. Adding a planned showtime copies it from the published schedule held in memory (cinema, film, times, version, format, room, booking link and images), so an entry outlives its schedule generation and later deletions; the request names only the cinema and showtime IDs, never the copied values. Adding a showtime already planned refreshes its copy under the same ID. Reads never write: the HTTP layer shows entries still published with their current schedule data and flags those whose cinema publishes the day without them. Blocks mark unavailable hours either on one date or weekly. Migration 096 adds planning alerts to notification rules (kinds `planning_reminder`, `planning_change`, `planning_summary`, scope `none` iff a planning kind, nullable `lead_minutes` 5-10080 iff `planning_reminder`) and to the inbox: nullable `planning jsonb` object and `dedupe_key text` (1-200 characters), both required for planning kinds and forbidden otherwise; planning entries have empty `movie_ids` and `theater_ids`, `last_event_id` 0 and no public film, journal entries keep their previous requirements (at least one film and cinema, positive event ID). Unique partial index `(account_id, rule_id, dedupe_key)` where `dedupe_key` is set makes planning entries once-only. Migration 095 creates empty planning preferences; the planning opens with `default_view` when a link names no view. Migration 098 replaces the `default_view` check to also accept the 3-day view `3-jours`; existing rows are unchanged. Planning writes serialize on the account row and never touch authentication, watchlist or follow revisions; account deletion cascades the three planning tables.

Manual mode suppresses automatic followed-feed visit writes, including requests from stale tabs. Individual read writes require manual mode and an active non-baseline event in a followed cinema. Explicit bulk consultation advances the followed marker monotonically and removes overrides through the supplied event ID; newer events survive. Cinema-specific visit markers remain independent. Account-locked writes serialize mode changes, item toggles and visits. Reading state changes do not modify authentication or follow revisions. Feed reads load only the returned page's overrides; navigation notifications use the same effective consulted state.

All account ownership foreign keys cascade except username claims. Composite session/account and token/account foreign keys prevent cross-account binding; their deletion cascades dependent grants, flows and queued mail. Account-associated outbox rows cascade on deletion. Terminal delivery metadata is detached from account/token authority. Suppressions and quota HMACs have independent bounded retention.

Migration 059 creates empty follow storage without importing selections or backfilling accounts. Follow writes serialize on the account row and compare revisions before no-op detection or capacity checks. Actual membership changes advance the independent revision once; removing the last follow retains an empty positive-revision row. No-op operations succeed at maximum revision; actual changes fail atomically there. The shared theater-ID validator caps membership at 4,096; syntactically valid absent-inventory IDs remain saved. Following never changes selected theaters, watchlists, authentication revisions or public journal data. Account deletion cascades follows without deleting public activity.

The private merged feed projects surviving nonbaseline `cinema_activity_episodes` for the authenticated owner's followed IDs (selected IDs outside `account_activity_hidden_theaters`). Per-theater indexed probes and a materialized global page bound event projection; ordering is `(detected_at DESC, id DESC)`. An owner-HMAC and follow-revision-bound cursor (the sum of the selection and hidden-list revisions) freezes the upper event ID, not changing metadata or supersession state. Follow changes invalidate continuation, including changing back to the previous IDs. Existing retained activity is visible immediately after following; no historical reconstruction, new journal table or notification worker is added.

Migration 089 creates empty rule and inbox tables and seeds the journal cursor, so deployment never converts retained activity into notifications. The API worker advances the cursor monotonically: it reads a bounded batch of journal identities only while holding the schedule snapshot writer lock in shared mode (try-lock, released before any account lock), because every journal insert happens under that lock held exclusively. Delivery then locks the cursor row, rechecks its position, locks matched owner accounts in ID order and writes inbox rows and the new cursor in one transaction. Rules match strictly newer events than their arming position; creating, re-enabling, widening returns or changing cinema scope re-arms at the newest journal ID. Scope `preferred` resolves the current selection row at delivery, hidden cinemas included. Unread `cinema_activity` entries are replaced by a merged entry with a new identity; `watchlist_screening` entries are unique per rule and canonical film. `director_screening` rules match additions and returns of a canonical film whose confirmed TMDB identity has a cache row whose `directors` contain the rule's `director_id`; their entries are also unique per rule and canonical film. Delivery trims each touched account to its newest 200 entries; age retention deletes entries older than 90 days under ordered `SKIP LOCKED` account locks. Rule deletion preserves entries with a NULL rule; account deletion cascades both tables.

Migration 090 adds `push` to existing rules as false and creates empty push tables. Push endpoints and keys never appear in clear in the database: lookup uses an HMAC digest and storage an AEAD envelope bound to that digest. A device belongs to one account; registering an endpoint already owned by another account deletes only that row, never locking the other account. Devices are bound to the authority revision: after revocation (logout-all, password or email change) rows with an older revision are no longer listed, enqueued or delivered, and the push worker purges them in bounded batches; the revocation transaction itself does not touch push tables. Notification delivery enqueues one outbox row per current device for new entries of enabled push rules, bounded to 50 pending rows per account, in the same transaction as the inbox write. Outbox rows hold references only; the payload is rendered at send time and dropped when the entry was read, replaced by a merge, or deleted. The subscription reference intentionally has no FK so device deletion never waits on enqueueing; delivery drops rows whose device disappeared. Leased claims allow at most five attempts with exponential backoff within a 12-hour TTL; permanent push-service rejections (404/410) delete the device, and five consecutive rejected messages also delete it.

Migration 091 adds `email` to existing rules as false, creates empty digest settings and widens the mail outbox purpose check. Enabling a digest records the newest existing inbox ID, so history is never mailed; `next_due_at` is the next 08:00 Europe/Paris slot (Wednesdays for `weekly`). The API worker processes due rows one account transaction at a time, taking the account lock before the shared mail admission lock; it mails at most 20 unread entries of `email` rules newer than `last_notification_id` and at most 8 days old, then advances the marker to the newest inbox ID and schedules the next slot, even when nothing was mailed. Digests are skipped while 2,000 or more messages are pending and are claimed after every due security or credential message; delivery rechecks that the digest is still enabled. One-click unsubscription is authorized by an HMAC token bound to the account ID and current address, so an address change invalidates old links.

Watchlist writes serialize on the account row and compare revisions before no-op detection. Application enforces at most 1,000 stored membership rows per account; SQL does not implement a counting trigger. Reads resolve redirect chains to current canonical movies, collapse duplicates with earliest `added_at`, and sort newest first with canonical-slug tie breaking. Removal deletes all owner rows resolving to the selected canonical identity. Splits follow each saved durable ID without duplication. Reconciliation does not lock or rewrite account rows. No accounts are backfilled by migration 050.

Migration 052 adds the default sort to existing state without changing revisions, membership or addition times; accounts without state remain absent. Membership and sort share one revision. Changing either advances it once, while membership/import writes preserve sort. The preference survives removal of the last item and cascades on account deletion. SQL item ordering remains unchanged; only the browser applies the saved-list preference.

Tag definitions and assignments share that same account lock, revision and `watchlist_write` quota. The service caps definitions at 50 per account and existing membership at 1,000 stored rows, bounding associations at 50,000; no counting trigger is installed. Normalization rejects invalid UTF-8, Unicode controls and line/paragraph separators, collapses Unicode whitespace, NFC-normalizes display text, then computes a Unicode-case-folded NFC key. SQL enforces lengths, nonblank values and owner uniqueness; application enforces normalized input. Migration 053 creates empty tables without backfilling state, altering existing revisions/sort/membership or touching catalog publication.

Saved-item projections union distinct tag IDs across the same resolved durable rows that determine canonical membership and earliest addition time, in one statement. Tag definitions and IDs are returned in numeric-ID order. After account/session authorization and revision comparison, assignments read the canonical film and its saved rows in one statement, then write those exact rows; they do not wait for the catalog writer lock. Assigning an already-present union tag is a no-op; a new assignment attaches once to the earliest `added_at` row with numeric saved-ID ties. Unassigning clears all contributing rows. Splits follow stored associations without fan-out; reconciliation still never touches private rows. Film removal cascades assignments but preserves reusable tags; re-adding starts untagged. Tag deletion preserves films and cascades only assignments. Account deletion cascades all private tag data. A first tag can initialize revision 1 with default sort on an empty list; deleting the last tag does not reset state.

Migration 054 adds neutral color to existing tags without changing names, keys, IDs, assignments, revisions, sort, addition times or absent watchlist state. The default also applies to direct SQL inserts, but the private API requires an explicit exact palette value. Name and color updates are atomic under the same watchlist CAS; only an unchanged normalized name and unchanged color are a no-op. Colors are definition-only data and do not affect canonical assignment resolution or publication.

Migration 099 adds `custom` to the sort check and `custom_order_shared=true` to existing state without changing revisions, sorts or any other column, and creates an empty `account_watchlist_item_positions` table; absent state stays absent. An order save replaces the positions of one view (the list view when the order is shared) for every saved row resolving to each canonical film, saves the sharing flag and selects the custom sort, under the same account lock and shared revision. Positions follow saved durable rows: removal cascades, merges read the smallest contributing position and splits keep each row's own position. Separating the orders from the list view first copies the previous list positions to the tag view; a shared save deletes the tag positions. Account deletion cascades positions through the saved items.

Migration 055 gives existing state `view_mode='list'` and NULL filter without changing revision, sort, membership, addition times, tags/colors/assignments or public data, and does not initialize absent state. View mode and selected owned tag are saved as one pair under the existing account lock and shared revision. Revision comparison precedes owned-tag lookup and no-op detection. Unchanged pairs succeed even at maximum revision; actual changes fail there without mutation. Other mutations preserve the pair. Selected-tag deletion clears only the filter through the FK in the same transaction as assignment deletion and the service's single revision increment; exhausted-revision rollback restores all three. Deleting an unselected tag or removing/unassigning its last film does not reset a surviving selection. Mode, sort and state survive empty lists and last-tag deletion; account deletion cascades private state through its existing account FK, without deleting public movies. No preference trigger, separate revision, backfill job or public API field is added.

Watched membership and preferences share an independent watched revision and the existing account-row lock. The application caps stored rows at 1,000, checks revisions before no-ops/bounds, then reads the canonical film and its saved rows in one statement and writes those exact rows. Watched and watchlist changes do not take the catalog writer lock, which a publication holds for tens of seconds: a concurrent merge applies to the row just saved. Reconciliation locks films with `FOR NO KEY UPDATE`, so it never blocks these foreign keys. Only a TMDB import, which writes the catalog, still waits. Reads resolve aliases/redirects to canonical identities, collapse with earliest `watched_at`, and order time descending/slug ascending; unwatch removes every contributing saved row. Splits follow saved durable IDs without fan-out; catalog reconciliation never rewrites private rows. No-op defaults do not initialize state, positive state survives last removal, and maximum-revision no-ops succeed while actual changes fail atomically.

Migration 062 creates empty watched tables without backfill or changes to existing watchlist/catalog/auth/public clocks. With committed auto-removal enabled, only an actual unwatched-to-watched transition removes watchlist rows and their cascading item-tag assignments. The same transaction fences both resource revisions and advances watchlist revision iff removal occurs; definitions/colors, selected tag, mode, sort and unrelated rows survive. Preference changes/repeated saves never sweep; unwatch never restores membership. Both watched POSTs reuse persisted `watchlist_write` quota. Account deletion cascades both new tables, not public movies. Retain compatible append-only history for recovery; no down migration or deployment is provided.

### `tmdb_french_release_cache`

Migration 051 creates empty reusable TMDB evidence storage, not public publication evidence or an account backfill. It has no foreign keys, account attribution or raw provider responses and survives account deletion. Only currently saved canonical confirmed TMDB identities are eligible for acquisition.

| Column | Type | Definition |
| --- | --- | --- |
| `tmdb_id` | `bigint` | Positive primary key |
| `french_release_date` | `date` | Nullable earliest verified FR type-2/3 date |
| `french_releases` | `jsonb` | Nonnull default `[]`; array of at most 64 normalized `{type,date,note}` rows |
| `verified_at` | `timestamptz` | Nullable; null means no successful observation, not a negative observation |
| `retry_after` | `timestamptz` | Required persistent claim/backoff/freshness deadline |
| `attempt_revision` | `bigint` | Required claim revision between 1 and 9,007,199,254,740,991; conditional finalization fence |

An unverified row must have null date and empty evidence. Application normalizes and validates types 1..6, full calendar dates and notes up to 1,024 Unicode code points, then derives the earliest theatrical date before successful writes. Claims increment revision and reserve 15 minutes; success retains positive evidence for 30 days or valid negative evidence for seven days before refresh. Provider errors preserve previous evidence; 404 backs off 24 hours without creating a negative observation. Saved reads and refresh eligibility select the newest verified observation between this cache and upcoming evidence, with upcoming winning ties. Upcoming positives are valid even before structured assessment; upcoming nulls count only after assessment. A newer negative suppresses an older positive. Cache updates never advance membership, schedule or enrichment revisions or create upcoming membership.

### `tmdb_catalog_imports`

Public import evidence is independent of account lifetime and French theatrical-release evidence. Columns are positive `tmdb_id bigint` primary key, `public_movie_id bigint` FK to durable `public_movies(id)` with default no-action deletion, and required `published_at timestamptz`. No importing account, attribution or private membership data is stored. Application admits only Details explicitly classified `adult=false`, stores validated metadata and reconciles canonical identity in the same transaction as private membership. Imported pages survive watchlist removal and account deletion. Reconciliation retargets this evidence alongside upcoming evidence; metadata refresh enumerates both. Neither evidence nor its timestamp implies provider synchronization or completed upcoming discovery.

`account_theater_ids_valid(text[])` is an immutable strict SQL function enforcing at most 4,096 distinct nonnull IDs, each matching `^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$` under `C` collation. Nonempty arrays must be one-dimensional with lower bound 1; empty arrays are valid. The application stores IDs in canonical ASCII order, uses account-row serialization and revision comparison for concurrent updates, and preserves syntactically valid IDs that are absent from the current schedule. Preference revisions do not change authentication revisions or invalidate sessions. No existing accounts are backfilled by migration 049.

Avatars store only a generated relative filesystem name in PostgreSQL, never image bytes, Base64, original filenames or Google picture URLs. Existing accounts start with source none and no backfill. Removal sets source removed and increments the avatar revision; that intent prevents later Google imports while permitting explicit uploads. Avatar fields disappear with account deletion. Filesystem deletion is post-commit with bounded orphan collection for failures; it is not a database cascade. The partial unique `accounts_avatar_path_idx` also supports collector reference checks. Database and private media directory must be backed up and restored as a paired, quiesced snapshot.

Migration 047 separates source/nullability/revision invariants (`accounts_avatar_check`) from WebP filename validation (`accounts_avatar_webp_check`). Migration [048](048_validate_account_avatar_webp.sql) unconditionally validates the latter, so the final schema has an ordinary enforced, validated CHECK, not a runtime conversion marker. Existing development PNG references are unsupported and cause transactional migration failure without deleting accounts/files or advancing the ledger. No converter or legacy stored-PNG support remains. Preserve 046/047 history and resolve disposable development data only with explicit operator authorization. PNG upload input remains supported and is normalized to WebP; it is distinct from legacy stored PNG files.

`account_authority_events` supplies monotonic sequence values for account revocations and OAuth starts. Runtime uses these values plus account revision and row locks to fence stale callbacks. Sequence values contain no identity. Deletion also invalidates outstanding anonymous login flows, including claimed exchanges whose subjects are not yet known; unrelated in-flight Google logins may require restart, rather than retaining deleted-subject identifiers.

Indexes support pending-account cleanup; sessions by account, absolute expiry and idle time; tokens by account/purpose, session and expiry; OAuth flows by account/session/grant and expiry; outbox readiness, account/token, expiry and terminal retention; suppression/quota expiry. Nullable lookup indexes are partial where appropriate. Username uniqueness remains database-authoritative, independent of embedded application reservations.

## Schedule tables

### Public detail content observations

`public_page_content_state` is a true-only boolean singleton primary key with nullable `observed_at timestamptz`. Migration 061 inserts one uninitialized NULL observation. `public_page_content` has canonical detail `path text` primary key (film, cinema or city/cinemas only, no query/fragment), required 32-byte SHA-256 `fingerprint bytea`, required `present boolean` and nullable `changed_at timestamptz`. No entity/generation foreign keys, triggers or historical date backfill exist. Neither table changes provider, metadata or location publication timestamps.

The sitemap read model serializes repeatable-read observations through the singleton row lock, freezes its UTC clock after locking and commits inventory comparisons and observation state together. First observation baselines existing pages with unknown NULL dates; later changed/new/reappearing paths receive the observation instant. Equal public content preserves dates despite changed bookkeeping revisions. Disappearing paths retain tombstones but never re-enter inventory from storage. Load failures, cancellation and clock regression roll back. A bounded serialization retry takes a fresh database snapshot and clock. Records survive generation pruning and API restart. These are lazy observed-change dates, not historical mutation times; reverted-before-observation changes are not reconstructed. Public hub dates are deliberately not tracked. Deployment requires the additive migration and a compatible binary retaining migration history; there is no down migration or production execution in this implementation task.

### `schedule_snapshot`

Stores the active schedule generation version and its provider, time window, and generation metadata in at most one row.

| Column | Type | Definition |
| --- | --- | --- |
| `singleton` | `boolean` | Primary key; default `true`; must be true |
| `version` | `bigint` | Positive active generation version |
| `schema_version` | `integer` | Must equal `1` |
| `provider` | `varchar(32)` | Matches `^[a-z][a-z0-9]{1,31}$`: a provider or `combined` |
| `scope` | `varchar(32)` | Must equal `all_cinemas` |
| `generated_at` | `timestamptz` | Generation timestamp |
| `timezone` | `varchar(64)` | Must equal `Europe/Paris` |
| `window_from`, `window_through` | `date` | Inclusive schedule window |

Check: `window_through >= window_from`. There is no longer a 14-day maximum window.

### `provider_snapshots`

Stores each provider's snapshot timestamp, coverage window, and schema metadata within a schedule generation.

Primary key: `(generation_id, provider)`.

| Column | Type | Definition |
| --- | --- | --- |
| `generation_id` | `bigint` | Positive generation ID |
| `provider` | `varchar(32)` | Provider; not `combined` |
| `schema_version` | `integer` | Must equal `1` |
| `scope` | `varchar(32)` | Must equal `all_cinemas` |
| `generated_at` | `timestamptz` | Provider snapshot timestamp |
| `timezone` | `varchar(64)` | Must equal `Europe/Paris` |
| `window_from`, `window_through` | `date` | Check: `window_through >= window_from`; no maximum span |

### `theaters`

Stores cinema identities, names, and postal addresses for each schedule generation.

Primary key: `(generation_id, id)`. Unique: `(generation_id, slug)` and `(generation_id, provider, provider_id)`.

| Column | Type | Definition |
| --- | --- | --- |
| `generation_id` | `bigint` | Positive generation ID |
| `id`, `provider_id`, `slug` | `varchar(128)` | `id = provider || '-' || provider_id`; `slug = id`; `provider_id` matches `^[A-Za-z0-9_-]+$` |
| `provider` | `varchar(32)` | Provider; default `ugc` |
| `name` | `varchar(1024)` | Nonblank after trimming |
| `address` | `varchar(2048)` | May be empty; required address fields are application rules |
| `city` | `varchar(256)` | Nonblank after trimming |
| `postal_code` | `varchar(256)` | May be empty; required address fields are application rules |

### `theater_images`

Admin-owned photos persist outside schedule generations. Composite primary key `(provider varchar(32), provider_theater_id varchar(128))` references `providers` and has a nonblank bounded ID. Application validates provider identity and current inventory membership. There is no foreign key to generation-scoped theaters, backfill or publication write.

`image_revision bigint NOT NULL DEFAULT 0` is between 0 and 9,007,199,254,740,991. Nullable `file_key text`, `width integer`, `height integer` and `size_bytes integer` are either all NULL or all present. Presence requires positive revision, a generated `^[a-f0-9]{32}\.webp$` key, dimensions 1-2720 and size 1-2,097,152 bytes (1600 and 1,048,576 before migration 118). Partial unique index `theater_images_file_key_idx` covers nonnull keys and collector reference lookup. No original filename, URL, source metadata or image bytes are stored.

Nullable `focus_x smallint` and `focus_y smallint` (migration 130) hold the framing point chosen for the photo, in percent (0-100) of its width and height, with the meaning of CSS `object-position`. Both are NULL or both present, and only with a photo. NULL keeps the default framing of public pages. Saving a point leaves `image_revision` unchanged; a new photo or a removal clears it.

Revision compare-and-swap and row locking serialize admin mutations; removal retains a tombstone revision. Empty reads/removals create no rows. Publication and temporary inventory absence preserve ownership. Files use a private durable root; metadata and media must be backed up/restored as paired quiesced state. Media writers and collector use transaction-scoped advisory barrier `719423047`, independent of schedule and avatar locks. Reduced copies live beside the photo as `<key>-800.webp` and `<key>-1600.webp`: they are recreated on demand, recorded nowhere in the database, and follow their photo's removal and collection. Filesystem cleanup follows confirmed commits; ambiguous commits leave reference-checked orphans rather than deleting candidates or predecessors.

### `theater_dates`, `passes`, and `theater_passes`

- `theater_dates` stores the service dates included for each cinema in a schedule generation.
- `passes` stores the supported cinema subscription pass codes.
- `theater_passes` stores which subscription passes each cinema accepts within a schedule generation.

| Table | Columns | Keys and relationships |
| --- | --- | --- |
| `theater_dates` | `generation_id bigint`, `theater_id varchar(128)`, `service_date date` | PK `(generation_id, theater_id, service_date)`; FK `(generation_id, theater_id)` to `theaters(generation_id, id)` with `ON DELETE CASCADE` |
| `passes` | `code varchar(256)` | PK `code`; only allowed value is `UGC_ILLIMITE` |
| `theater_passes` | `generation_id bigint`, `theater_id varchar(128)`, `pass_code varchar(256)` | PK `(generation_id, theater_id, pass_code)`; FK to `theaters(generation_id, id)` with `ON DELETE CASCADE`; FK `pass_code` to `passes(code)` with `ON DELETE CASCADE` |

### `movies`

Stores provider-supplied movie identities, titles, runtimes, and source metadata within each schedule generation, separately from the durable public catalog.

Primary key: `(generation_id, provider, provider_id)`. Unique: `(generation_id, slug)`.

| Column | Type | Definition |
| --- | --- | --- |
| `generation_id` | `bigint` | Positive generation ID |
| `provider` | `varchar(32)` | Provider; default `ugc` |
| `provider_id`, `slug` | `varchar(128)` | `slug = provider || '-film-' || provider_id`; `provider_id` matches `^[A-Za-z0-9_-]+$` |
| `title` | `varchar(1024)` | Nonblank after trimming |
| `runtime_minutes` | `integer` | Nonnegative |
| `poster_url` | `varchar(4096)` | Nullable; no URL check here |
| `source_page_url` | `varchar(4096)` | Nullable; captured HTTPS film-page URL without credentials, queries, whitespace, escapes or backslashes, with at most one fragment. Which providers may use fragments (Cineville `/programmes/<route>#<visa>`), hosts, routes and source identity binding are application rules |
| `source_overview` | `varchar(10000)` | Nullable; length at most 10,000 |
| `source_release_date` | `date` | Nullable |
| `source_genres` | `text[]` | Default `'{}'`; at most 32 elements |

### `showtimes`

Stores individual screenings with their cinema, movie, service date, start and end times, language, format, room, and booking URL.

Primary key: `(generation_id, id)`. Unique: `(generation_id, provider, provider_showing_id)`.

| Column | Type | Definition |
| --- | --- | --- |
| `generation_id` | `bigint` | Positive generation ID |
| `id`, `provider_showing_id` | `varchar(128)` | `id = provider || '-showing-' || provider_showing_id`; `provider_showing_id` matches `^[A-Za-z0-9_-]+$` |
| `provider` | `varchar(32)` | Provider; default `ugc` |
| `service_date` | `date` | Service date |
| `theater_id`, `movie_provider_id` | `varchar(128)` | Referenced schedule identities |
| `start_time`, `end_time` | `timestamptz` | `end_time >= start_time`. Equality represents an unknown end. Per-provider end rules (unknown-end providers, runtime-derived ends, Cinewest platforms) are application rules |
| `first_part_duration_minutes` | `integer` | Default `0`; nonnegative. Which providers may publish a nonzero first part is an application rule |
| `language` | `varchar(16)` | Empty, or matches `^[A-Z][A-Z0-9_]{0,15}$` and is not query-only `ALL`, `ORIGINAL` or `VOF`. Silent and unknown-version exceptions (MK2, Cinewest Cine Office, Ociné) are application rules |
| `provider_version` | `varchar(256)` | Nonblank after trimming, or empty together with an empty `language` |
| `format` | `varchar(16)` | `2D`, `3D`, `IMAX`, `DOLBY`, `SCREENX`, `LASER_ULTRA`, `4DX`, `ICE`, or `INFINITY_VISION` |
| `room` | `varchar(256)` | Empty string permitted; provider room requirements are application rules |
| `booking_url` | `varchar(4096)` | Empty or nonblank after trimming; no URL pattern check (booking URLs are validated by the application) |
| `labels` | `text[]` | What the cinema adds to this session: `film_team`, `debate`, `cine_club`, `relaxed` or `cine_concert`, then the chain's house selection such as `ugc_culte`, then `premium_room` for a premium room. One to ten lowercase codes, one-dimensional without NULLs. NULL for an ordinary session. Accepted values, uniqueness and order are application rules (migrations 108 and 109) |

Foreign keys: `(generation_id, provider, movie_provider_id)` references `movies(generation_id, provider, provider_id)`; `(generation_id, theater_id, service_date)` references `theater_dates(generation_id, theater_id, service_date)`. Neither cascades on deletion. The database does not check that the showtime provider matches the referenced theater provider.

## Durable screening history

Migration 039 creates empty tables without importing either surviving schedule generation. Successful provider publications retain their own screenings in the same writer transaction as schedule replacement and public-movie reconciliation. Generation pruning never deletes these tables. Copied providers are not reobserved. Failed publications roll back history, collection state, reconciliation and pruning together.

| Table | Columns and constraints |
| --- | --- |
| `screening_history_providers` | `provider varchar(32)` PK referencing `providers`; nonnull `collection_started_at`, `last_publication_at`, `source_generated_at` timestamptz; nonnull positive `last_generation bigint`; last publication >= collection start. No generation FK. Successful empty publications also start collection. |
| `screening_history_theaters` | Schedule theater scalar columns/types and checks (generic since 083), excluding `generation_id`; PK `id`, unique `(provider,id)`; nonnull `city_slug text`, `city_name varchar(256)`, `passes text[]` (empty or exactly `{UGC_ILLIMITE}`), `last_observed_at timestamptz`. No live-theater FK. |
| `screening_history_showtimes` | Schedule showtime scalar columns/types and checks (generic since 083), excluding `generation_id`; PK `(provider,provider_showing_id,theater_id,service_date)`; nonnull `first_seen_at`, `last_seen_at`, `source_generated_at` timestamptz; nonnull positive `last_generation bigint`; nonnull `withdrawn boolean` default false (migration 116); last seen >= first seen. Durable FKs `(provider,theater_id)` to history theaters and `(provider,movie_provider_id)` to public movie sources, neither cascading. Display `id` is not globally unique. |

The migration uses `LIKE ... INCLUDING CONSTRAINTS` to preserve all 038 scalar/identity checks, not its indexes, defaults or generation-scoped FKs. Migration 083 replaced their provider checks with the same generic checks and provider foreign keys as the live tables; a new provider only needs a `providers` row. Secondary B-tree indexes: history showtimes `(service_date,theater_id)`, `(theater_id,service_date)`, `(provider,movie_provider_id,service_date)`; history theaters `(city_slug,id)`.

Both showtime tables accept the same scalar formats, including `INFINITY_VISION`. Explicit session certification takes priority over other formats during ingestion; existing rows are not reclassified or backfilled.

Both showtime tables explicitly reject the query-only `ORIGINAL` and `VOF` language tokens. Separate validated checks `showtimes_language_vof_check` and `screening_history_showtimes_language_vof_check` exclude `VOF`; existing provider language tokens and silent-screening exceptions remain unchanged. Existing literal `VOF` rows cause migration 042 to fail transactionally without data conversion or backfill. Resolve such data only through a separately approved decision, not by weakening the checks or editing migration history.

Migration 071 adds an incrementally maintained statistics read model. Statement-level transition-table triggers on retained showtimes enqueue signed changes by `(provider,movie_provider_id,theater_id,language,format,service_date,Paris hour)`. Unchanged statistical fields cancel out, including receipt/booking/room-only updates. INSERT/UPDATE/DELETE and TRUNCATE are covered; absent provider screenings remain retained. Since migration 116, only sessions that are not `withdrawn` count. Provider publication changes also advance the pending revision, including successful empty publications.

| Table | Purpose and key |
| --- | --- |
| `screening_statistics_state` | Singleton pending/applied nonnegative bigint revisions (`applied <= pending`), readiness flag, processed timestamp, JSON coverage and `withdrawn_marked` (migration 116). Starts unready. |
| `screening_statistics_pending` | Durable coalesced signed bigint deltas; primary key is the full statistical tuple above. |
| `screening_statistics_hourly` | Nonnegative bigint counts by that tuple; date index for bounded periods. |
| `screening_statistics_daily` | Same dimensions without hour; date index for coverage bounds and daily charts. |
| `screening_statistics_all_time` | Same dimensions with weekday/hour instead of service date; all-time totals, rankings and heatmaps do not scan historical days. |
| `screening_statistics_memberships` | Counts by source film, cinema, raw language and format; supports options, source/theater inventories and exact canonical distinct counts. Additional theater index. |

The API's cancellable background worker initially backfills in its own transaction, never inside migrations or HTTP requests. It locks the statistics state before reading history and rebuilds all summaries from the same snapshot, then discards already represented queued changes. This one-time operation temporarily serializes history publications at the state lock. Subsequent processing locks state, applies only queued counter deltas, removes zero-count memberships/buckets, captures coverage and acknowledges the queue atomically. Failure or cancellation rolls everything back; restart resumes the durable queue. Readers use a repeatable-read snapshot of the last committed revision; cold/unready statistics return unavailable, never incomplete totals. Responses expose `statistics_revision` and `statistics_updated_at`. Preset caches refresh after successful counter processing as well as periodically.

A publication marks a retained session `withdrawn` when it covers the session's theater and service date without listing it, before the session starts: the provider cancelled it or re-issued it under a new ID (CGR re-issued about a quarter of its November 2026 sessions). Publishing the session again clears the mark. Sessions that only disappear once started stay counted, and so do those of a theater and date the publication does not cover. Rows are never deleted. Migration 116 adds the column without scanning history. The history worker then marks older rows once, under the schedule publication lock, from the retained first and last sightings, and sets `withdrawn_marked`. The capture triggers queue these corrections as ordinary deltas, so statistics stay available meanwhile.

Summaries retain source identities and raw classifications, so reads resolve current canonical identities, original language, overrides and current theater metadata without rewriting raw history on merges/splits. Distinct film/cinema counts are computed from memberships/pairs, never summed across days. Integrity reads inspect these retained associations rather than screenings. Raw screenings are read only during initial backfill/rebuild and the one-time withdrawal marking. Summary rows grow with distinct dimensions/date buckets, and daily output still grows with the requested date span; query cost is independent of additional screenings within existing buckets, not constant under unlimited dimension growth.

Receipt timestamps describe successful database publication, not scraping freshness or proof that a screening occurred. Repeated identities preserve first receipt and replace mutable fields; missing identities remain. Latest retained theater metadata applies to all its history. City identities use the same inventory-based Go algorithm as upcoming cities. Films resolve through durable source keys to current canonical public metadata, so merges, splits and overrides can reclassify past counts. Booking URLs stay internal. There is no edit log, bootstrap or reconstruction of pruned data, and a withdrawn session does not tell a cancellation from a re-issue.

Old binaries embedding only 038 reject the newer migration ledger. Rollback requires a compatible corrective build retaining 039 or an explicitly approved consistent restore, not dropping history or deleting migration history. Writers must be updated together to avoid unrecorded publications.

## Cinema activity journal

Migration 056 creates empty tables without reconstructing announcements or coverage. Activity writes share the schedule publication transaction and receipt clock. First publication of each cinema establishes a silent baseline, including retained positive source familiarity. Copied or failed providers write nothing. Omitted cinemas do not advance actual observation metadata.

| Table | Columns and constraints |
| --- | --- |
| `cinema_activity_state` | Durable theater PK/FK; required first baseline `history_started_at`, latest `last_publication_at` (not before baseline) and `source_generated_at`. |
| `cinema_activity_coverage` | PK `(provider,generation,theater_id,service_date)`; provider referencing `providers`, positive generation without live FK; composite durable provider/theater FK; status `complete` or `unknown`, controlled basis `date_response`, `accepted_omission`, `unproven`; source and receipt timestamps. Complete evidence requires the `date_response` basis; which providers and theaters may claim it is an application rule. Index theater/date/source time/receipt/generation descending. |
| `cinema_activity_episodes` | Positive bigint identity PK and theater/ID ownership key; durable theater and immutable source-anchor FKs; kind `baseline`, `added_to_program`, `return_to_program`; immutable receipt, first announced date and detecting generation; mutable conservative observed bounds. Returns require previous end and matching inclusive break bounds of at least 28 dates; other kinds require all three null. Nullable self-FK supersession points only to an older ID. Partial theater/receipt/ID descending index covers surviving public events; partial theater/ID descending index bounds the first-page committed upper ID. |
| `cinema_activity_episode_sources` | PK `(theater_id,episode_id,source_provider,source_movie_id)`; composite episode ownership FK and durable source FK; conservative source date bounds and first/latest receipts. Theater/source/latest-episode index. Superseded links remain retained. |

References are noncascading; no generation pruning, triggers or delivery infrastructure affects the journal. Identity reconciliation conservatively coalesces overlapping source-linked runs without emitting events, changing immutable facts, resurrecting superseded rows or fanning out events on splits. Public reads follow the surviving immutable source anchor to current canonical metadata.

Coverage is not a claim that screenings occurred. A return requires 28 programming-free service dates, each with latest successful acquisition and receipt inside that same Paris cinema day `[03:00,next day 03:00)`. Unknown observations invalidate earlier complete receipts; future observations cannot bridge outages. Unadvertised dates and observed-only providers remain unknown, deliberately suppressing many returns. Historical completeness is always partial after baseline and unknown before it. Deploy all writers together; older binaries reject the newer ledger. Rollback requires a compatible corrective build, not dropping tables or editing migration history.

## Movie enrichment and grouping

### `movie_matches`

Stores each provider movie's TMDB matching decision, confidence score, candidate matches, and evaluation and retry timestamps.

Primary key: `(source_provider, source_movie_id, metadata_provider)`.

| Column | Type | Definition |
| --- | --- | --- |
| `source_provider` | `varchar(32)` | Provider |
| `source_movie_id` | `varchar(128)` | Provider movie identity |
| `metadata_provider` | `varchar(32)` | Must equal `tmdb` |
| `status` | `varchar(32)` | `matched`, `review_required`, `unmatched`, or `rejected` |
| `metadata_movie_id` | `bigint` | Nullable; matched ID is checked as positive |
| `score` | `double precision` | Nullable; between 0 and 1 when present |
| `normalized_source_title` | `varchar(1024)` | Nonblank after trimming |
| `source_runtime_minutes` | `integer` | Nonnegative |
| `candidates` | `jsonb` | Default `'[]'::jsonb`; array of at most five entries |
| `evaluated_at`, `retry_after`, `updated_at` | `timestamptz` | Evaluation, retry, and update timestamps |
| `decision_origin` | `varchar(16)` | Default `automatic`; `automatic` (matcher) or `admin` (approve, correct, reject) |

For `matched`, the check requires a nonnull score and tests `metadata_movie_id > 0`; because that ID is nullable, SQL null can still pass. For every other status, ID and score must both be null. There is no foreign key to `movie_metadata_cache`.

Migration 100 adds `decision_origin`. It marks existing rejections as `admin`, and matched rows whose score is 1 and whose TMDB ID is absent from `candidates` (corrections and manual-ID approvals); earlier approvals of a listed candidate cannot be told apart and stay `automatic`. The matcher keeps the origin when it only refreshes the metadata of an unchanged decision. It re-evaluates an `automatic` match, never an `admin` one, when a same-title TMDB upcoming release it never considered appears, or, for a source without runtime, when the other providers' recently listed sources with a runtime agree on another TMDB ID.

Migration 101 rewrites the `normalized_source_title` of `admin` SCARE decisions whose public source title carries `&rsquo;` or `&#8211;`, the only HTML entities the dataset published before the connector decoded them: it drops the entity's leftover word (`rsquo`, `8211`), which yields the fingerprint of the decoded title, so the matcher keeps these administrator matches and rejections instead of evaluating them again. Automatic decisions keep the old fingerprint, so the matcher evaluates them again with the decoded title. Status, origin and every other column are unchanged.

### `movie_metadata_cache`

Stores cached French-language TMDB movie metadata, artwork, trailer keys, IMDb IDs, Wikidata-resolved Metacritic paths, SensCritique IDs, and cache refresh timestamps.

Primary key: `(provider, provider_movie_id, locale)`.

| Column | Type | Definition |
| --- | --- | --- |
| `provider` | `varchar(32)` | Must equal `tmdb` |
| `provider_movie_id` | `bigint` | Positive |
| `locale` | `varchar(16)` | Must equal `fr-FR` |
| `provider_title`, `localized_title` | `varchar(1024)` | Nonblank after trimming |
| `overview` | `varchar(10000)` | Nullable; length at most 10,000 |
| `release_date` | `date` | Nullable |
| `poster_url` | `varchar(4096)` | Nullable; must start with `https://` |
| `backdrop_url` | `varchar(4096)` | Nullable; restricted TMDB URL, described below |
| `runtime_minutes` | `integer` | Nonnegative |
| `genres` | `text[]` | Default `'{}'`; at most 32 elements |
| `fetched_at`, `refresh_after` | `timestamptz` | Cache timestamps |
| `trailer_vf_youtube_key`, `trailer_vo_youtube_key` | `varchar(11)` | Nullable; each matches `^[A-Za-z0-9_-]{11}$`; must differ if both present |
| `imdb_id` | `varchar(32)` | Nullable; matches `^tt[0-9]{7,30}$` |
| `metacritic_id` | `varchar(255)` | Nullable; exact ASCII `movie/` prefix plus 1-249 lowercase-letter, digit or `!+_()-` slug bytes; total length 7-255 bytes |
| `original_language` | `varchar(2)` | Nullable; matches `^[a-z]{2}$`; TMDB original audio language, independent of the metadata locale |
| `directors` | `jsonb` | Default `'[]'`; validated by `movie_directors_valid`: an array of at most 16 objects with a positive integer `id` (TMDB person ID) and a nonblank `name` of at most 256 characters (migration 093) |
| `spoken_languages` | `text[]` | Default `'{}'`, meaning unknown; at most 32 non-null `^[a-z]{2}$` codes in TMDB order (migration 127) |
| `senscritique_id` | `bigint` | Nullable; positive; SensCritique film page ID (migration 119) |

Cache backdrops must start with `https://image.tmdb.org/t/p/w780/` and have a nonempty suffix that does not start with `/`. The URL cannot contain `%`, `?`, `#`, a backslash, or `..`. This is not the same check as the public catalog backdrop check. The former single `trailer_youtube_key` column was removed in migration 026.

Existing cache and public movie rows start with unknown (`NULL`) original language. Normal TMDB metadata writes and the existing metadata refresh populate it; a successful refresh with unknown language clears the old value. No title, country, locale, or screening-language inference or data backfill is performed. Ordinary cache users retain the existing freshness policy until refresh succeeds.

Directors are the TMDB credits crew members whose job is `Director`, in TMDB order. Migration 093 leaves existing rows with no directors and performs no backfill; normal TMDB metadata writes and the metadata refresh populate them. The schedule loader reads them through the joined row's JSON form, so loading a database that predates 093 yields no directors.

Spoken languages tell a film spoken only in French from the foreign-language co-productions TMDB also files under `fr`. A session a cinema labels VOSTFR is read as VF (shown as VOF) when the film's only spoken language is French, or as VFSTF at CGR, which tags subtitles apart; stored sessions keep the cinema's label. Migration 127 performs no backfill: the metadata refresh fills the column.

Metacritic paths come from the TMDB movie's validated Wikidata association and direct, unambiguous non-deprecated P1712 movie claims. Migration 057 leaves existing cache and public values NULL without network acquisition or backfill. A successful positive observation replaces the cached path; a successful absence clears it. Failed, malformed or ambiguous secondary observations preserve the current cache value while allowing successful TMDB metadata updates. The successful-observation flag is transient, not stored. Cache reads do not count as new observations, and acquisition never occurs during public reads or SQL writes.

SensCritique IDs are owned by the weekly worker of package `senscritique`, never by TMDB metadata writes, which keep them. Migration 119 leaves them NULL; the first run after it fills them. Each successful run replaces or clears the ID of every film it read, and advances the enrichment version when a row changed. The schedule loader reads them through the joined row's JSON form, so loading a database that predates 119 yields none; they are not copied to `public_movies`.

### `senscritique_sync_state`

Singleton row scheduling the SensCritique worker: `singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton)`, `next_run_at timestamptz NOT NULL` and nullable `last_success_at timestamptz`. A replica claims a due run by moving `next_run_at` one hour ahead, so an interrupted run starts again later. Success and a refusal by SensCritique move it seven days ahead, other failures six hours. Migration 119 seeds it as due.

### `movie_ratings`

Ratings published by other sites, one row per film, site and audience (migration 131). Written only by package `ratings`; film pages read them through undocumented routes.

| Column | Type | Definition |
| --- | --- | --- |
| `tmdb_id` | `bigint` | Positive TMDB movie ID; no foreign key |
| `source` | `text` | Site key, `^[a-z][a-z0-9]{1,31}$` (`allocine`, `imdb`, `letterboxd`, `senscritique`, `ugc`); not a cinema provider |
| `kind` | `text` | `press` or `audience` |
| `score` | `numeric(5,2)` | As published, above 0 and at most `scale` |
| `scale` | `smallint` | Best possible score, 5 or 10 today |
| `rating_count` | `integer` | Positive; ratings, or press reviews |
| `breakdown` | `jsonb` | Nullable array: `{outlet, score}` for each press title, or for a public rating the votes for each score, lowest first, as counts or percentages. Its length tells the scores: `scale` values from 1, `scale` + 1 from 0, twice `scale` for half points. A read without this detail keeps the previous one |
| `observed_at` | `timestamptz` | Last successful read |

Primary key: `(tmdb_id, source, kind)`. Films that leave the schedule keep their last ratings.

### `movie_rating_checks`

Last check of each film on each site, which plans the next one. Primary key `(tmdb_id, source)`; `site_id text` is the page kept, `status` is `rated`, `unrated`, `not_found`, `mismatch` (the page is about another film) or `failed` (no usable answer: stored ratings are kept), with `checked_at` and `next_check_at timestamptz NOT NULL`. Films without an identifier on a site have no row.

### `rating_source_state`

One row per site, created by the worker: `source text PRIMARY KEY`, `next_run_at timestamptz NOT NULL` and nullable `last_success_at timestamptz`. A replica claims a due run by moving `next_run_at` 15 minutes ahead and extends that lease each time it saves, so an interrupted run resumes with the films still due.

### `rating_runs`

One row per pass of the worker over a site, for the admin page (migration 132): `id bigint identity` primary key, `source text`, `started_at timestamptz NOT NULL`, nullable `finished_at timestamptz` and `outcome text` (`succeeded`, `blocked`, `mass_loss`, `repeated_failures`, `timeout` or `failed`), both null while the run is open or when it was interrupted. `films integer` counts the films to read; `rated`, `unrated`, `not_found`, `mismatch` and `failed` count those read so far and are saved during the run. The end of a run deletes the runs of its site older than 60 days. Index `(source, started_at DESC, id DESC)`.

### Data quality alerts

Written only by package `dataquality` (migration 137); no other table refers to them.

- `data_quality_alerts` has one row per problem found in the published programme: `id bigint identity` primary key, `check_key`, `topic` (checks of one topic describe the same problem), `theater_id` (no foreign key: the cinema may be gone), `provider` (references `providers`), `theater_name`, `city`, the French `message`, `weight` (showtimes concerned, for the order), `first_detected_at`, `last_detected_at`, nullable `closed_at`, `notify` and nullable `notified_at`. The partial unique index `data_quality_alerts_open_idx` on `(check_key, theater_id) WHERE closed_at IS NULL` allows one open alert per check and cinema; a return after `closed_at` is a new row. Rows closed for 180 days are deleted. Index `data_quality_alerts_topic_idx` on `(topic, theater_id, last_detected_at DESC)`.
- `data_quality_dismissals` hides the alerts of one cinema on one topic: primary key `(topic, theater_id)`, `reason` of 1 to 200 characters, nullable `until date` (last day, in Paris) and `dismissed_at`. An evaluation deletes those past their end, and those without an end whose problem has been gone for 14 days.
- `data_quality_state` is a singleton seeded by the migration: `evaluated_at`, `duration_ms`, `schedule_version` and `undetermined` (cinemas waiting for the next cinema week) of the last evaluation, and `known_checks text[]`, the checks that have covered every cinema once. What a check finds before that notifies nobody.

### `movie_enrichment_state` and `theater_location_state`

- `movie_enrichment_state` stores the current version counter for movie enrichment data.
- `theater_location_state` stores the current version counter for theater location data.

Each is an independent singleton version counter with the same definition: `singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton)` and `version bigint NOT NULL CHECK (version >= 0)`. Their migrations seed `(true, 0)`. The constraint permits at most one row; it does not prevent deleting that row.

### `local_movie_groups` and `local_movie_group_members`

- `local_movie_groups` stores local movie group identities and the primary provider movie selected for each group.
- `local_movie_group_members` stores the provider movie identities belonging to each local movie group.

| Table | Columns | Keys and relationships |
| --- | --- | --- |
| `local_movie_groups` | `id bigint identity` (positive), `primary_source_provider varchar(32)`, `primary_source_movie_id varchar(128)` | PK `id`; primary provider references `providers`; source ID matches `^[A-Za-z0-9_-]+$` |
| `local_movie_group_members` | `local_movie_id bigint`, `source_provider varchar(32)`, `source_movie_id varchar(128)` | PK `(local_movie_id, source_provider, source_movie_id)`; unique `(source_provider, source_movie_id)`; FK `local_movie_id` to `local_movie_groups(id)` with `ON DELETE CASCADE` |

The group also has a reverse FK `(id, primary_source_provider, primary_source_movie_id)` to the member primary key. It is `DEFERRABLE INITIALLY DEFERRED`, so the primary source must be a member by transaction commit. Each source movie can belong to only one local group.

## Durable public movie catalog

### `public_movies`

Stores durable public movie identities and their catalog metadata, confirmed TMDB association, and optional redirect to another public movie.

Primary key: `id`. Public identities survive schedule generations and can redirect to another public movie.

| Column | Type | Definition |
| --- | --- | --- |
| `id` | `bigint identity` | Positive |
| `redirect_to_id` | `bigint` | Nullable; FK to `public_movies(id)`; cannot equal `id` |
| `identity_anchor_provider` | `varchar(32)` | Nullable; provider |
| `identity_anchor_source_movie_id` | `varchar(128)` | Nullable; provider movie identity |
| `identity_anchor_tmdb_id` | `bigint` | Nullable; positive TMDB identity anchor |
| `title` | `varchar(1024)` | Nonblank after trimming |
| `runtime_minutes` | `integer` | Nonnegative |
| `poster_url` | `varchar(4096)` | Nullable; must start with `https://` |
| `backdrop_url` | `varchar(4096)` | Nullable; TMDB `https://image.tmdb.org/t/p/w780/` prefix followed by a nonempty suffix containing no `/`, `?`, `#`, or backslash |
| `overview` | `varchar(10000)` | Nullable |
| `release_date` | `date` | Nullable |
| `genres` | `text[]` | Default `'{}'`; validated by `public_movie_genres_valid` |
| `confirmed_tmdb_id` | `bigint` | Nullable; positive when present; no FK |
| `created_at`, `updated_at`, `last_seen_at` | `timestamptz` | Each defaults to `CURRENT_TIMESTAMP` |
| `trailer_vf_youtube_key`, `trailer_vo_youtube_key` | `varchar(11)` | Nullable; YouTube key pattern; must differ if both present; each requires nonnull `confirmed_tmdb_id` |
| `imdb_id` | `varchar(32)` | Nullable; `^tt[0-9]{7,30}$`; requires nonnull `confirmed_tmdb_id` |
| `metacritic_id` | `varchar(255)` | Nullable; same exact ASCII movie-path constraint as the cache; requires nonnull `confirmed_tmdb_id`; cleared with removed or changed TMDB identity, including redirect tombstones |
| `original_language` | `varchar(2)` | Nullable; `^[a-z]{2}$`; requires nonnull `confirmed_tmdb_id`; cleared with removed or changed TMDB identity, including redirect tombstones |
| `non_film_category`, `non_film_kind` | `varchar(16)` | Nullable together (a film). `hidden` with kind `rental`, `closure` or `technical`, or `activity` with kind `game`, `workshop`, `animation`, `exhibition`, `visit` or `meeting` (migration 104), or `talk` with `lecture` or `encounter`, `stage` with `show`, `comedy` or `hypnosis`, `screening` with `film_lecture` or `surprise` (migration 106) |

Exactly one anchor shape is required: both provider/source fields nonnull and TMDB anchor null, or both provider/source fields null and a positive nonnull TMDB anchor. The anchor provider references `providers` and its source ID matches `^[A-Za-z0-9_-]+$`. Partial unique indexes enforce unique confirmed TMDB IDs, source anchors, and TMDB anchors among nonredirected rows only. The self-FK prevents dangling redirects and the check prevents direct self-redirection, but neither prevents longer cycles. Timestamp defaults do not automatically update existing rows.

Public movie reconciliation classifies every page from its source titles (package `nonfilm`) and rewrites `non_film_category`/`non_film_kind` when they change, bumping `updated_at`; a page with a confirmed TMDB movie is always a film. These columns stay the automatic class: an administrator's correction lives in `public_movie_metadata_overrides` (`non_film_overridden`, migration 105) and wins wherever the class is read (snapshot load, the matcher, `schedule.FilmPageSQL` and `schedule.FilmActivityEpisodeSQL`); reconciliation reads it through `to_jsonb` and carries it to the surviving page of a merge like the other overrides. Migration 104 adds the columns without classifying existing rows: the next reconciliation does. Hidden pages (room rentals, closures, box-office entries) never reach the public snapshot; activity, talk and stage pages stay on cinema programmes but leave film listings; screening pages (travel film lectures, surprise films) stay listed with films. Cinema activity reads, activity notifications and history statistics leave out every page that is not listed with films (`schedule.FilmPageSQL`); the unresolved TMDB review queue leaves out every classified page (`schedule.TMDBPageSQL`). Schemas before 104 skip the classification write, so migration tests can still publish.

### `tmdb_upcoming_movies` and `tmdb_upcoming_state`

`tmdb_upcoming_movies` retains verified first French theatrical release evidence independently of provider sources and schedule generations. Withdrawn and out-of-window records remain stored. The general cache/public `release_date` and manual release-date overrides retain their existing semantics; they are not French theatrical evidence.

| Column | Type | Definition |
| --- | --- | --- |
| `tmdb_id` | `bigint` | Primary key; positive |
| `public_movie_id` | `bigint` | FK to `public_movies(id)` |
| `french_release_date` | `date` | Nullable; first verified FR theatrical date |
| `active` | `boolean` | Membership at the last successful import; true requires a nonnull date |
| `verified_at` | `timestamptz` | Last release verification timestamp |
| `french_releases` | `jsonb` | Default `[]`; array of at most 64 normalized FR `{type,date,note}` rows; application validates types 1..6, calendar dates, notes up to 1,024 Unicode code points, canonical ordering and uniqueness |
| `reason_codes` | `text[]` | Default `{}`; at most four nonnull allowlisted codes: `limited_only`, `non_theatrical_before_or_same_day`, `broadcaster_theatrical_note`, `single_screening_note`; application enforces uniqueness and canonical order |
| `assessed_at` | `timestamptz` | Nullable; pending assessment requires empty evidence and reasons |
| `decision` | `text` | Default `unreviewed`; `unreviewed`, `approved`, or `excluded`; never derived from reasons |
| `review_revision` | `bigint` | Default `1`; optimistic per-TMDB-row revision, between 1 and 9,007,199,254,740,991 |

Existing rows begin pending without changing prior eligibility. Complete upcoming syncs reverify all retained IDs and atomically refresh structured evidence, preserving decisions. Revision changes only for changed evidence/date/membership/assessment status or an explicit decision, not timestamp-only refreshes. Decisions lock the same writer transaction and compare expected revision before no-op detection. Reconciliation transfers only the canonical public owner, never the TMDB-keyed review. Exclusion affects the upcoming list and facets only; flags, pending assessment, actual showtimes and durable detail access remain independent.

`tmdb_upcoming_state` stores at most one successful complete publication. Columns are `singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton)`, `completed_at timestamptz`, `window_from date`, and `window_through date`, with ordered bounds. No row is seeded. Absence means no successful import, distinct from a successful empty catalog. Publication and reconciliation advance the existing `movie_enrichment_state.version` atomically; review revisions serve optimistic item editing, not a second publication clock. An application catalog-only snapshot uses schedule revision zero without creating a `schedule_snapshot` row or fabricated showtimes.

### `public_movie_sources`

Stores provider movie identities and source metadata linked to durable public movies, including first-seen and last-seen timestamps.

Primary key: `(source_provider, source_movie_id)`. Each provider movie maps to one public movie.

| Column | Type | Definition |
| --- | --- | --- |
| `source_provider` | `varchar(32)` | Provider |
| `source_movie_id` | `varchar(128)` | Provider movie identity |
| `public_movie_id` | `bigint` | FK to `public_movies(id)` |
| `source_slug` | `varchar(128)` | Nonblank after trimming; not unique |
| `title` | `varchar(1024)` | Nonblank after trimming |
| `runtime_minutes` | `integer` | Nonnegative |
| `poster_url` | `varchar(4096)` | Nullable; must start with `https://` |
| `overview` | `varchar(10000)` | Nullable |
| `release_date` | `date` | Nullable |
| `genres` | `text[]` | Default `'{}'`; validated by `public_movie_genres_valid` |
| `first_seen_at`, `last_seen_at` | `timestamptz` | Each defaults to `CURRENT_TIMESTAMP` |

A source that stops publishing its poster, overview, release date or genres keeps the stored value. Migration 126 removes the genre `null`, a missing genre that the first SCARE syncs stored as text, from `public_movie_sources` and `public_movies`; the next reconciliation gives those pages the genres of their other sources, if any.

### `movie_slug_aliases`

Stores source, local, and TMDB slug aliases that resolve to durable public movie identities.

| Column | Type | Definition |
| --- | --- | --- |
| `slug` | `varchar(128)` | Primary key; nonblank; cannot match canonical slug pattern `^film-[1-9][0-9]*$` |
| `public_movie_id` | `bigint` | FK to `public_movies(id)` |
| `alias_kind` | `varchar(16)` | `source`, `local`, or `tmdb` |
| `source_provider` | `varchar(32)` | Nullable; provider for a source alias |
| `source_movie_id` | `varchar(128)` | Nullable; provider movie identity |
| `first_seen_at` | `timestamptz` | Default `CURRENT_TIMESTAMP` |
| `retargeted_at` | `timestamptz` | Nullable |

For `local` and `tmdb`, both source fields must be null. For `source`, the check requires a nonnull source movie ID; `source_provider` references `providers` and a nonnull provider requires a source ID matching `^[A-Za-z0-9_-]+$`. Canonical `<provider>-film-<id>` alias slugs are application rules. No FK links these fields to `public_movie_sources`.

### `public_movie_metadata_overrides`

Stores manually overridden public movie metadata values and per-field flags distinguishing an override from an inherited value.

One optional override row per public movie. `public_movie_id bigint` is the primary key and references `public_movies(id)` with `ON DELETE CASCADE`.

Each value below is nullable and has a companion `<column>_overridden boolean NOT NULL DEFAULT false` column:

| Value column | Type | Validation when overridden |
| --- | --- | --- |
| `title` | `varchar(1024)` | Must be nonnull and nonblank |
| `runtime_minutes` | `integer` | Must be nonnull and nonnegative |
| `release_date` | `date` | Null permitted to explicitly clear the value |
| `genres` | `text[]` | Must be nonnull; validated by `public_movie_metadata_override_genres_valid` |
| `overview` | `varchar(10000)` | Null permitted |
| `poster_url`, `backdrop_url` | `varchar(4096)` | Null permitted; otherwise match `^https://[^[:space:]/?#]+([/?#][^[:space:]]*)?$` |
| `trailer_vf_youtube_key`, `trailer_vo_youtube_key` | `varchar(11)` | Null permitted; otherwise match `^[A-Za-z0-9_-]{11}$` |
| `non_film_category`, `non_film_kind` (one flag, `non_film_overridden`; migration 105) | `varchar(16)` | Both null forces a film; otherwise the same class pairs as `public_movies` |

At least one override flag must be true. Every inactive value must be null. Both trailer values must differ when present. Unlike base public movie trailer fields, override trailers have no confirmed-TMDB requirement; override backdrop URLs are not restricted to TMDB. There is no IMDb override column or timestamp column.

### Genre validation functions

`public_movie_genres_valid(text[])` and `public_movie_metadata_override_genres_valid(text[])` are separate SQL functions, both `IMMUTABLE` and `STRICT`. They allow at most 32 elements, each nonnull, nonblank after trimming, and at most 256 characters long. Empty arrays are valid. The override migration defines its own helper independently. These stronger per-element checks do not apply to `movies.source_genres` or `movie_metadata_cache.genres`.

## Theater locations and geocoding

### `theater_locations`

Stores resolved cinema coordinates, geocoding status and match evidence, manual locations, and optional ambiguous-match candidates.

Primary key: `(provider, provider_theater_id)`. No FK to generation-scoped theaters.

| Column | Type | Definition |
| --- | --- | --- |
| `provider` | `varchar(32)` | Provider |
| `provider_theater_id` | `varchar(128)` | Nonblank after trimming |
| `latitude`, `longitude` | `double precision` | Nullable coordinate pair; latitude in `[-90, 90]`, longitude in `[-180, 180]` |
| `source` | `varchar(32)` | `ign` or `manual`, coupled to status |
| `matched_label` | `text` | Nullable; nonblank when required |
| `match_score` | `double precision` | Nullable; between 0 and 1 when present |
| `address_hash` | `char(64)` | Nullable; `^[a-f0-9]{64}$` when present. For a manual row, the address the position was chosen or confirmed for |
| `status` | `varchar(32)` | `matched`, `ambiguous`, `not_found`, or `manual` |
| `updated_at` | `timestamptz` | Update timestamp |
| `candidate_latitude`, `candidate_longitude` | `double precision` | Nullable pair; same coordinate bounds |
| `candidate_postal_code`, `candidate_city`, `candidate_type` | `text` | Nullable; nonblank if present |
| `manual_origin` | `varchar(16)` | Nullable; manual rows only: `ign` (address found by IGN) or `point` (chosen by a person) |
| `verified_at` | `timestamptz` | Nullable; last time a person chose or confirmed the position; requires coordinates |

- IGN rows use `matched`, `ambiguous`, or `not_found`; manual rows use `manual`.
- Resolved coordinates are present exactly for `matched` or `manual`, and both coordinates are null otherwise.
- `matched` and `ambiguous` require a nonblank `matched_label` and nonnull score; `not_found` and `manual` require both to be null.
- Candidate fields may be populated only for `ambiguous`; none is mandatory even then.
- The IGN hash pattern check does not explicitly require a nonnull hash, so SQL null is accepted.
- The site uses a manual position whatever its hash, and a `matched` one only when its hash is that of the current address.

Migration 129 adds `manual_origin` and `verified_at`, and lets manual rows keep an `address_hash`. Existing manual rows are not changed: their positions stay public, a null hash is never read as a changed address, and the first geocoding check records their current address as reference, without touching `updated_at` or `theater_location_state`.

Migration 121 moves the manual location of the Cinéville cinema of Lorient (`cineville` `693`), saved in Vannes, to Lorient and advances `theater_location_state`. Only that exact wrong position is replaced; the admin could not edit a manual location at the time.

Migration 125 removes the space from the stored postal codes of two Véo cinemas (`veo` `P6864` and `G0699`), replaces the `address_hash` of their IGN locations to match and advances `theater_location_state`. Without the new hash their positions would be ignored, and geocoding runs skipped `matched` rows at the time. Any other hash is left untouched.

### `theater_geocoding_runs`

Stores geocoding execution history with run states, start and finish timestamps, result summaries, and bounded error codes.

| Column | Type | Definition |
| --- | --- | --- |
| `id` | `bigint identity` | Primary key |
| `state` | `text` | `running`, `succeeded`, or `failed` |
| `started_at` | `timestamptz` | Start timestamp |
| `finished_at` | `timestamptz` | Nullable |
| `summary` | `jsonb` | Nullable; object when present in a terminal state |
| `error_code` | `text` | Nullable; `run_failed`, `canceled`, or `internal_failure` |

Running rows require null finish, summary, and error fields. Succeeded rows require a finish timestamp, no error, and test `jsonb_typeof(summary) = 'object'` (SQL null also passes). Failed rows require a finish timestamp and error code, with an optional object summary. A partial unique index permits at most one running geocoding run.

## Synchronization scheduling and history

### `sync_schedules`

Stores configurable daily, weekly, or cron schedules for provider synchronization, TMDB metadata refresh, and TMDB upcoming import tasks.

Multiple schedules may share a target; `target` is not unique. The former `provider` primary key was replaced in migration 029.

| Column | Type | Definition |
| --- | --- | --- |
| `id` | `bigint identity` | Primary key |
| `target` | `text` | Matches `^[a-z][a-z0-9_]{1,63}$`; the application accepts providers, `tmdb_metadata_refresh` and `tmdb_upcoming_movies` |
| `revision` | `bigint` | Default `1`; positive |
| `enabled` | `boolean` | Whether the schedule is enabled |
| `schedule_kind` | `text` | `daily`, `weekly`, or `cron` |
| `local_time` | `text` | Nullable; daily/weekly require 24-hour `HH:MM` |
| `weekdays` | `text[]` | Nullable; weekly requires a nonempty array contained in `{mon,tue,wed,thu,fri,sat,sun}` |
| `cron_expression` | `varchar(255)` | Nullable; cron requires a nonblank expression |
| `updated_at` | `timestamptz` | Default `now()` |

Daily schedules require null weekdays and cron expression. Weekly schedules require null cron expression. Cron schedules require null local time and weekdays. SQL does not parse cron syntax or require distinct weekdays. There is no stored timezone column.

### `sync_schedule_occurrence_claims`

Stores one claimed execution occurrence per schedule, identified by schedule revision and scheduled timestamp.

| Column | Type | Definition |
| --- | --- | --- |
| `schedule_id` | `bigint` | Primary key; FK to `sync_schedules(id)` with `ON DELETE CASCADE` |
| `schedule_revision` | `bigint` | Positive |
| `scheduled_for` | `timestamptz` | Claimed occurrence |
| `updated_at` | `timestamptz` | Default `now()` |

Stores at most one claim row per schedule, not an unbounded occurrence history. The revision is not constrained to equal the current schedule revision.

### `sync_runs`

Stores provider synchronization execution history, including run state, coverage window, provider results, and manual or scheduled trigger details.

| Column | Type | Definition |
| --- | --- | --- |
| `id` | `bigint identity` | Primary key |
| `target` | `text` | Matches `^[a-z][a-z0-9_]{1,63}$`; the application accepts providers and `all` |
| `state` | `text` | `running`, `succeeded`, or `failed` |
| `started_at` | `timestamptz` | Start timestamp |
| `finished_at` | `timestamptz` | Nullable; null exactly when running |
| `window_from`, `window_through` | `date` | Check: `window_through >= window_from` |
| `providers` | `jsonb` | Must be an object; SQL does not validate its internal fields |
| `trigger_source` | `text` | Default `manual`; `manual` or `scheduled` |
| `schedule_id`, `schedule_revision` | `bigint` | Nullable; no FK |
| `scheduled_for` | `timestamptz` | Nullable |
| `schedule_attempt` | `smallint` | Nullable |

Manual runs require all four schedule fields to be null. Scheduled runs require nonnull `scheduled_for` and checks for positive schedule ID/revision and attempt between 0 and 2; SQL null passes those three comparisons. Valid scheduled targets are an application rule.

## Short links

### `short_links`

Stores short shareable codes mapped to relative application URLs, together with their creation timestamps.

| Column | Type | Definition |
| --- | --- | --- |
| `code` | `text` | Primary key; matches `^[A-Za-z0-9_-]{22}$` |
| `target` | `text` | Nonempty; at most 2,048 bytes; starts with `/` but not `//`; contains no CR or LF |
| `created_at` | `timestamptz` | Default `now()` |

There is no expiration column, target uniqueness constraint, or database TTL. Migration 027 deletes links older than 90 days at migration time and adds a retention index. Similarly, migration 024 deletes terminal sync runs finished at least 30 days earlier and adds an index. These SQL statements do not install recurring cleanup jobs or triggers.

## Additional indexes

All indexes below use PostgreSQL's default B-tree method. Primary-key and unique-constraint indexes described with the tables are additional to this list.

| Index | Table | Columns / expression | Predicate / uniqueness |
| --- | --- | --- | --- |
| `theaters_city_lower_idx` | `theaters` | `generation_id, lower(city)` | Nonunique |
| `theater_dates_service_date_idx` | `theater_dates` | `generation_id, service_date, theater_id` | Nonunique |
| `theater_passes_pass_code_idx` | `theater_passes` | `generation_id, pass_code, theater_id` | Nonunique |
| `showtimes_service_theater_start_idx` | `showtimes` | `generation_id, service_date, theater_id, start_time, id` | Nonunique |
| `showtimes_service_window_idx` | `showtimes` | `generation_id, service_date, start_time, end_time` | Nonunique |
| `showtimes_movie_service_start_idx` | `showtimes` | `generation_id, movie_provider_id, provider, service_date, start_time` | Nonunique |
| `movie_matches_retry_idx` | `movie_matches` | `status, retry_after` | Nonunique |
| `public_movies_active_tmdb_id_key` | `public_movies` | `confirmed_tmdb_id` | Unique where `redirect_to_id IS NULL AND confirmed_tmdb_id IS NOT NULL` |
| `public_movies_anchor_key` | `public_movies` | `identity_anchor_provider, identity_anchor_source_movie_id` | Unique where `redirect_to_id IS NULL` |
| `public_movies_tmdb_anchor_key` | `public_movies` | `identity_anchor_tmdb_id` | Unique where `redirect_to_id IS NULL` |
| `tmdb_upcoming_movies_public_movie_id_idx` | `tmdb_upcoming_movies` | `public_movie_id` | Nonunique |
| `tmdb_catalog_imports_public_movie_id_idx` | `tmdb_catalog_imports` | `public_movie_id` | Nonunique |
| `account_watchlist_items_movie_idx` | `account_watchlist_items` | `public_movie_id` | Nonunique |
| `tmdb_upcoming_movies_release_date_idx` | `tmdb_upcoming_movies` | `french_release_date, public_movie_id` | Nonunique where `active` |
| `public_movie_sources_public_movie_id_idx` | `public_movie_sources` | `public_movie_id` | Nonunique |
| `movie_slug_aliases_public_movie_id_idx` | `movie_slug_aliases` | `public_movie_id` | Nonunique |
| `sync_runs_latest_idx` | `sync_runs` | `started_at DESC, id DESC` | Nonunique |
| `sync_runs_scheduled_occurrence_attempt_idx` | `sync_runs` | `schedule_id, schedule_revision, scheduled_for, schedule_attempt` | Unique where `trigger_source = 'scheduled'` |
| `sync_runs_terminal_retention_idx` | `sync_runs` | `finished_at` | Nonunique where `state IN ('succeeded', 'failed') AND finished_at IS NOT NULL` |
| `theater_geocoding_runs_latest_idx` | `theater_geocoding_runs` | `started_at DESC, id DESC` | Nonunique |
| `theater_geocoding_runs_one_running_idx` | `theater_geocoding_runs` | `(state)` | Unique where `state = 'running'` |
| `short_links_retention_idx` | `short_links` | `created_at` | Nonunique |

The migrations define no views, materialized views, triggers, or custom enum types. Identity sequences support `local_movie_groups.id`, `public_movies.id`, `sync_runs.id`, `theater_geocoding_runs.id`, and `sync_schedules.id`. Temporary `public_movie_backfill_sources` and `public_movie_backfill_map` tables in migration 014 are dropped on commit and are not part of the durable schema.

## Provider trailer fallback

`movie_trailer_candidates` retains normalized evidence independently of schedule generations and TMDB metadata. Its primary key is `(provider, source_movie_id, url)`. Providers are limited to CGR, Cinéville and UGC, with their existing numeric source identity policies (including signed Cinéville visas). Columns are `media_type` (`mp4` or `youtube`), bounded validated public `url`, `available`, `first_seen_at` and `last_seen_at`. Only CGR/UGC AlloCiné MP4 paths and Cinéville canonical YouTube URLs are accepted. No credentials, raw bodies, or tracking parameters are stored. The partial available index covers `(provider, source_movie_id)`.

CGR and Cinéville observations commit in the schedule publication transaction. A valid explicit absence withdraws previous evidence; malformed optional fields are ignored. Candidates have no generation FK and survive unrelated provider publications. Current source mappings determine the owning public movie, so corrections/merges never leave a copied fallback attached to an old identity.

`movie_trailer_eligible_sources` joins current public sources, active public identities and successfully fetched French TMDB metadata. Both TMDB trailer selections must be empty. Either explicit admin trailer override, including null, blocks provider fallback. Candidates resolve deterministically in CGR, Cinéville, UGC order, then latest observation and URL. Existing TMDB/admin fields are never overwritten.

`movie_trailer_lookups` records UGC-only lookup outcomes (`found`, `missing`, `failed`), `checked_at` and `retry_after`, keyed by `(provider, source_movie_id)`. Successful references retry after seven days, confirmed absence after one day, and failures after one hour. A session advisory lease permits one API replica to run a bounded cycle at a time. Lookups require future screenings and no available CGR/Cinéville candidate; eligibility is checked again after fetching. Candidate updates and enrichment-version advancement commit together under the existing schedule/public-movie publication transaction lock, without changing schedule generation. The worker expires evidence unseen for 30 days and advances enrichment revision when doing so. It takes the publication lock only when such evidence exists or a lookup has a result to save, so an idle cycle never waits for a publication. Public reads perform no provider/media requests.

Migration 078 adds only these tables, index and view, without backfilling candidates or creating schedules. Earlier binaries reject its migration ledger; rollback requires a compatible corrective build rather than editing history.

## Precomputed theater technologies

Migration 079 adds `theater_technology_summary`, keyed by `(theater_id,format)`, with a durable FK to `screening_history_theaters(id)`, the eight branded formats (3D, IMAX, Dolby, ScreenX, Laser ULTRA, 4DX, ICE and Infinity Vision), and `latest_advertised_date date`. Ordinary 2D is excluded. The singleton `theater_technology_state` stores a nonnegative `version`, `ready` and nullable `evaluated_on`; ready is equivalent to an initialized evaluation date. Both start empty/unready, without scanning history inside migrations.

The existing history worker builds this summary from committed daily counters, inside the same transaction and lock order as counter updates and queue acknowledgement. It recomputes only theaters in pending changes, rebuilding all on initial setup, statistics rebuild, or a change of Paris calendar date. Evidence covers the inclusive interval from the evaluation date minus 12 calendar months through that date; future retained advertisements are excluded. Corrections/deletions can remove previously inferred technologies. The `(theater_id,service_date)` daily-counter index bounds per-theater reads. The technology revision advances only for changed summary rows or first initialization. Expiry runs even without new syncs. Failures roll back counters, summary, revision and pending acknowledgement together.

Snapshot revision checks include this independent technology version. Snapshot loads read only the small ready summary in their existing repeatable-read transaction. Snapshot construction precomputes current formats and the union of current branded formats and historical technologies. Public requests copy these bounded lists from memory. `available_formats` remains current-programme-only; `technologies` is the separate historical/current union on directory and cinema detail responses. Until the background summary is initialized, current-programme technologies remain available. No raw historical screenings enter application snapshots or public request paths.
