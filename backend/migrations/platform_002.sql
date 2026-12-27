CREATE TABLE IF NOT EXISTS organization_requests(
 organization_id CHAR(32) NOT NULL, request_id VARBINARY(80) NOT NULL, user_id CHAR(32) NOT NULL,
 fingerprint BINARY(32) NOT NULL, created TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
 PRIMARY KEY(organization_id,request_id), FOREIGN KEY(organization_id) REFERENCES organizations(id)
);
