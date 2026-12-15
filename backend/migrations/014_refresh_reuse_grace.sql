-- When a refresh token is rotated, remember when. Two browser tabs that
-- refresh at the same moment send the same token; the second one arrives
-- just after the first rotated it. Within a short grace period that is
-- treated as a normal refresh instead of token theft.
ALTER TABLE refresh_tokens ADD COLUMN rotated_at TIMESTAMPTZ;
