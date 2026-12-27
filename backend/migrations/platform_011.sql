CREATE TABLE IF NOT EXISTS account_recovery(
 scope_name VARCHAR(12) NOT NULL,account_id CHAR(32) NOT NULL,
 code_digest CHAR(64) NOT NULL UNIQUE,expires DATETIME NOT NULL,
 PRIMARY KEY(scope_name,account_id),KEY(expires)
);
