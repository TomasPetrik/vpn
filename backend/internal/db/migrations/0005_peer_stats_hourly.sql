-- +goose Up
-- One row per peer per hour. Admin analytics reads this instead of scanning
-- every 15s sample in peer_stats_samples.
CREATE TABLE peer_stats_hourly (
  peer_id          CHAR(36) CHARACTER SET ascii NOT NULL,
  hour_start       DATETIME NOT NULL,
  rx_delta         BIGINT UNSIGNED NOT NULL DEFAULT 0,
  tx_delta         BIGINT UNSIGNED NOT NULL DEFAULT 0,
  handshake_delta  INT UNSIGNED NOT NULL DEFAULT 0,
  max_rx_delta     BIGINT UNSIGNED NOT NULL DEFAULT 0,
  max_tx_delta     BIGINT UNSIGNED NOT NULL DEFAULT 0,
  rx_samples       INT UNSIGNED NOT NULL DEFAULT 0,
  tx_samples       INT UNSIGNED NOT NULL DEFAULT 0,
  PRIMARY KEY (peer_id, hour_start),
  KEY peer_stats_hourly_hour_idx (hour_start, peer_id),
  CONSTRAINT peer_stats_hourly_peer_fk FOREIGN KEY (peer_id) REFERENCES wireguard_peers (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE peer_stats_rollup_state (
  id             TINYINT NOT NULL,
  covered_until  DATETIME NULL,
  PRIMARY KEY (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

INSERT INTO peer_stats_rollup_state (id, covered_until) VALUES (1, NULL);

-- Covering index so the one-time backfill and per-device charts can satisfy
-- the range scan without reading the full sample row.
ALTER TABLE peer_stats_samples
  ADD INDEX peer_stats_samples_time_cover_idx (sampled_at, peer_id, rx_delta, tx_delta, handshake_delta);

-- +goose Down
ALTER TABLE peer_stats_samples DROP INDEX peer_stats_samples_time_cover_idx;
DROP TABLE IF EXISTS peer_stats_rollup_state;
DROP TABLE IF EXISTS peer_stats_hourly;
