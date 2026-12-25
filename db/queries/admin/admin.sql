-- name: AdminListUsers :many
SELECT
    u.id,
    u.email,
    u.name,
    u.tier,
    u.login_type,
    u.is_blocked,
    u.created_at,
    COUNT(DISTINCT s.id)::bigint AS url_count,
    COUNT(DISTINCT s.id) FILTER (WHERE s.is_deleted = false AND s.is_active = true)::bigint AS active_count,
    COUNT(DISTINCT s.id) FILTER (WHERE s.is_deleted = false AND s.is_active = false)::bigint AS inactive_count,
    COUNT(DISTINCT s.id) FILTER (WHERE s.is_deleted = true)::bigint AS deleted_count,
    COALESCE(SUM(click_counts.total), 0)::bigint AS total_clicks
FROM users u
LEFT JOIN short_urls s ON s.owner_type = 'user' AND s.owner_id = u.id::text
LEFT JOIN (
    SELECT short_url_id, COUNT(*)::bigint AS total
    FROM clicks
    GROUP BY short_url_id
) click_counts ON click_counts.short_url_id = s.id
GROUP BY u.id
ORDER BY total_clicks DESC
LIMIT $1 OFFSET $2;

-- name: AdminCountUsers :one
SELECT COUNT(*)::bigint FROM users;

-- name: AdminGetUserURLs :many
SELECT
    s.id,
    s.code,
    s.long_url,
    s.name,
    s.is_active,
    s.is_deleted,
    s.created_at,
    s.expires_at,
    COALESCE(COUNT(c.id), 0)::bigint AS click_count
FROM short_urls s
LEFT JOIN clicks c ON c.short_url_id = s.id
WHERE s.owner_type = 'user' AND s.owner_id = $1
GROUP BY s.id
ORDER BY click_count DESC
LIMIT $2 OFFSET $3;

-- name: AdminCountUserURLs :one
SELECT COUNT(*)::bigint FROM short_urls
WHERE owner_type = 'user' AND owner_id = $1;

-- name: AdminGetPlatformStats :one
SELECT
    (SELECT COUNT(*)::bigint FROM users) AS total_users,
    (SELECT COUNT(*)::bigint FROM short_urls) AS total_urls,
    (SELECT COUNT(*)::bigint FROM short_urls WHERE is_deleted = false AND is_active = true) AS active_urls,
    (SELECT COUNT(*)::bigint FROM short_urls WHERE is_deleted = false AND is_active = false) AS inactive_urls,
    (SELECT COUNT(*)::bigint FROM short_urls WHERE is_deleted = true) AS deleted_urls,
    (SELECT COUNT(*)::bigint FROM clicks) AS total_clicks,
    (SELECT COUNT(*)::bigint FROM clicks WHERE clicked_at >= CURRENT_DATE) AS clicks_today;

-- name: AdminGetTopURLs :many
SELECT
    s.code,
    s.long_url,
    s.name,
    COUNT(c.id)::bigint AS clicks
FROM clicks c
JOIN short_urls s ON s.id = c.short_url_id
WHERE c.clicked_at >= @since AND s.is_deleted = false
GROUP BY s.id
ORDER BY clicks DESC
LIMIT @max_results;

-- name: AdminGetUsersByTier :many
SELECT tier, COUNT(*)::bigint AS count
FROM users
GROUP BY tier;

-- name: AdminSetUserBlocked :exec
UPDATE users SET is_blocked = $2 WHERE id = $1;

-- name: IsUserBlocked :one
SELECT COALESCE(is_blocked, false)::boolean FROM users WHERE id = $1;

-- name: IsOwnerBlocked :one
SELECT COALESCE(u.is_blocked, false)::boolean
FROM short_urls s
JOIN users u ON u.id::text = s.owner_id
WHERE s.code = $1 AND s.owner_type = 'user';
