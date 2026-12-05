-- Expand first. Existing writers may still omit the column during rollout.
ALTER TABLE items
    ADD COLUMN client_request_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NULL,
    ADD UNIQUE INDEX uq_items_seller_request (seller_id, client_request_id);
