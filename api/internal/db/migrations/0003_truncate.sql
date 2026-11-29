-- Row triggers do not fire on TRUNCATE, so the history tables need a
-- statement trigger as well to stay append-only.
CREATE TRIGGER verification_events_no_truncate
    BEFORE TRUNCATE ON verification_events
    FOR EACH STATEMENT EXECUTE FUNCTION forbid_change();
CREATE TRIGGER listing_events_no_truncate
    BEFORE TRUNCATE ON listing_events
    FOR EACH STATEMENT EXECUTE FUNCTION forbid_change();
CREATE TRIGGER authorization_events_no_truncate
    BEFORE TRUNCATE ON authorization_events
    FOR EACH STATEMENT EXECUTE FUNCTION forbid_change();
