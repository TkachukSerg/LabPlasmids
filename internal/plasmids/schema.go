package plasmids

const schemaSQL = `
CREATE TABLE IF NOT EXISTS plasmids (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL,
  description TEXT,
  "insert" TEXT,
  vector TEXT,
  owner TEXT,
  generation TEXT,
  mam_prom TEXT,
  other_prom TEXT,
  feature TEXT,
  tag TEXT,
  bact_sel TEXT,
  other_sel TEXT,
  plasmid_box TEXT,
  plasmid_fridge TEXT,
  bact_box TEXT,
  bact_fridge TEXT,
  source TEXT,
  acquired_on TEXT,
  experiment TEXT,
  comment TEXT,
  map_file TEXT,
  "insert_seq_file" TEXT,
  extra_file TEXT,
  added_by TEXT,
  added_on TEXT,
  modified_by TEXT,
  modified_on TEXT,
  id_user TEXT,
  eln_folder TEXT,
  stock REAL NOT NULL DEFAULT 0 CHECK (stock >= 0),
  unit  TEXT NOT NULL DEFAULT 'µl',
  concentration TEXT,
  storage TEXT,
  location TEXT,
  expiration TEXT,
  notes TEXT
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_plasmid_key
  ON plasmids(name, COALESCE(vector,''), COALESCE("insert",''));
CREATE INDEX IF NOT EXISTS idx_plasmid_name   ON plasmids(name);
CREATE INDEX IF NOT EXISTS idx_plasmid_vector ON plasmids(vector);
CREATE INDEX IF NOT EXISTS idx_plasmid_insert ON plasmids("insert");
CREATE INDEX IF NOT EXISTS idx_plasmid_acq    ON plasmids(acquired_on);

CREATE TABLE IF NOT EXISTS ledger(
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  plasmid_id INTEGER NOT NULL REFERENCES plasmids(id) ON DELETE CASCADE,
  ts TEXT NOT NULL DEFAULT (strftime('%Y-%m-%d %H:%M:%f','now')),
  actor TEXT,
  action TEXT NOT NULL,
  delta REAL NOT NULL,
  stock_after REAL NOT NULL,
  note TEXT
);
CREATE INDEX IF NOT EXISTS idx_ledger_pl ON ledger(plasmid_id, ts);

CREATE TABLE IF NOT EXISTS eln_links(
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  plasmid_id INTEGER NOT NULL REFERENCES plasmids(id) ON DELETE CASCADE,
  ts TEXT NOT NULL DEFAULT (strftime('%Y-%m-%d %H:%M:%f','now')),
  kind TEXT NOT NULL,
  title TEXT NOT NULL,
  url TEXT NOT NULL,
  note TEXT
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_eln_link ON eln_links(plasmid_id, title, url);
CREATE INDEX IF NOT EXISTS idx_eln_links_pl ON eln_links(plasmid_id, ts);
`
