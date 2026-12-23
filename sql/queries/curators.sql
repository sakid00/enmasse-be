-- name: ListCurators :many
SELECT
    c.id,
    c.kind,
    c.user_internal_id,
    COALESCE(u.email::text, c.email, '') AS email,
    CASE
        WHEN c.kind = 'internal' THEN ui.first_name
        ELSE COALESCE(c.first_name, '')
    END::text AS first_name,
    CASE
        WHEN c.kind = 'internal' THEN ui.last_name
        ELSE COALESCE(c.last_name, '')
    END::text AS last_name,
    c.participated_events,
    c.invited_at,
    c.created_at,
    c.updated_at
FROM curators c
LEFT JOIN user_internal ui ON ui.id = c.user_internal_id
LEFT JOIN users u ON u.id = ui.user_id
WHERE NOT c.deleted
ORDER BY c.created_at DESC
LIMIT sqlc.arg('page_limit') OFFSET sqlc.arg('page_offset');

-- name: CountCurators :one
SELECT count(*)::bigint FROM curators WHERE NOT deleted;

-- name: GetCurator :one
SELECT
    c.id,
    c.kind,
    c.user_internal_id,
    COALESCE(u.email::text, c.email, '') AS email,
    CASE
        WHEN c.kind = 'internal' THEN ui.first_name
        ELSE COALESCE(c.first_name, '')
    END::text AS first_name,
    CASE
        WHEN c.kind = 'internal' THEN ui.last_name
        ELSE COALESCE(c.last_name, '')
    END::text AS last_name,
    c.participated_events,
    c.invited_at,
    c.created_at,
    c.updated_at
FROM curators c
LEFT JOIN user_internal ui ON ui.id = c.user_internal_id
LEFT JOIN users u ON u.id = ui.user_id
WHERE c.id = $1 AND NOT c.deleted;

-- name: ListEventCurators :many
SELECT
    c.id,
    c.kind,
    c.user_internal_id,
    COALESCE(u.email::text, c.email, '') AS email,
    CASE
        WHEN c.kind = 'internal' THEN ui.first_name
        ELSE COALESCE(c.first_name, '')
    END::text AS first_name,
    CASE
        WHEN c.kind = 'internal' THEN ui.last_name
        ELSE COALESCE(c.last_name, '')
    END::text AS last_name,
    c.participated_events,
    c.invited_at,
    c.created_at,
    c.updated_at
FROM event_curators ec
JOIN curators c ON c.id = ec.curator_id AND NOT c.deleted
LEFT JOIN user_internal ui ON ui.id = c.user_internal_id
LEFT JOIN users u ON u.id = ui.user_id
WHERE ec.event_detail_id = $1 AND NOT ec.deleted
ORDER BY c.created_at ASC;

-- name: CreateCurator :one
INSERT INTO curators (
    kind,
    user_internal_id,
    email,
    first_name,
    last_name,
    participated_events,
    invited_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7
)
RETURNING id;

-- name: UpdateCurator :exec
UPDATE curators
SET
    email = $2,
    first_name = $3,
    last_name = $4,
    participated_events = $5,
    updated_at = NOW()
WHERE id = $1 AND NOT deleted;

-- name: SoftDeleteCurator :exec
UPDATE curators
SET deleted = TRUE, updated_at = NOW()
WHERE id = $1 AND NOT deleted;

-- name: GetInternalCuratorID :one
SELECT id FROM curators
WHERE user_internal_id = $1 AND kind = 'internal' AND NOT deleted;

-- name: CountLiveCuratorIDs :one
SELECT count(*)::bigint
FROM curators
WHERE NOT deleted
  AND id = ANY(sqlc.arg('ids')::uuid[]);

-- name: SoftDeleteEventCuratorsByDetail :exec
UPDATE event_curators
SET deleted = TRUE
WHERE event_detail_id = $1 AND NOT deleted;

-- name: SoftDeleteEventCuratorsByCurator :exec
UPDATE event_curators
SET deleted = TRUE
WHERE curator_id = $1 AND NOT deleted;

