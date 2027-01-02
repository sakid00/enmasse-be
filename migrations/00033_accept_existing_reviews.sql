-- +goose Up
UPDATE event_artist_reviews
SET status = 'accepted', updated_at = NOW()
WHERE NOT deleted
  AND status = 'pending'
  AND reviewed_by IS NULL;

-- +goose Down
UPDATE event_artist_reviews
SET status = 'pending', updated_at = NOW()
WHERE NOT deleted
  AND status = 'accepted'
  AND reviewed_by IS NULL;
