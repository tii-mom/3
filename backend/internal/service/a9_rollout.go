package service

import (
	"strconv"
	"strings"
)

const maxA9UnifiedCheckoutUsers = 100

// In list mode, a missing or malformed list denies new unified checkout
// without disabling existing shop payments, wallet login or receipt checks.
func parseA9UnifiedCheckoutUserIDs(raw string) map[int64]struct{} {
	ids := make(map[int64]struct{})
	for part := range strings.SplitSeq(raw, ",") {
		if len(ids) >= maxA9UnifiedCheckoutUsers {
			return nil
		}
		token := strings.Trim(part, " ")
		id, err := strconv.ParseInt(token, 10, 64)
		if err != nil || id <= 0 || token != strconv.FormatInt(id, 10) {
			return nil
		}
		if _, duplicate := ids[id]; duplicate {
			return nil
		}
		ids[id] = struct{}{}
	}
	return ids
}

// The set is read-only after configuration load. Callers supply the authenticated
// users.id and separately check payment readiness and business rules.
func (c A9RuntimeConfig) unifiedCheckoutAllowed(userID int64) bool {
	_, listed := c.unifiedCheckoutUserIDs[userID]
	return c.UnifiedCheckoutEnabled && userID > 0 && (c.unifiedCheckoutAll || listed)
}
