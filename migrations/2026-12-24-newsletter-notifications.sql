-- Newsletter upload alerts (run 98): one row per video or playlist an admin
-- announced to the newsletter's subscribers, so it goes out once. Idempotent.
CREATE TABLE IF NOT EXISTS newsletter_notifications (
    id INT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    kind ENUM('video', 'playlist') NOT NULL,
    target_id INT NOT NULL,
    sent_by INT NOT NULL,
    sent_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    recipients INT UNSIGNED NOT NULL,
    UNIQUE KEY newsletter_notifications_target (kind, target_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
