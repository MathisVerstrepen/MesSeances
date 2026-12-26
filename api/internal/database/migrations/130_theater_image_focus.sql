-- Framing point of a cinema photo, in percent of its width and height. Without
-- one, public pages keep their default framing.
ALTER TABLE theater_images ADD COLUMN focus_x smallint, ADD COLUMN focus_y smallint;
ALTER TABLE theater_images ADD CONSTRAINT theater_images_focus_check CHECK (
    (focus_x IS NULL AND focus_y IS NULL)
    OR
    (file_key IS NOT NULL AND focus_x IS NOT NULL AND focus_y IS NOT NULL
     AND focus_x BETWEEN 0 AND 100 AND focus_y BETWEEN 0 AND 100)
);
