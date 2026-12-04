CREATE TABLE account_avatars (
    user_id text PRIMARY KEY REFERENCES users (user_id) ON DELETE CASCADE,
    content_type text NOT NULL CHECK (content_type IN ('image/jpeg', 'image/png')),
    image_data bytea NOT NULL CHECK (octet_length(image_data) BETWEEN 1 AND 4194304)
);
