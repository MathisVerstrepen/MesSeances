-- The ratings themselves are read by the website: only the choice is saved.
ALTER TABLE account_watchlist_state DROP CONSTRAINT account_watchlist_state_sort_order_check;
ALTER TABLE account_watchlist_state ADD CONSTRAINT account_watchlist_state_sort_order_check
    CHECK (sort_order IN ('added_desc', 'added_asc', 'title_asc', 'title_desc', 'release_desc', 'release_asc', 'custom', 'rating_desc'));
