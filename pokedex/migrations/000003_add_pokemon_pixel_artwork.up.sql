ALTER TABLE pokemon_sprites
    ADD COLUMN artwork_pixelated  BYTEA,
    ADD COLUMN original_artwork_width  INTEGER,
    ADD COLUMN original_artwork_height INTEGER;