-- name: CreateEventCurator :exec
INSERT INTO event_curators (event_detail_id, curator_id)
VALUES ($1, $2);

-- name: EventCuratorLive :one
SELECT id FROM event_curators
WHERE event_detail_id = $1 AND curator_id = $2 AND NOT deleted;

-- name: ListCurationVotes :many
SELECT
    v.id,
    v.curator_id,
    v.application_id,
    c.kind,
    CASE
        WHEN c.kind = 'internal' THEN trim(ui.first_name || ' ' || ui.last_name)
        ELSE trim(COALESCE(c.first_name, '') || ' ' || COALESCE(c.last_name, ''))
    END::text AS curator_name
FROM curation_votes v
JOIN curators c ON c.id = v.curator_id AND NOT c.deleted
LEFT JOIN user_internal ui ON ui.id = c.user_internal_id
WHERE v.event_detail_id = $1 AND NOT v.deleted
ORDER BY v.created_at ASC;

-- name: CountCurationBallots :many
SELECT v.application_id, count(*)::bigint AS ballots
FROM curation_votes v
JOIN curators c ON c.id = v.curator_id AND NOT c.deleted
WHERE v.event_detail_id = $1 AND NOT v.deleted AND c.kind = $2
GROUP BY v.application_id;

-- name: GetCurationVote :one
SELECT id, curator_id, application_id
FROM curation_votes
WHERE event_detail_id = $1
  AND curator_id = $2
  AND application_id = $3
  AND NOT deleted;

-- name: CreateCurationVote :one
INSERT INTO curation_votes (event_detail_id, curator_id, application_id)
VALUES ($1, $2, $3)
RETURNING id, curator_id, application_id;

-- name: SoftDeleteCurationVote :exec
UPDATE curation_votes
SET deleted = TRUE, updated_at = NOW()
WHERE id = $1 AND NOT deleted;

-- name: SoftDeleteCurationVotesByCurator :exec
UPDATE curation_votes
SET deleted = TRUE, updated_at = NOW()
WHERE curator_id = $1 AND NOT deleted;

-- name: SoftDeleteCurationVotesByEventCurator :exec
UPDATE curation_votes
SET deleted = TRUE, updated_at = NOW()
WHERE event_detail_id = $1 AND curator_id = $2 AND NOT deleted;

-- name: GetExternalCuratorByEmail :one
SELECT id, email, first_name, last_name, password_hash
FROM curators
WHERE kind = 'external' AND NOT deleted AND lower(email) = lower($1);

-- name: GetExternalCuratorAuth :one
SELECT id, email, first_name, last_name, password_hash
FROM curators
WHERE id = $1 AND kind = 'external' AND NOT deleted;

-- name: SetCuratorPassword :exec
UPDATE curators
SET password_hash = $2, updated_at = NOW()
WHERE id = $1 AND kind = 'external' AND NOT deleted;

-- name: CountLiveShortlist :one
SELECT count(*)::bigint
FROM curation_shortlist
WHERE event_detail_id = $1 AND NOT deleted;

-- name: ListLiveShortlist :many
SELECT application_id
FROM curation_shortlist
WHERE event_detail_id = $1 AND NOT deleted;

-- name: SoftDeleteShortlist :exec
UPDATE curation_shortlist
SET deleted = TRUE
WHERE event_detail_id = $1 AND NOT deleted;

-- name: CreateShortlistEntry :exec
INSERT INTO curation_shortlist (event_detail_id, application_id)
VALUES ($1, $2);

-- name: UpdateEventPhase :exec
UPDATE event_details
SET phase = $2, phase_steps = $3, updated_at = NOW()
WHERE id = $1 AND NOT deleted;

-- name: ListExternalCuratorEvents :many
SELECT l.id, l.name, d.phase_steps
FROM event_curators ec
JOIN event_details d ON d.id = ec.event_detail_id AND NOT d.deleted
JOIN event_list l ON l.id = d.event_list_id AND NOT l.deleted
WHERE ec.curator_id = $1
  AND NOT ec.deleted
ORDER BY l.name ASC;
