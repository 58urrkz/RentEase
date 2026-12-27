CREATE TABLE IF NOT EXISTS rental_listings(
 token CHAR(32) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
 organization_id CHAR(32) NOT NULL,room_id CHAR(32) NOT NULL,
 title VARCHAR(60) NOT NULL,district VARCHAR(80) NOT NULL,description VARCHAR(600) NOT NULL,rent BIGINT NOT NULL,
 published BOOLEAN NOT NULL DEFAULT TRUE,created TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
 live_room CHAR(32) GENERATED ALWAYS AS (IF(published,room_id,NULL)) STORED,
 UNIQUE(organization_id,live_room),
 FOREIGN KEY(organization_id,room_id) REFERENCES rooms(organization_id,id)
);
CREATE TABLE IF NOT EXISTS viewing_requests(
 id CHAR(32) PRIMARY KEY,token CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 visitor VARCHAR(40) NOT NULL,phone VARCHAR(20) NOT NULL,visit_day DATE NOT NULL,
 slot VARCHAR(8) NOT NULL,status VARCHAR(16) NOT NULL DEFAULT '待联系',created TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
 UNIQUE(token,phone,visit_day),FOREIGN KEY(token) REFERENCES rental_listings(token)
);
