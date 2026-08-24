package domain

import (
	"net/mail"
	"strings"
	"time"
)

func ValidRole(value string) bool {
	switch Role(value) {
	case RoleRegulator, RoleLaboratory, RoleOperator, RoleAuditor:
		return true
	}
	return false
}
func ValidSeverity(value string) bool {
	switch strings.ToLower(value) {
	case "low", "medium", "high", "critical":
		return true
	}
	return false
}
func ValidEmail(value string) bool {
	address, err := mail.ParseAddress(strings.TrimSpace(value))
	return err == nil && address.Address == value && strings.Contains(value, "@")
}
func ValidWindow(start, end time.Time) bool {
	return !start.IsZero() && !end.IsZero() && end.After(start)
}
func ValidDigest(value string) bool { return len(value) == 64 }
func NormalizePage(limit, offset int) (int, int) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}
