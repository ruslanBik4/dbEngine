CREATE TABLE team
(
    id                                                        int         NOT NULL AUTO_INCREMENT PRIMARY KEY,
    lead_id                                                   int,
    name                                                      varchar(80) NOT NULL,
    a_rather_long_column_name_to_test_generated_index_names_x int,
    UNIQUE (name)
);

CREATE INDEX team_name_a_rather_long_column_name_to_test_generated_i_e60d9f6d ON team (name, a_rather_long_column_name_to_test_generated_index_names_x);

CREATE TABLE ` user `
(
    id
    int
    NOT
    NULL
    AUTO_INCREMENT
    PRIMARY
    KEY,
    `
    order
    `
    varchar
(
    20
) COMMENT 'a reserved word',
    ` group ` text DEFAULT
(
    'all'
),
    manager_id int,
    team_id int,
    ` uid ` char
(
    36
) DEFAULT
(
    uuid
(
)),
    born date DEFAULT
(
    CURRENT_DATE
),
    ratio double DEFAULT -1.5,
    created_at datetime DEFAULT CURRENT_TIMESTAMP NOT NULL,
    created_by int,
    CONSTRAINT user_manager_id_fkey FOREIGN KEY
(
    manager_id
) REFERENCES ` user `
(
    id
),
    CONSTRAINT user_created_by_fkey FOREIGN KEY
(
    created_by
) REFERENCES ` user `
(
    id
),
    CONSTRAINT user_team_id_fkey FOREIGN KEY
(
    team_id
) REFERENCES team
(
    id
) ON DELETE SET NULL
    );

CREATE TABLE membership
(
    team_id int NOT NULL,
    user_id int NOT NULL,
    role    varchar(10) DEFAULT 'member',
    PRIMARY KEY (team_id, user_id),
    CONSTRAINT membership_team_id_fkey FOREIGN KEY (team_id) REFERENCES team (id) ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT membership_user_id_fkey FOREIGN KEY (user_id) REFERENCES ` user ` (id)
) COMMENT='Who is in which team';

CREATE TABLE parcel
(
    code   char(8) PRIMARY KEY,
    depot  varchar(10),
    shelf  int,
    weight decimal(65, 30)
);

CREATE TABLE bin
(
    depot varchar(10),
    shelf int,
    PRIMARY KEY (depot, shelf)
);

CREATE TABLE scan
(
    id          bigint  NOT NULL AUTO_INCREMENT PRIMARY KEY,
    parcel_code char(8) NOT NULL,
    depot       varchar(10),
    shelf       int,
    CONSTRAINT scan_depot_shelf_fkey FOREIGN KEY (depot, shelf) REFERENCES bin (depot, shelf),
    CONSTRAINT scan_parcel_code_fkey FOREIGN KEY (parcel_code) REFERENCES parcel (code)
);

ALTER TABLE team
    ADD CONSTRAINT team_lead_id_fkey FOREIGN KEY (lead_id) REFERENCES ` user ` (id);
