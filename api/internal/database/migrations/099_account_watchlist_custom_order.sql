-- Custom watchlist order. `custom` joins the saved sorts; positions are stored
-- per saved durable row and per view, so removals cascade and merges keep the
-- smallest contributing position. A film without a position was added after
-- the last saved order. With custom_order_shared the tag view reuses the list
-- order and stores no positions of its own.
ALTER TABLE account_watchlist_state DROP CONSTRAINT account_watchlist_state_sort_order_check;
ALTER TABLE account_watchlist_state ADD CONSTRAINT account_watchlist_state_sort_order_check
    CHECK (sort_order IN ('added_desc', 'added_asc', 'title_asc', 'title_desc', 'release_desc', 'release_asc', 'custom'));
ALTER TABLE account_watchlist_state ADD COLUMN custom_order_shared boolean NOT NULL DEFAULT true;

CREATE TABLE account_watchlist_item_positions (
    account_id bigint NOT NULL,
    public_movie_id bigint NOT NULL,
    view_mode text NOT NULL CHECK (view_mode IN ('list', 'tags')),
    position integer NOT NULL CHECK (position >= 0),
    PRIMARY KEY (account_id, public_movie_id, view_mode),
    FOREIGN KEY (account_id, public_movie_id) REFERENCES account_watchlist_items(account_id, public_movie_id) ON DELETE CASCADE
);
