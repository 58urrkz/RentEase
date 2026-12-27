CREATE TABLE IF NOT EXISTS residents(
 id CHAR(32) PRIMARY KEY, name VARCHAR(64) UNIQUE NOT NULL, salt CHAR(32) NOT NULL, password_hash BINARY(32) NOT NULL
);
CREATE TABLE IF NOT EXISTS resident_sessions(
 token CHAR(64) PRIMARY KEY, resident_id CHAR(32) NOT NULL, expires DATETIME NOT NULL,
 FOREIGN KEY(resident_id) REFERENCES residents(id), KEY(expires)
);
CREATE TABLE IF NOT EXISTS resident_links(
 organization_id CHAR(32) NOT NULL, lease_id CHAR(32) NOT NULL, tenant_id CHAR(32) NOT NULL,
 resident_id CHAR(32), invite CHAR(64) UNIQUE, expires DATETIME,
 PRIMARY KEY(organization_id,lease_id,tenant_id),
 FOREIGN KEY(organization_id,lease_id) REFERENCES leases(organization_id,id),
 FOREIGN KEY(organization_id,tenant_id) REFERENCES tenants(organization_id,id),
 FOREIGN KEY(resident_id) REFERENCES residents(id)
);
CREATE TABLE IF NOT EXISTS resident_requests(
 organization_id CHAR(32) NOT NULL, id CHAR(32) NOT NULL, lease_id CHAR(32) NOT NULL, tenant_id CHAR(32) NOT NULL,
 resident_id CHAR(32) NOT NULL, kind VARCHAR(16) NOT NULL, note VARCHAR(512) NOT NULL, bill_id CHAR(32), amount BIGINT NOT NULL,
 mime VARCHAR(64), proof MEDIUMBLOB, status VARCHAR(16) NOT NULL DEFAULT '待处理', reply VARCHAR(512) DEFAULT '',
 created TIMESTAMP DEFAULT CURRENT_TIMESTAMP, request_key VARBINARY(80) NOT NULL,
 PRIMARY KEY(organization_id,id), UNIQUE(organization_id,resident_id,request_key),
 FOREIGN KEY(organization_id,lease_id) REFERENCES leases(organization_id,id),
 FOREIGN KEY(organization_id,bill_id) REFERENCES bills(organization_id,id),
 FOREIGN KEY(resident_id) REFERENCES residents(id), KEY(organization_id,lease_id,created)
);
