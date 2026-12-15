-- Email addresses are not case-sensitive: Ann@Example.com and
-- ann@example.com are the same inbox. New addresses are stored in lower
-- case; existing ones are lowered too unless that would clash with another
-- account (those keep working through the case-insensitive lookup).
UPDATE users u SET email = LOWER(TRIM(u.email))
 WHERE u.email <> LOWER(TRIM(u.email))
   AND NOT EXISTS (SELECT 1 FROM users o WHERE o.id <> u.id AND LOWER(TRIM(o.email)) = LOWER(TRIM(u.email)));
UPDATE customers u SET email = LOWER(TRIM(u.email))
 WHERE u.email <> LOWER(TRIM(u.email))
   AND NOT EXISTS (SELECT 1 FROM customers o WHERE o.id <> u.id AND LOWER(TRIM(o.email)) = LOWER(TRIM(u.email)));
UPDATE admins u SET email = LOWER(TRIM(u.email))
 WHERE u.email <> LOWER(TRIM(u.email))
   AND NOT EXISTS (SELECT 1 FROM admins o WHERE o.id <> u.id AND LOWER(TRIM(o.email)) = LOWER(TRIM(u.email)));

-- Logins look addresses up by LOWER(email).
CREATE INDEX IF NOT EXISTS users_email_lower_idx ON users (LOWER(email));
CREATE INDEX IF NOT EXISTS customers_email_lower_idx ON customers (LOWER(email));
CREATE INDEX IF NOT EXISTS admins_email_lower_idx ON admins (LOWER(email));
