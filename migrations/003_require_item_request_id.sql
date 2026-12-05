-- Apply after every item writer supplies client_request_id. Run in strict SQL mode.
-- Each legacy item gets a stable UUIDv8 derived from its unique unsigned BIGINT id.
-- Incoming requests use UUIDv4, so their namespace is disjoint.
UPDATE items
SET client_request_id = CONCAT(
    LEFT(LPAD(HEX(id), 16, '0'), 8), '-',
    SUBSTRING(LPAD(HEX(id), 16, '0'), 9, 4), '-8000-8000-00000000',
    RIGHT(LPAD(HEX(id), 16, '0'), 4)
)
WHERE client_request_id IS NULL;

ALTER TABLE items
    MODIFY COLUMN client_request_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL;
