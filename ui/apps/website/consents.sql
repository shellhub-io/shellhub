CREATE TABLE consents (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  consent_id TEXT NOT NULL,
  categories TEXT NOT NULL,
  revision INTEGER NOT NULL,
  language TEXT NOT NULL,
  page TEXT NOT NULL,
  recorded_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

CREATE INDEX consents_consent_id ON consents (consent_id);

CREATE INDEX consents_recorded_at ON consents (recorded_at);
