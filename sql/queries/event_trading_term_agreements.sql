-- name: GetLiveTradingTermAgreement :one
SELECT * FROM event_trading_term_agreements
WHERE event_list_id = $1 AND artist_id = $2 AND NOT deleted;

-- name: CreateTradingTermAgreement :one
INSERT INTO event_trading_term_agreements (
    event_list_id,
    artist_id,
    terms_key
) VALUES (
    $1, $2, $3
)
RETURNING *;

-- name: SoftDeleteTradingTermAgreementsByEvent :exec
UPDATE event_trading_term_agreements
SET deleted = TRUE, updated_at = NOW()
WHERE event_list_id = $1 AND NOT deleted;

-- name: SoftDeleteLiveTradingTermAgreement :exec
UPDATE event_trading_term_agreements
SET deleted = TRUE, updated_at = NOW()
WHERE event_list_id = $1 AND artist_id = $2 AND NOT deleted;

-- name: UpdateEventTradingTerms :one
UPDATE event_details
SET
    trading_terms_key = $2,
    trading_terms_uploaded_at = NOW(),
    updated_at = NOW()
WHERE event_list_id = $1 AND NOT deleted
RETURNING *;
