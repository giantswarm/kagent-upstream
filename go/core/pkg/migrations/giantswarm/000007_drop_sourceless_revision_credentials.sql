-- +goose Up

-- A runtime revision's credential binds a Secret or provider URI, or the
-- Actor's own token; the controller refuses a revision whose credential has
-- neither. A revision converted from a 1.x database can still hold the binding
-- the 1.x installation's ChatGPT Session provider filled in (fromSession,
-- without a URI): no provider fills it any more, and a person's ChatGPT login
-- comes from an EgressPolicy credentialProvider on the Agent's next revision.
-- Such a binding is removed; every other one stays as it is, and the
-- revision's destinations are unchanged. A database without such a binding is
-- left unchanged.
UPDATE runtime_revision r
SET credentials = (
    SELECT COALESCE(jsonb_agg(e.c ORDER BY e.ord), '[]'::jsonb)
    FROM jsonb_array_elements(r.credentials) WITH ORDINALITY AS e(c, ord)
    WHERE COALESCE(e.c->>'uri', '') <> '' OR jsonb_typeof(e.c->'actorJwt') = 'object'
)
WHERE EXISTS (
    SELECT 1 FROM jsonb_array_elements(r.credentials) AS e(c)
    WHERE COALESCE(e.c->>'uri', '') = '' AND jsonb_typeof(e.c->'actorJwt') IS DISTINCT FROM 'object'
);

-- +goose Down

-- A removed binding had no source to restore it from.
