package redis

import "fmt"

// Redis key builders — all key patterns live here so they're easy to find,
// audit, and rename without grepping through service code.

// KeyURLCache returns the cache key for a resolved short URL.
func KeyURLCache(code string) string { return fmt.Sprintf("url:%s", code) }

// KeyRateLimit returns the rate-limit counter key for URL creation.
func KeyRateLimit(ownerID string) string { return fmt.Sprintf("rl:shorten:%s", ownerID) }

// KeyUniqueVisitor returns the key used to track 24h unique visitors per URL.
func KeyUniqueVisitor(urlID int64, ipHash string) string {
	return fmt.Sprintf("unique:%d:%s", urlID, ipHash)
}

// KeyAnalyticsSummary returns the cache key for a URL's analytics summary.
func KeyAnalyticsSummary(urlID int64) string { return fmt.Sprintf("analytics:%d:summary", urlID) }

// KeyStatsLookups returns the daily counter key for total redirect lookups.
// date should be formatted as "2006-01-02".
func KeyStatsLookups(date string) string { return fmt.Sprintf("stats:lookups:%s", date) }

// KeyStatsFailedLookups returns the daily counter key for failed/invalid redirect lookups.
// date should be formatted as "2006-01-02".
func KeyStatsFailedLookups(date string) string { return fmt.Sprintf("stats:failed:%s", date) }

// KeyStatsFailedCodes returns the sorted set key tracking which codes failed and how often.
// date should be formatted as "2006-01-02".
func KeyStatsFailedCodes(date string) string { return fmt.Sprintf("stats:failed-codes:%s", date) }
