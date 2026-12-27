CREATE TABLE IF NOT EXISTS notice_templates(
 id CHAR(32) PRIMARY KEY, title VARCHAR(80) NOT NULL, body VARCHAR(1000) NOT NULL,
 audience VARCHAR(12) NOT NULL, created TIMESTAMP(6) DEFAULT CURRENT_TIMESTAMP(6)
);
CREATE TABLE IF NOT EXISTS notice_publications(
 sent_at TIMESTAMP(6) DEFAULT CURRENT_TIMESTAMP(6),
 id CHAR(32) PRIMARY KEY, audience VARCHAR(12) NOT NULL, author VARCHAR(64) NOT NULL,
 request_key VARBINARY(80) NOT NULL, UNIQUE(author,request_key),
 FOREIGN KEY(id) REFERENCES announcements(id)
);
CREATE TABLE IF NOT EXISTS notice_reads(
 notice_id CHAR(32) NOT NULL, scope_name VARCHAR(12) NOT NULL, account_id CHAR(32) NOT NULL,
 created TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
 PRIMARY KEY(notice_id,scope_name,account_id),
 FOREIGN KEY(notice_id) REFERENCES announcements(id)
);
