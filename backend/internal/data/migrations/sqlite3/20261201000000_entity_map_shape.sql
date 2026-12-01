-- +goose Up
-- Rectangle a location occupies on its parent's floor map (null = not placed)
ALTER TABLE entities ADD COLUMN map_shape json;

-- +goose Down
ALTER TABLE entities DROP COLUMN map_shape;
