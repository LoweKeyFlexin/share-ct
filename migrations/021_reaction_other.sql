-- Preserve original rows and indexes. Historical labels cannot establish an input kind.
CREATE TABLE submissions_021 (
    id                    INTEGER PRIMARY KEY,
    player_id             TEXT    NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    client_id             TEXT    NOT NULL,
    source                TEXT    NOT NULL CHECK (source IN ('touch', 'pad', 'keyboard', 'mouse', 'other')),
    best_ms               REAL    NOT NULL CHECK (best_ms >= 100.0 AND best_ms <= 3333.34),
    avg_ms                REAL    NOT NULL,
    accuracy              REAL    NOT NULL CHECK (accuracy >= 0 AND accuracy <= 1),
    score                 INTEGER NOT NULL CHECK (score BETWEEN 0 AND 2500),
    attempts_ms           TEXT    NOT NULL,
    misfires              INTEGER NOT NULL CHECK (misfires >= 0),
    client_best_ms        REAL    NOT NULL,
    client_avg_ms         REAL    NOT NULL,
    client_accuracy       REAL    NOT NULL,
    client_score          INTEGER NOT NULL,
    app_build             TEXT    NOT NULL,
    platform              TEXT    NOT NULL CHECK (platform IN ('ios', 'mac', 'windows', 'android', 'linux')),
    device_model          TEXT,
    device_label          TEXT,
    trace                 TEXT,
    created_at            INTEGER NOT NULL,
    reaction_crown_earned INTEGER NOT NULL DEFAULT 0 CHECK (reaction_crown_earned IN (0, 1)),
    -- Pre-021 awards could be carried onto a later submission on another board.
    -- Preserve those receipts separately without assigning them a new colour.
    source_crown_earned INTEGER NOT NULL DEFAULT 0 CHECK (source_crown_earned IN (0,1)),
    input_kind TEXT CHECK (input_kind IS NULL OR (source = 'other' AND input_kind = 'pencil')),
    UNIQUE (player_id, client_id)
);
INSERT INTO submissions_021 (
    id, player_id, client_id, source, best_ms, avg_ms, accuracy, score,
    attempts_ms, misfires, client_best_ms, client_avg_ms, client_accuracy,
    client_score, app_build, platform, device_model, device_label, trace,
    created_at, reaction_crown_earned
) SELECT
    id, player_id, client_id, source, best_ms, avg_ms, accuracy, score,
    attempts_ms, misfires, client_best_ms, client_avg_ms, client_accuracy,
    client_score, app_build, platform, device_model, device_label, trace,
    created_at, reaction_crown_earned
FROM submissions;
DROP TABLE submissions;
ALTER TABLE submissions_021 RENAME TO submissions;
CREATE INDEX ix_sub_board ON submissions(source, score DESC, best_ms ASC, created_at);
CREATE INDEX ix_sub_player ON submissions(player_id, created_at DESC);
CREATE INDEX ix_sub_fastest ON submissions(source, best_ms ASC, score DESC, created_at);
