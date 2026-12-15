-- Failed logins are now counted per account AND per client network, so a
-- stranger can only lock the account for their own address. A separate
-- account-wide row (source '*') still locks the account for everyone when
-- guessing comes from many addresses at once.
DELETE FROM login_attempts;
ALTER TABLE login_attempts ADD COLUMN source CHAR(64) NOT NULL DEFAULT '*';
ALTER TABLE login_attempts DROP CONSTRAINT login_attempts_pkey;
ALTER TABLE login_attempts ADD PRIMARY KEY (role, email_hash, source);
