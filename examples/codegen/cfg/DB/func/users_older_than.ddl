-- Only PL/pgSQL functions get a generated Go method.
CREATE OR REPLACE FUNCTION users_older_than(min_age integer)
    RETURNS TABLE
            (
                id   integer,
                name character varying,
                age  integer
            )
    LANGUAGE plpgsql
    STABLE
AS
$$
BEGIN
    RETURN QUERY SELECT u.id, u.name, u.age FROM users u WHERE u.age > min_age ORDER BY u.age;
END
$$;
