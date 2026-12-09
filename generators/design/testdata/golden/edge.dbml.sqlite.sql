CREATE TABLE team
(
    id                                                        integer PRIMARY KEY,
    lead_id                                                   integer,
    name                                                      varchar(80) NOT NULL,
    a_rather_long_column_name_to_test_generated_index_names_x integer,
    UNIQUE (name),
    CONSTRAINT team_lead_id_fkey FOREIGN KEY (lead_id) REFERENCES "user" (id)
);

CREATE INDEX team_name_a_rather_long_column_name_to_test_generated_index_names_x_idx ON team (name, a_rather_long_column_name_to_test_generated_index_names_x);

CREATE TABLE "user"
(
    id         integer PRIMARY KEY,
    -- a reserved word
    "order"    varchar(20),
    "group"    text     DEFAULT 'all',
    manager_id integer,
    team_id    integer,
    "uid"      uuid,
    born       date     DEFAULT CURRENT_DATE,
    ratio      double   DEFAULT -1.5,
    created_at datetime DEFAULT CURRENT_TIMESTAMP NOT NULL,
    created_by integer,
    CONSTRAINT user_manager_id_fkey FOREIGN KEY (manager_id) REFERENCES "user" (id),
    CONSTRAINT user_created_by_fkey FOREIGN KEY (created_by) REFERENCES "user" (id),
    CONSTRAINT user_team_id_fkey FOREIGN KEY (team_id) REFERENCES team (id) ON DELETE SET NULL
);

-- Who is in which team
CREATE TABLE membership
(
    team_id integer NOT NULL,
    user_id integer NOT NULL,
    role    varchar(10) DEFAULT 'member',
    PRIMARY KEY (team_id, user_id),
    CONSTRAINT membership_team_id_fkey FOREIGN KEY (team_id) REFERENCES team (id) ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT membership_user_id_fkey FOREIGN KEY (user_id) REFERENCES "user" (id)
);

CREATE TABLE parcel
(
    code   char(8) PRIMARY KEY,
    depot  varchar(10),
    shelf  integer,
    weight decimal
);

CREATE TABLE bin
(
    depot varchar(10),
    shelf integer,
    PRIMARY KEY (depot, shelf)
);

CREATE TABLE scan
(
    id          integer PRIMARY KEY,
    parcel_code char(8) NOT NULL,
    depot       varchar(10),
    shelf       integer,
    CONSTRAINT scan_depot_shelf_fkey FOREIGN KEY (depot, shelf) REFERENCES bin (depot, shelf),
    CONSTRAINT scan_parcel_code_fkey FOREIGN KEY (parcel_code) REFERENCES parcel (code)
);
