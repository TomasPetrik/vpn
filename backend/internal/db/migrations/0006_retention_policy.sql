-- +goose Up
CREATE TABLE retention_policy (
  id                        TINYINT UNSIGNED NOT NULL,
  client_ip_days            INT UNSIGNED NOT NULL DEFAULT 30,
  diagnostics_days          INT UNSIGNED NOT NULL DEFAULT 30,
  inactive_device_months    INT UNSIGNED NOT NULL DEFAULT 12,
  peer_stats_days           INT UNSIGNED NOT NULL DEFAULT 365,
  access_log_rotate_days    INT UNSIGNED NOT NULL DEFAULT 14,
  updated_at                DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (id),
  CONSTRAINT retention_policy_singleton_chk CHECK (id = 1)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

INSERT INTO retention_policy (id) VALUES (1);

-- +goose Down
DROP TABLE IF EXISTS retention_policy;