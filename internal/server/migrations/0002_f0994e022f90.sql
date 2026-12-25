-- Room bans.

CREATE TABLE room_bans (
    user_id UUID NOT NULL,
    room_id UUID NOT NULL,
    banned_by UUID NOT NULL,
    banned_at TIMESTAMP WITH TIME ZONE NOT NULL,
    FOREIGN KEY (banned_by) REFERENCES users (id) ON DELETE SET NULL,
    FOREIGN KEY (room_id) REFERENCES rooms (id) ON DELETE CASCADE,
    FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE,
    PRIMARY KEY (user_id, room_id)
);
