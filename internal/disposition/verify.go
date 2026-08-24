package disposition

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
	"io"
	"strings"
)

type Verification struct {
	URI, Digest string
	Bytes       int64
}

func VerifyReader(ctx context.Context, uri string, reader io.Reader, expected string) (Verification, error) {
	if strings.TrimSpace(uri) == "" || expected == "" {
		return Verification{}, domain.ErrValidation
	}
	hash := sha256.New()
	var total int64
	buffer := make([]byte, 32*1024)
	for {
		if err := ctx.Err(); err != nil {
			return Verification{}, err
		}
		n, err := reader.Read(buffer)
		if n > 0 {
			if _, writeErr := hash.Write(buffer[:n]); writeErr != nil {
				return Verification{}, writeErr
			}
			total += int64(n)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return Verification{}, fmt.Errorf("read proof: %w", err)
		}
	}
	digest := hex.EncodeToString(hash.Sum(nil))
	if digest != expected {
		return Verification{}, fmt.Errorf("%w: proof digest mismatch", domain.ErrConflict)
	}
	return Verification{URI: uri, Digest: digest, Bytes: total}, nil
}
func ValidateAction(action string) error {
	switch action {
	case "destroy", "isolate", "return", "release":
		return nil
	}
	return fmt.Errorf("%w: unsupported disposition action", domain.ErrValidation)
}
func ShouldClose(status string, proofVerified bool) bool {
	return status == string(domain.TargetClaimed) && proofVerified
}
