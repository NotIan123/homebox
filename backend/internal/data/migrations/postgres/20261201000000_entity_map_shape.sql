-- +goose Up
-- Rectangle a location occupies on its parent's floor map (null = not placed)
ALTER TABLE "entities" ADD COLUMN "map_shape" jsonb NULL;

-- +goose Down
ALTER TABLE "entities" DROP COLUMN IF EXISTS "map_shape";
