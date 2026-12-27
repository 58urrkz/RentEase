CREATE TABLE IF NOT EXISTS operator_factors(
 operator_name VARCHAR(64) PRIMARY KEY,
 last_step BIGINT NOT NULL DEFAULT 0,
 FOREIGN KEY(operator_name) REFERENCES operators(name) ON DELETE CASCADE
);
