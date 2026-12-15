CREATE TABLE IF NOT EXISTS channels (
    id uuid PRIMARY KEY,
    name text,
    description text,
    owner_id uuid,
    icon_urls list<text>,
    is_public boolean,
    created_at timestamp,
    updated_at timestamp
);

CREATE TABLE IF NOT EXISTS channel_members (
    channel_id uuid,
    user_id uuid,
    is_muted boolean,
    role_id uuid,
    nickname text,
    joined_at timestamp,
    PRIMARY KEY ((channel_id), user_id)
);

CREATE TABLE IF NOT EXISTS channel_members_by_user (
    user_id uuid,
    channel_id uuid,
    role_id uuid,
    joined_at timestamp,
    PRIMARY KEY ((user_id), channel_id)
);

CREATE TABLE IF NOT EXISTS directory (
    channel_id uuid,
    id uuid,
    name text,
    created_at timestamp,
    updated_at timestamp,
    PRIMARY KEY ((channel_id), id)
);

CREATE TABLE IF NOT EXISTS topics (
    channel_id uuid,
    id uuid,
    directory_id uuid,
    name text,
    topic_type text,
    position int,
    is_private boolean,
    created_at timestamp,
    updated_at timestamp,
    PRIMARY KEY ((channel_id), id)
);

CREATE TABLE IF NOT EXISTS topics_by_id (
    id uuid PRIMARY KEY,
    channel_id uuid
);

CREATE TABLE IF NOT EXISTS channel_roles (
    channel_id uuid,
    id uuid,
    name text,
    color text,
    permissions text, -- БИТОВАЯ МАСКА (разрешения на весь канал) 0000000 [1] - взаимодействие с пользователями(удалить\добавить) [2] - выдават\забирать роли [3] - взаимодействие с каналом (обновить\удалить) [4] - писать сообщения в канал  [5] - создавать\удалять\обновлять роли, а так же содовать вложенности [6] - взаимодействие с топиками [7] - учавствовать в топиках
    is_mentionable boolean,
    is_default boolean,
    created_at timestamp,
    updated_at timestamp,
    PRIMARY KEY ((channel_id), id)
);

CREATE TABLE IF NOT EXISTS default_role_by_channel (
    channel_id uuid PRIMARY KEY,
    role_id uuid
);

CREATE TABLE IF NOT EXISTS channel_members_by_role (
    channel_id uuid,
    role_id uuid,
    user_id uuid,
    PRIMARY KEY ((channel_id, role_id), user_id)
);

CREATE TABLE IF NOT EXISTS channel_members (
    channel_id uuid,
    user_id uuid,
    is_muted boolean,
    role_id uuid,
    nickname text,
    joined_at timestamp,
    PRIMARY KEY (channel_id, user_id)
);

CREATE TABLE IF NOT EXISTS personal_chats (
    id uuid PRIMARY KEY,
    user1_id uuid,
    user2_id uuid,
    created_at timestamp,
    updated_at timestamp
);

CREATE TABLE IF NOT EXISTS personal_chats_by_pair (
    user_low uuid,
    user_high uuid,
    chat_id uuid,
    created_at timestamp,
    PRIMARY KEY ((user_low, user_high))
);

CREATE TABLE IF NOT EXISTS personal_chats_by_user (
    user_id uuid,
    chat_id uuid,
    peer_id uuid,
    created_at timestamp,
    PRIMARY KEY ((user_id), created_at, chat_id)
) WITH CLUSTERING ORDER BY (created_at DESC, chat_id ASC);


CREATE TABLE IF NOT EXISTS groups (
    id uuid PRIMARY KEY,
    name text,
    avatar_links list<text>,
    owner_id uuid,
    is_public boolean,
    created_at timestamp,
    updated_at timestamp
);

CREATE TABLE IF NOT EXISTS group_members (
    group_id uuid,
    user_id uuid,
    is_muted boolean,
    is_admin boolean,
    joined_at timestamp,
    PRIMARY KEY ((group_id), user_id)
);

CREATE TABLE IF NOT EXISTS group_members_by_user (
    user_id uuid,
    group_id uuid,
    joined_at timestamp,
    PRIMARY KEY ((user_id), group_id)
);

CREATE TABLE IF NOT EXISTS public_communities_by_prefix (
    prefix text,
    name_lower text,
    community_id uuid,
    community_type text,
    name text,
    description text,
    avatar_urls list<text>,
    owner_id uuid,
    created_at timestamp,
    PRIMARY KEY ((prefix), name_lower, community_id)
) WITH CLUSTERING ORDER BY (name_lower ASC, community_id ASC);


CREATE TABLE IF NOT EXISTS messages (
    chat_id uuid,
    id bigint,
    sender_id uuid,
    message text,
    reply_to_id bigint,
    created_at timestamp,
    updated_at timestamp,
    PRIMARY KEY ((chat_id), id)
) WITH CLUSTERING ORDER BY (id ASC);

CREATE TABLE IF NOT EXISTS chat_backets (
    chat_id uuid,
    backet_id bigint,
    PRIMARY KEY ((chat_id), backet_id)
);

CREATE TABLE IF NOT EXISTS reactions (
    chat_id uuid,
    message_id bigint,
    user_id uuid,
    reaction text,
    id uuid,
    sended_at timestamp,
    PRIMARY KEY ((chat_id), message_id, user_id, reaction)
);

CREATE TABLE IF NOT EXISTS user_read_positions (
    user_id uuid,
    chat_id uuid,
    last_read_message_id bigint,
    last_read_time timestamp,
    PRIMARY KEY ((user_id), chat_id)
);

CREATE TABLE IF NOT EXISTS invitation_links (
    id uuid PRIMARY KEY,
    target_type text,
    target_id uuid,
    invite_code text, 
    created_by uuid,
    max_uses int,
    used_count int,
    expires_at timestamp,
    created_at timestamp
    );

CREATE INDEX IF NOT EXISTS idx_invite_code ON invitation_links (invite_code);

