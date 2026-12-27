CREATE TABLE IF NOT EXISTS meter_devices(
 id CHAR(32) PRIMARY KEY,organization_id CHAR(32) NOT NULL,lease_id CHAR(32) NOT NULL,
 kind VARCHAR(8) NOT NULL,secret_digest CHAR(64) UNIQUE NOT NULL,
 observed BIGINT NOT NULL DEFAULT 0,reading BIGINT NOT NULL DEFAULT 0,
 UNIQUE(organization_id,lease_id,kind),
 FOREIGN KEY(organization_id,lease_id) REFERENCES leases(organization_id,id)
);
