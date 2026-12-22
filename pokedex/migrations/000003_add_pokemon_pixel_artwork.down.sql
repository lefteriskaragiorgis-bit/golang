ALTER TABLE pokemon_sprites
    DROP COLUMN IF EXISTS original_artwork_height,
    DROP COLUMN IF EXISTS original_artwork_width,
    DROP COLUMN IF EXISTS artwork_pixelated;
