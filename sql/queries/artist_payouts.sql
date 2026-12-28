-- name: GetLiveArtistPayout :one
SELECT * FROM artist_payouts
WHERE artist_id = $1 AND NOT deleted;

-- name: CreateArtistPayout :one
INSERT INTO artist_payouts (
    artist_id,
    bank_name,
    currency,
    bank_address_ciphertext,
    account_holder_ciphertext,
    account_number_ciphertext,
    swift_code_ciphertext,
    iban_ciphertext,
    routing_number_ciphertext,
    branch_code_ciphertext,
    account_last4,
    key_id
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12
)
RETURNING *;

-- name: UpdateArtistPayout :one
UPDATE artist_payouts
SET
    bank_name = $2,
    currency = $3,
    bank_address_ciphertext = $4,
    account_holder_ciphertext = $5,
    account_number_ciphertext = $6,
    swift_code_ciphertext = $7,
    iban_ciphertext = $8,
    routing_number_ciphertext = $9,
    branch_code_ciphertext = $10,
    account_last4 = $11,
    key_id = $12,
    updated_at = NOW()
WHERE artist_id = $1 AND NOT deleted
RETURNING *;
