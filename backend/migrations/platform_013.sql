CREATE TABLE IF NOT EXISTS organization_sources(
 organization_id CHAR(32) PRIMARY KEY,
 channel VARCHAR(64) NOT NULL,
 FOREIGN KEY(organization_id) REFERENCES organizations(id)
);
INSERT IGNORE INTO organization_sources(organization_id,channel)
SELECT o.id,COALESCE(NULLIF(TRIM(u.channel),''),'直接访问')
FROM organizations o
JOIN memberships m ON m.organization_id=o.id AND m.role='管理员' AND m.invite IS NULL
JOIN users u ON u.id=m.user_id
WHERE EXISTS(SELECT 1 FROM organization_events e WHERE e.organization_id=o.id AND e.operation='注册' AND e.actor=u.name)
AND NOT EXISTS(SELECT 1 FROM organization_events e WHERE e.organization_id=o.id AND e.operation='转交管理员');
