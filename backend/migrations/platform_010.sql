CREATE TABLE IF NOT EXISTS viewing_receipts(
 request_id CHAR(32) PRIMARY KEY,
 receipt_digest CHAR(64) UNIQUE NOT NULL,
 FOREIGN KEY(request_id) REFERENCES viewing_requests(id) ON DELETE CASCADE
);
