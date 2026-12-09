CREATE TABLE team
(
    id                                                        serial PRIMARY KEY,
    lead_id                                                   integer,
    name                                                      varchar(80) NOT NULL,
    a_rather_long_column_name_to_test_generated_index_names_x integer,
    UNIQUE (name)
);

CREATE INDEX team_name_a_rather_long_column_name_to_test_generated__e60d9f6d ON team (name, a_rather_long_column_name_to_test_generated_index_names_x);

CREATE TABLE "user"
(
    id         serial PRIMARY KEY,
    "order"    varchar(20),
    "group"    text             DEFAULT 'all',
    manager_id integer,
    team_id    integer,
    "uid"      uuid             DEFAULT gen_random_uuid(),
    born       date             DEFAULT CURRENT_DATE,
    ratio      double precision DEFAULT -1.5,
    created_at timestamp        DEFAULT CURRENT_TIMESTAMP NOT NULL,
    created_by integer,
    CONSTRAINT user_manager_id_fkey FOREIGN KEY (manager_id) REFERENCES "user" (id),
    CONSTRAINT user_created_by_fkey FOREIGN KEY (created_by) REFERENCES "user" (id),
    CONSTRAINT user_team_id_fkey FOREIGN KEY (team_id) REFERENCES team (id) ON DELETE SET NULL
);

COMMENT ON COLUMN "user"."order" IS 'a reserved word';

CREATE TABLE membership
(
    team_id integer NOT NULL,
    user_id integer NOT NULL,
    role    varchar(10) DEFAULT 'member',
    PRIMARY KEY (team_id, user_id),
    CONSTRAINT membership_team_id_fkey FOREIGN KEY (team_id) REFERENCES team (id) ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT membership_user_id_fkey FOREIGN KEY (user_id) REFERENCES "user" (id)
);

COMMENT ON TABLE membership IS 'Who is in which team';

CREATE TABLE parcel
(
    code   char(8) PRIMARY KEY,
    depot  varchar(10),
    shelf  integer,
    weight numeric
);

CREATE TABLE bin
(
    depot varchar(10),
    shelf integer,
    PRIMARY KEY (depot, shelf)
);

CREATE TABLE scan
(
    id          bigserial PRIMARY KEY,
    parcel_code char(8) NOT NULL,
    depot       varchar(10),
    shelf       integer,
    CONSTRAINT scan_depot_shelf_fkey FOREIGN KEY (depot, shelf) REFERENCES bin (depot, shelf),
    CONSTRAINT scan_parcel_code_fkey FOREIGN KEY (parcel_code) REFERENCES parcel (code)
);

ALTER TABLE team
    ADD CONSTRAINT team_lead_id_fkey FOREIGN KEY (lead_id) REFERENCES "user" (id);
