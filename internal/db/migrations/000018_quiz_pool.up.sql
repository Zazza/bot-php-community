-- 000018_quiz_pool.up.sql — викторина на пуле готовых вопросов: банк (quiz_items),
-- опубликованные посты трёх форматов (quiz_posts), голоса (quiz_votes), попытки
-- «в какой строке баг» (quiz_attempts). Чередование форматов выводится из quiz_posts.
-- Пул заливается кодом при старте из встроенного pool.json (идемпотентный upsert по
-- kind + external_id). Идемпотентно (IF NOT EXISTS). Forward-only.

CREATE TABLE IF NOT EXISTS quiz_items (
    id          BIGSERIAL   PRIMARY KEY,
    kind        TEXT        NOT NULL,            -- debate | what | bugline
    external_id TEXT        NOT NULL,            -- id из пула: А1, Б3, В7
    payload     JSONB       NOT NULL,            -- формулировка, варианты/эталон, ссылка
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (kind, external_id)
);

CREATE TABLE IF NOT EXISTS quiz_posts (
    id            BIGSERIAL   PRIMARY KEY,
    chat_id       BIGINT      NOT NULL,
    item_id       BIGINT      NOT NULL REFERENCES quiz_items(id),
    kind          TEXT        NOT NULL,          -- debate | what | bugline
    message_id    BIGINT      NOT NULL DEFAULT 0, -- id поста в TG (для треда и реплаев)
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    resolve_after TIMESTAMPTZ NOT NULL,          -- когда подводить итог / публиковать разбор
    resolved_at   TIMESTAMPTZ,                   -- NULL, пока итог/разбор не опубликован
    resolve_tries SMALLINT     NOT NULL DEFAULT 0, -- неудачных попыток опубликовать итог
    resolved_msg  BIGINT       NOT NULL DEFAULT 0, -- id сообщения итога/разбора в TG
    display       JSONB        NOT NULL DEFAULT '{}'::jsonb -- как пост показан чату: перемешанный
                                                       -- порядок вариантов и индекс верного в нём
);
CREATE INDEX IF NOT EXISTS idx_quiz_posts_chat_created
    ON quiz_posts (chat_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_quiz_posts_pending
    ON quiz_posts (resolve_after) WHERE resolved_at IS NULL;

CREATE TABLE IF NOT EXISTS quiz_votes (
    post_id    BIGINT      NOT NULL REFERENCES quiz_posts(id) ON DELETE CASCADE,
    user_id    BIGINT      NOT NULL,
    choice     SMALLINT    NOT NULL,             -- debate: 0=согласен, 1=не согласен; what: индекс варианта
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (post_id, user_id)
);
CREATE INDEX IF NOT EXISTS idx_quiz_votes_post_choice ON quiz_votes (post_id, choice);

CREATE TABLE IF NOT EXISTS quiz_attempts (
    post_id    BIGINT      NOT NULL REFERENCES quiz_posts(id) ON DELETE CASCADE,
    user_id    BIGINT      NOT NULL,
    attempts   SMALLINT    NOT NULL DEFAULT 0,
    solved     BOOLEAN     NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (post_id, user_id)
);

-- Для баз, где таблица уже создана ранней версией этой миграции.
ALTER TABLE quiz_posts ADD COLUMN IF NOT EXISTS display JSONB NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE quiz_posts ADD COLUMN IF NOT EXISTS resolve_tries SMALLINT NOT NULL DEFAULT 0;

-- Поиск ответов в треде поста викторины (messages.reply_to_id раньше не индексировался).
CREATE INDEX IF NOT EXISTS idx_messages_reply_to ON messages (chat_id, reply_to_id, ts);
