-- Le Don Camillo (Montmirail) is a Cinéode cinema (cineode-991) that also sells
-- through TicketingCiné site EMS0791, seeded by migration 097 because Cinéode
-- publishes it without a postal code. Both listed the same sessions, so the
-- cinema appeared twice. Keep Cinéode and drop the TicketingCiné source: the
-- next synchronization removes its cinema. Its recorded sessions all exist
-- under cineode-991; deleting them lets the screening_statistics_delete trigger
-- take them out of the counters once.
DELETE FROM sync_sources
WHERE provider = 'ticketingcine' AND source_key = 'EMS0791';

DELETE FROM screening_history_showtimes
WHERE provider = 'ticketingcine' AND theater_id = 'ticketingcine-EMS0791';
