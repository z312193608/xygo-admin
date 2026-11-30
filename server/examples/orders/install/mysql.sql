CREATE TABLE IF NOT EXISTS xy_orders_fixture (
    order_no VARCHAR(20) PRIMARY KEY,
    shop VARCHAR(16) NOT NULL,
    status VARCHAR(32) NOT NULL,
    paid_offset INTEGER
);

INSERT INTO xy_orders_fixture (order_no, shop, status, paid_offset) VALUES
    ('E-01', 'east', 'shipped', -86400),
    ('E-02', 'east', 'awaiting_shipment', -1),
    ('E-03', 'east', 'refunded', -3600),
    ('E-04', 'east', 'awaiting_shipment', 0),
    ('E-05', 'east', 'cancelled', NULL),
    ('E-06', 'east', 'partial', -86401),
    ('W-01', 'west', 'partial', -7200),
    ('W-02', 'west', 'awaiting_shipment', -100000),
    ('W-03', 'west', 'cancelled', NULL)
ON DUPLICATE KEY UPDATE order_no = VALUES(order_no);
