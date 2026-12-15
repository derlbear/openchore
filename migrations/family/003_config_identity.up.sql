CREATE TABLE family_config_origin (
    singleton INTEGER PRIMARY KEY CHECK (singleton = 1),
    id TEXT NOT NULL UNIQUE
);
INSERT INTO family_config_origin(singleton, id) VALUES (1, lower(hex(randomblob(16))));

CREATE TABLE family_config_bindings (
    origin TEXT NOT NULL,
    kind TEXT NOT NULL,
    source_id INTEGER NOT NULL,
    local_id INTEGER NOT NULL,
    PRIMARY KEY (origin, kind, source_id),
    UNIQUE (origin, kind, local_id)
);
