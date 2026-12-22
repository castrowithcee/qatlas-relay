-- The access requests that wait in an invitation for a new person. member asks that person for a right for itself; they
-- become access requests when the invitation is redeemed, and go with the invitation or the member.
CREATE TABLE invitation_requests (
    invitation INTEGER NOT NULL REFERENCES invitations (id) ON DELETE CASCADE,
    member     BLOB NOT NULL REFERENCES members (id) ON DELETE CASCADE,
    service    TEXT NOT NULL,
    reason     TEXT NOT NULL,
    PRIMARY KEY (invitation, member, service)
) STRICT;

CREATE INDEX invitation_requests_member ON invitation_requests (member);
