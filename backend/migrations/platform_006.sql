CREATE TABLE IF NOT EXISTS promotion_rewards(
 code VARCHAR(32) PRIMARY KEY,bonus_days INT NOT NULL,FOREIGN KEY(code) REFERENCES promotions(code)
);
