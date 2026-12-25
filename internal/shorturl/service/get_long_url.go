package service

import (
	"context"
	"encoding/json"
	"regexp"
	"time"

	"url_shortner_backend/pkg/redis"
)

// validCodeRe matches only base62 codes (3+ alphanumeric chars) that our system generates.
var validCodeRe = regexp.MustCompile(`^[0-9A-Za-z]{3,10}$`)

type GetLongURLInput struct {
	Code string
}
type GetLongURLOutput struct {
	ID      int64
	LongURL string
}

// cachedURL is stored in Redis
type cachedURL struct {
	ID      int64  `json:"id"`
	LongURL string `json:"long_url"`
}

const urlCacheTTL = 10 * time.Minute

// GetLongURL resolves a short code to its destination URL.
// It wraps the core lookup with stats tracking — one success/failure check at the boundary.
func (s *ShortURLSvcImp) GetLongURL(ctx context.Context, input GetLongURLInput) (GetLongURLOutput, error) {
	output, err := s.getLongURL(ctx, input)
	if err != nil {
		s.recordFailedLookup(ctx, input.Code)
	} else {
		s.recordLookup(ctx)
	}
	return output, err
}

// getLongURL contains the core redirect lookup logic.
func (s *ShortURLSvcImp) getLongURL(ctx context.Context, input GetLongURLInput) (GetLongURLOutput, error) {
	if input.Code == "" {
		s.Logger.Error().Msg("empty code provided")
		return GetLongURLOutput{}, ErrInvalidCode
	}

	// Reject codes that don't match our base62 format — blocks bot probes
	// like ".env", ".ssh/id_rsa", "wp-config.php.bak" before they hit the DB.
	if !validCodeRe.MatchString(input.Code) {
		s.Logger.Warn().Str("code", input.Code).Msg("rejected invalid code format")
		return GetLongURLOutput{}, ErrInvalidCode
	}

	cacheKey := redis.KeyURLCache(input.Code)

	// Try Redis cache first
	if s.Redis != nil {
		cached, err := s.Redis.Get(ctx, cacheKey)
		if err == nil && cached != "" {
			var cu cachedURL
			if json.Unmarshal([]byte(cached), &cu) == nil {
				// Extend TTL on hit (sliding expiration)
				_ = s.Redis.Expire(ctx, cacheKey, urlCacheTTL)
				s.Logger.Debug().Str("code", input.Code).Msg("cache hit")
				return GetLongURLOutput{
					ID:      cu.ID,
					LongURL: cu.LongURL,
				}, nil
			}
		}
	}

	// Cache miss - query DB
	shortURL, err := s.Repo.GetShortURLByCode(ctx, input.Code)
	if err != nil {
		s.Logger.Warn().Err(err).Str("code", input.Code).Msg("short url not found")
		return GetLongURLOutput{}, ErrURLNotFound
	}

	// Check if URL is active
	if !shortURL.IsActive {
		s.Logger.Info().Str("code", input.Code).Msg("short url is inactive")
		return GetLongURLOutput{}, ErrURLInactive
	}

	// Check if URL has expired
	if shortURL.ExpiresAt.Valid && shortURL.ExpiresAt.Time.Before(time.Now()) {
		s.Logger.Info().Str("code", input.Code).Msg("short url has expired")
		return GetLongURLOutput{}, ErrURLExpired
	}

	// Cache the result (only cache active, non-expired URLs)
	if s.Redis != nil {
		cu := cachedURL{ID: shortURL.ID, LongURL: shortURL.LongUrl}
		if data, err := json.Marshal(cu); err == nil {
			ttl := urlCacheTTL
			// If URL has expiry, use shorter TTL
			if shortURL.ExpiresAt.Valid {
				timeUntilExpiry := time.Until(shortURL.ExpiresAt.Time)
				if timeUntilExpiry < ttl {
					ttl = timeUntilExpiry
				}
			}
			if ttl > 0 {
				_ = s.Redis.Set(ctx, cacheKey, string(data), ttl)
				s.Logger.Debug().Str("code", input.Code).Dur("ttl", ttl).Msg("cached url")
			}
		}
	}
	return GetLongURLOutput{ID: shortURL.ID, LongURL: shortURL.LongUrl}, nil
}

// InvalidateURLCache removes a URL from cache (call when URL is updated/toggled/deleted)
func (s *ShortURLSvcImp) InvalidateURLCache(ctx context.Context, code string) {
	if s.Redis != nil {
		cacheKey := redis.KeyURLCache(code)
		_ = s.Redis.Del(ctx, cacheKey)
		s.Logger.Debug().Str("code", code).Msg("invalidated cache")
	}
}

// statsTTL is 48 hours so today's counter survives past midnight for late reads.
const statsTTL = 48 * time.Hour

// maxFailedCodes caps the sorted set at 100 entries per day.
const maxFailedCodes = 100

// recordLookup increments the daily successful lookup counter.
func (s *ShortURLSvcImp) recordLookup(ctx context.Context) {
	if s.Redis == nil {
		return
	}
	date := time.Now().UTC().Format("2006-01-02")
	key := redis.KeyStatsLookups(date)
	count, err := s.Redis.Incr(ctx, key)
	if err == nil && count == 1 {
		_ = s.Redis.Expire(ctx, key, statsTTL)
	}
}

// recordFailedLookup increments the daily failed lookup counter and tracks which code failed.
func (s *ShortURLSvcImp) recordFailedLookup(ctx context.Context, code string) {
	if s.Redis == nil {
		return
	}
	date := time.Now().UTC().Format("2006-01-02")

	// Increment counter
	counterKey := redis.KeyStatsFailedLookups(date)
	count, err := s.Redis.Incr(ctx, counterKey)
	if err == nil && count == 1 {
		_ = s.Redis.Expire(ctx, counterKey, statsTTL)
	}

	// Track which code failed (sorted set, score = frequency)
	codesKey := redis.KeyStatsFailedCodes(date)
	_, _ = s.Redis.ZIncrBy(ctx, codesKey, 1, code)

	// Set TTL on first entry
	size, _ := s.Redis.ZCard(ctx, codesKey)
	if size == 1 {
		_ = s.Redis.Expire(ctx, codesKey, statsTTL)
	}

	// Trim to top 100 — remove lowest-scored entries beyond the cap
	if size > maxFailedCodes {
		_, _ = s.Redis.ZRemRangeByRank(ctx, codesKey, 0, size-maxFailedCodes-1)
	}
}
