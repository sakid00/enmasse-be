package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/store"
)

var secretJSONKeys = map[string]struct{}{
	"passwordHash":              {},
	"password_hash":             {},
	"passwordCipher":            {},
	"password":                  {},
	"codeHash":                  {},
	"code_hash":                 {},
	"tokenHash":                 {},
	"token_hash":                {},
	"token":                     {},
	"accessToken":               {},
	"refreshToken":              {},
	"turnstileToken":            {},
	"otpHash":                   {},
	"otp_hash":                  {},
	"accountNumber":             {},
	"account_number":            {},
	"accountHolder":             {},
	"account_holder":            {},
	"bankAddress":               {},
	"bank_address":              {},
	"swiftCode":                 {},
	"swift_code":                {},
	"iban":                      {},
	"routingNumber":             {},
	"routing_number":            {},
	"branchCode":                {},
	"branch_code":               {},
	"accountNumberCiphertext":   {},
	"account_number_ciphertext": {},
	"accountHolderCiphertext":   {},
	"account_holder_ciphertext": {},
	"bankAddressCiphertext":     {},
	"bank_address_ciphertext":   {},
	"swiftCodeCiphertext":       {},
	"swift_code_ciphertext":     {},
	"ibanCiphertext":            {},
	"iban_ciphertext":           {},
	"routingNumberCiphertext":   {},
	"routing_number_ciphertext": {},
	"branchCodeCiphertext":      {},
	"branch_code_ciphertext":    {},
	"passportNumber":            {},
	"passport_number":           {},
	"passportPhotoUrl":          {},
	"passport_photo_url":        {},
	"photoUrl":                  {},
	"photo_url":                 {},
}

func RequireReason(reason string) error {
	if strings.TrimSpace(reason) == "" {
		return domain.NewAppError(http.StatusBadRequest, "validation", "reason is required")
	}
	return nil
}

func StripSecretJSON(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return raw
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return raw
	}
	out, err := json.Marshal(stripSecrets(v))
	if err != nil {
		return raw
	}
	return out
}

func stripSecrets(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, val := range t {
			if _, secret := secretJSONKeys[k]; secret {
				continue
			}
			out[k] = stripSecrets(val)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, val := range t {
			out[i] = stripSecrets(val)
		}
		return out
	default:
		return v
	}
}

type ActivityInput struct {
	UserID     *uuid.UUID
	Action     string
	ObjectType string
	ObjectID   *uuid.UUID
	Reason     *string
	Before     json.RawMessage
	After      json.RawMessage
	RequestID  *string
	IP         *string
}

// WriteActivity inserts an activity log using q (pass Queries.WithTx(tx) to stay in the mutation transaction).
// Login success/fail may omit reason. Mutations must call WriteMutationActivity instead.
func WriteActivity(ctx context.Context, q *store.Queries, in ActivityInput) error {
	if q == nil {
		return domain.ErrUnavailable
	}
	_, err := q.InsertActivityLog(ctx, store.InsertActivityLogParams{
		UserID:     in.UserID,
		Action:     in.Action,
		ObjectType: in.ObjectType,
		ObjectID:   in.ObjectID,
		Reason:     in.Reason,
		BeforeJson: rawPtr(StripSecretJSON(in.Before)),
		AfterJson:  rawPtr(StripSecretJSON(in.After)),
		RequestID:  in.RequestID,
		Ip:         in.IP,
	})
	if err != nil {
		return fmt.Errorf("activity log: %w", err)
	}
	return nil
}

func WriteMutationActivity(ctx context.Context, q *store.Queries, in ActivityInput) error {
	reason := ""
	if in.Reason != nil {
		reason = *in.Reason
	}
	if err := RequireReason(reason); err != nil {
		return err
	}
	return WriteActivity(ctx, q, in)
}

func rawPtr(raw json.RawMessage) *json.RawMessage {
	if len(raw) == 0 {
		return nil
	}
	return &raw
}
