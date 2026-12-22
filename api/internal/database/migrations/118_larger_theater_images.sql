-- Cinema photos fill headers up to 1356 CSS pixels wide: 1600 pixels were
-- upscaled on high-density screens. Existing photos keep their size.
ALTER TABLE theater_images DROP CONSTRAINT theater_images_presence_check;
ALTER TABLE theater_images ADD CONSTRAINT theater_images_presence_check CHECK (
    (file_key IS NULL AND width IS NULL AND height IS NULL AND size_bytes IS NULL)
    OR
    (file_key IS NOT NULL AND width IS NOT NULL AND height IS NOT NULL AND size_bytes IS NOT NULL
     AND image_revision > 0 AND file_key ~ '^[a-f0-9]{32}\.webp$'
     AND width BETWEEN 1 AND 2720 AND height BETWEEN 1 AND 2720
     AND size_bytes BETWEEN 1 AND 2097152)
);
