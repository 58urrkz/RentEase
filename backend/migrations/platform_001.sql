CREATE TABLE IF NOT EXISTS platform_versions(version INT PRIMARY KEY, applied TIMESTAMP DEFAULT CURRENT_TIMESTAMP);
CREATE TABLE IF NOT EXISTS organizations(
 id CHAR(32) PRIMARY KEY, name VARCHAR(128) NOT NULL, revision BIGINT NOT NULL DEFAULT 0,
 settings JSON NOT NULL, enabled BOOLEAN DEFAULT TRUE, created TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE IF NOT EXISTS users(
 id CHAR(32) PRIMARY KEY, name VARCHAR(64) NOT NULL UNIQUE, salt CHAR(32), password_hash BINARY(32),
 enabled BOOLEAN NOT NULL DEFAULT TRUE, channel VARCHAR(64), created TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE IF NOT EXISTS memberships(
 organization_id CHAR(32) NOT NULL, user_id CHAR(32) NOT NULL, role VARCHAR(16) NOT NULL,
 invite CHAR(64), expires DATETIME, PRIMARY KEY(organization_id,user_id), KEY(user_id),
 FOREIGN KEY(organization_id) REFERENCES organizations(id), FOREIGN KEY(user_id) REFERENCES users(id)
);
CREATE TABLE IF NOT EXISTS platform_sessions(
 token CHAR(64) PRIMARY KEY, organization_id CHAR(32) NOT NULL, user_id CHAR(32) NOT NULL, expires DATETIME NOT NULL,
 KEY(expires), FOREIGN KEY(organization_id,user_id) REFERENCES memberships(organization_id,user_id) ON DELETE CASCADE
);
CREATE TABLE IF NOT EXISTS organization_events(
 id BIGINT AUTO_INCREMENT PRIMARY KEY, organization_id CHAR(32) NOT NULL, operation VARCHAR(100), actor VARCHAR(64), target VARCHAR(128), created TIMESTAMP DEFAULT CURRENT_TIMESTAMP, request_id VARCHAR(80),
 UNIQUE(organization_id,request_id), KEY(organization_id,created), FOREIGN KEY(organization_id) REFERENCES organizations(id)
);
CREATE TABLE IF NOT EXISTS attachments(
 organization_id CHAR(32) NOT NULL, id CHAR(32) NOT NULL, target VARCHAR(64), label VARCHAR(128), mime VARCHAR(64), data LONGBLOB,
 PRIMARY KEY(organization_id,id), KEY(organization_id,target), FOREIGN KEY(organization_id) REFERENCES organizations(id)
);
CREATE TABLE IF NOT EXISTS rooms(
 organization_id CHAR(32) NOT NULL, id CHAR(32) NOT NULL, position_no INT NOT NULL, revision BIGINT NOT NULL, payload JSON NOT NULL,
  building_value VARCHAR(128) GENERATED ALWAYS AS (JSON_UNQUOTE(JSON_EXTRACT(payload,'$.Building'))) STORED,
  no_value VARCHAR(128) GENERATED ALWAYS AS (JSON_UNQUOTE(JSON_EXTRACT(payload,'$.No'))) STORED,
  rent_value BIGINT GENERATED ALWAYS AS (JSON_UNQUOTE(JSON_EXTRACT(payload,'$.Rent'))) STORED,
  archived_value VARCHAR(128) GENERATED ALWAYS AS (JSON_UNQUOTE(JSON_EXTRACT(payload,'$.Archived'))) STORED,
  KEY(organization_id,building_value),
 PRIMARY KEY(organization_id,id),
 UNIQUE(organization_id,position_no),
 FOREIGN KEY(organization_id) REFERENCES organizations(id)
);
CREATE TABLE IF NOT EXISTS tenants(
 organization_id CHAR(32) NOT NULL, id CHAR(32) NOT NULL, position_no INT NOT NULL, revision BIGINT NOT NULL, payload JSON NOT NULL,
 PRIMARY KEY(organization_id,id),
 UNIQUE(organization_id,position_no),
 FOREIGN KEY(organization_id) REFERENCES organizations(id)
);
CREATE TABLE IF NOT EXISTS leases(
 organization_id CHAR(32) NOT NULL, id CHAR(32) NOT NULL, position_no INT NOT NULL, revision BIGINT NOT NULL, payload JSON NOT NULL,
  room_value CHAR(32) GENERATED ALWAYS AS (JSON_UNQUOTE(JSON_EXTRACT(payload,'$.Room'))) STORED,
  start_value VARCHAR(128) GENERATED ALWAYS AS (JSON_UNQUOTE(JSON_EXTRACT(payload,'$.Start'))) STORED,
  end_value VARCHAR(128) GENERATED ALWAYS AS (JSON_UNQUOTE(JSON_EXTRACT(payload,'$.End'))) STORED,
  closed_value VARCHAR(128) GENERATED ALWAYS AS (JSON_UNQUOTE(JSON_EXTRACT(payload,'$.Closed'))) STORED,
  rent_value BIGINT GENERATED ALWAYS AS (JSON_UNQUOTE(JSON_EXTRACT(payload,'$.Rent'))) STORED,
  deposit_value BIGINT GENERATED ALWAYS AS (JSON_UNQUOTE(JSON_EXTRACT(payload,'$.Deposit'))) STORED,
  KEY(organization_id,room_value),
  KEY(organization_id,closed_value),
  FOREIGN KEY(organization_id,room_value) REFERENCES rooms(organization_id,id),
 PRIMARY KEY(organization_id,id),
 UNIQUE(organization_id,position_no),
 FOREIGN KEY(organization_id) REFERENCES organizations(id)
);
CREATE TABLE IF NOT EXISTS meters(
 organization_id CHAR(32) NOT NULL, id CHAR(32) NOT NULL, position_no INT NOT NULL, revision BIGINT NOT NULL, payload JSON NOT NULL,
  room_value CHAR(32) GENERATED ALWAYS AS (JSON_UNQUOTE(JSON_EXTRACT(payload,'$.Room'))) STORED,
  date_value VARCHAR(128) GENERATED ALWAYS AS (JSON_UNQUOTE(JSON_EXTRACT(payload,'$.Date'))) STORED,
  water_value BIGINT GENERATED ALWAYS AS (JSON_UNQUOTE(JSON_EXTRACT(payload,'$.Water'))) STORED,
  power_value BIGINT GENERATED ALWAYS AS (JSON_UNQUOTE(JSON_EXTRACT(payload,'$.Power'))) STORED,
  KEY(organization_id,room_value),
  KEY(organization_id,date_value),
  FOREIGN KEY(organization_id,room_value) REFERENCES rooms(organization_id,id),
 PRIMARY KEY(organization_id,id),
 UNIQUE(organization_id,position_no),
 FOREIGN KEY(organization_id) REFERENCES organizations(id)
);
CREATE TABLE IF NOT EXISTS bills(
 organization_id CHAR(32) NOT NULL, id CHAR(32) NOT NULL, position_no INT NOT NULL, revision BIGINT NOT NULL, payload JSON NOT NULL,
  lease_value CHAR(32) GENERATED ALWAYS AS (JSON_UNQUOTE(JSON_EXTRACT(payload,'$.Lease'))) STORED,
  date_value VARCHAR(128) GENERATED ALWAYS AS (JSON_UNQUOTE(JSON_EXTRACT(payload,'$.Date'))) STORED,
  kind_value VARCHAR(128) GENERATED ALWAYS AS (JSON_UNQUOTE(JSON_EXTRACT(payload,'$.Kind'))) STORED,
  KEY(organization_id,lease_value),
  KEY(organization_id,date_value),
  FOREIGN KEY(organization_id,lease_value) REFERENCES leases(organization_id,id),
 PRIMARY KEY(organization_id,id),
 UNIQUE(organization_id,position_no),
 FOREIGN KEY(organization_id) REFERENCES organizations(id)
);
CREATE TABLE IF NOT EXISTS entries(
 organization_id CHAR(32) NOT NULL, id CHAR(32) NOT NULL, position_no INT NOT NULL, revision BIGINT NOT NULL, payload JSON NOT NULL,
  lease_value CHAR(32) GENERATED ALWAYS AS (JSON_UNQUOTE(JSON_EXTRACT(payload,'$.Lease'))) STORED,
  bill_value CHAR(32) GENERATED ALWAYS AS (JSON_UNQUOTE(JSON_EXTRACT(payload,'$.Bill'))) STORED,
  date_value VARCHAR(128) GENERATED ALWAYS AS (JSON_UNQUOTE(JSON_EXTRACT(payload,'$.Date'))) STORED,
  amount_value BIGINT GENERATED ALWAYS AS (JSON_UNQUOTE(JSON_EXTRACT(payload,'$.Amount'))) STORED,
  kind_value VARCHAR(128) GENERATED ALWAYS AS (JSON_UNQUOTE(JSON_EXTRACT(payload,'$.Kind'))) STORED,
  KEY(organization_id,lease_value),
  KEY(organization_id,bill_value),
  KEY(organization_id,date_value),
  FOREIGN KEY(organization_id,lease_value) REFERENCES leases(organization_id,id),
 PRIMARY KEY(organization_id,id),
 UNIQUE(organization_id,position_no),
 FOREIGN KEY(organization_id) REFERENCES organizations(id)
);
CREATE TABLE IF NOT EXISTS repairs(
 organization_id CHAR(32) NOT NULL, id CHAR(32) NOT NULL, position_no INT NOT NULL, revision BIGINT NOT NULL, payload JSON NOT NULL,
  room_value CHAR(32) GENERATED ALWAYS AS (JSON_UNQUOTE(JSON_EXTRACT(payload,'$.Room'))) STORED,
  date_value VARCHAR(128) GENERATED ALWAYS AS (JSON_UNQUOTE(JSON_EXTRACT(payload,'$.Date'))) STORED,
  cost_value BIGINT GENERATED ALWAYS AS (JSON_UNQUOTE(JSON_EXTRACT(payload,'$.Cost'))) STORED,
  done_value VARCHAR(128) GENERATED ALWAYS AS (JSON_UNQUOTE(JSON_EXTRACT(payload,'$.Done'))) STORED,
  KEY(organization_id,room_value),
  KEY(organization_id,date_value),
  KEY(organization_id,done_value),
  FOREIGN KEY(organization_id,room_value) REFERENCES rooms(organization_id,id),
 PRIMARY KEY(organization_id,id),
 UNIQUE(organization_id,position_no),
 FOREIGN KEY(organization_id) REFERENCES organizations(id)
);
