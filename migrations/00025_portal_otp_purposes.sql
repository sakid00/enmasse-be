-- +goose Up
ALTER TABLE email_otps DROP CONSTRAINT IF EXISTS email_otps_purpose_check;
ALTER TABLE email_otps
    ADD CONSTRAINT email_otps_purpose_check
    CHECK (purpose IN ('signup', 'claim', 'reset', 'verify', 'password_change', 'banking'));

-- +goose Down
ALTER TABLE email_otps DROP CONSTRAINT IF EXISTS email_otps_purpose_check;
ALTER TABLE email_otps
    ADD CONSTRAINT email_otps_purpose_check
    CHECK (purpose IN ('signup', 'claim', 'reset', 'verify'));
