package inventory

import (
	"context"
	"fmt"

	"github.com/cloudreve/Cloudreve/v4/pkg/hashid"
)

// ValidateUserReference accepts empty references and canonical IDs of existing users.
// Inactive users remain valid so existing references do not break on deactivation.
func ValidateUserReference(ctx context.Context, encoder hashid.Encoder, users UserClient, raw string) error {
	if raw == "" {
		return nil
	}
	if encoder == nil || users == nil {
		return fmt.Errorf("user reference validation unavailable")
	}
	id, err := encoder.Decode(raw, hashid.UserID)
	if err != nil || id <= 0 || hashid.EncodeUserID(encoder, id) != raw {
		return fmt.Errorf("invalid user reference")
	}
	if _, err := users.GetByID(ctx, id); err != nil {
		return fmt.Errorf("cannot resolve user reference: %w", err)
	}
	return nil
}
