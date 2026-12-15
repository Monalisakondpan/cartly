-- Access tokens last 15 minutes and used to stay valid after a logout from
-- all devices, a password change or a suspension. Each account now records
-- when its sessions were cut off; a token issued before that moment is
-- refused on every request, not just at the next refresh.
ALTER TABLE users     ADD COLUMN tokens_valid_after TIMESTAMPTZ;
ALTER TABLE customers ADD COLUMN tokens_valid_after TIMESTAMPTZ;
ALTER TABLE admins    ADD COLUMN tokens_valid_after TIMESTAMPTZ;
