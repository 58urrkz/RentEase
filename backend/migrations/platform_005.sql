CREATE TABLE IF NOT EXISTS service_plans(
 tier INT PRIMARY KEY,label VARCHAR(16) NOT NULL,price INT NOT NULL,trial_days INT NOT NULL,
 room_limit INT NOT NULL,member_limit INT NOT NULL,storage_mb INT NOT NULL,revision INT NOT NULL DEFAULT 1
);
INSERT IGNORE INTO service_plans(tier,label,price,trial_days,room_limit,member_limit,storage_mb) VALUES
 (0,'免费版',0,0,20,5,100),(1,'个人版',1900,7,50,10,500),(2,'专业版',4900,14,200,30,2048),(3,'企业版',14900,14,1000,100,10240);
CREATE TABLE IF NOT EXISTS promotions(
 code VARCHAR(32) PRIMARY KEY,discount INT NOT NULL,capacity INT NOT NULL,used INT NOT NULL DEFAULT 0,
 expires DATETIME NOT NULL,enabled BOOLEAN NOT NULL DEFAULT TRUE
);
CREATE TABLE IF NOT EXISTS service_orders(
 id CHAR(32) PRIMARY KEY,organization_id CHAR(32) NOT NULL,request_key VARBINARY(80) NOT NULL,
 tier INT NOT NULL,price INT NOT NULL,amount INT NOT NULL,coupon VARCHAR(32) NOT NULL DEFAULT '',
 status VARCHAR(16) NOT NULL,created DATETIME DEFAULT CURRENT_TIMESTAMP,starts DATETIME,ends DATETIME,
 UNIQUE(organization_id,request_key),KEY(organization_id,status,tier,ends),
 FOREIGN KEY(organization_id) REFERENCES organizations(id),FOREIGN KEY(tier) REFERENCES service_plans(tier)
);
CREATE TABLE IF NOT EXISTS promotion_uses(
 code VARCHAR(32) NOT NULL,organization_id CHAR(32) NOT NULL,order_id CHAR(32) NOT NULL UNIQUE,
 PRIMARY KEY(code,organization_id),FOREIGN KEY(code) REFERENCES promotions(code),FOREIGN KEY(order_id) REFERENCES service_orders(id)
);
CREATE TABLE IF NOT EXISTS service_transactions(
 id CHAR(32) PRIMARY KEY,order_id CHAR(32) NOT NULL,kind VARCHAR(16) NOT NULL,amount INT NOT NULL,
 created DATETIME DEFAULT CURRENT_TIMESTAMP,UNIQUE(order_id,kind),FOREIGN KEY(order_id) REFERENCES service_orders(id)
);
