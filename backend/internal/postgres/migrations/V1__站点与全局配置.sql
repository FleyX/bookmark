CREATE TABLE site_state (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    schema_version integer NOT NULL CHECK (schema_version > 0),
    status text NOT NULL CHECK (status IN ('ready', 'importing'))
);

INSERT INTO site_state (schema_version, status) VALUES (1, 'ready');

CREATE TABLE global_config (
    code text PRIMARY KEY,
    value text NOT NULL
);
